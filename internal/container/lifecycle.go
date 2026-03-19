package container

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/canonical/lxd/shared/api"
	"github.com/popey/lincubate/internal/agent"
	"github.com/popey/lincubate/internal/config"
	"github.com/popey/lincubate/internal/log"
)

// CreateContainer creates a new project container from the base image.
func CreateContainer(client LXDClient, name, projectDir string, cfg config.Config) error {
	// Ensure base image exists
	if _, _, err := client.GetImageAlias(cfg.BaseImage); err != nil {
		log.Info("Base image %q not found — building...", cfg.BaseImage)
		if err := BuildBaseImage(client, cfg); err != nil {
			return fmt.Errorf("building base image: %w", err)
		}
	}

	log.Info("Creating container %s from %s", name, cfg.BaseImage)

	op, err := client.CreateInstance(api.InstancesPost{
		Name: name,
		Source: api.InstanceSource{
			Type:  "image",
			Alias: cfg.BaseImage,
		},
	})
	if err != nil {
		return fmt.Errorf("creating container: %w", err)
	}
	if err := op.Wait(); err != nil {
		return fmt.Errorf("waiting for container creation: %w", err)
	}

	if err := startInstance(client, name); err != nil {
		return fmt.Errorf("starting container: %w", err)
	}

	if !WaitReady(client, name, 30, false) {
		return errContainerNotReady(name)
	}

	// Add project directory bind mount + idmap
	inst, etag, err := client.GetInstance(name)
	if err != nil {
		return err
	}

	if inst.Devices == nil {
		inst.Devices = map[string]map[string]string{}
	}
	inst.Devices["project"] = map[string]string{
		"type":   "disk",
		"source": projectDir,
		"path":   cfg.ContainerProjectDir,
	}
	inst.Config["raw.idmap"] = "both 1000 1000"
	inst.Config["user.lincubate"] = "true"

	op, err = client.UpdateInstance(name, inst.Writable(), etag)
	if err != nil {
		return fmt.Errorf("configuring container: %w", err)
	}
	if err := op.Wait(); err != nil {
		return fmt.Errorf("waiting for container config: %w", err)
	}

	// Restart to apply idmap
	if err := restartWithIdmapFallback(client, name); err != nil {
		return err
	}

	if err := WaitFull(client, name); err != nil {
		return err
	}

	// Post-create setup
	setupTerminfo(client, name)
	SetupGUI(client, name, cfg)
	chownHome(client, name, cfg.ContainerUser, cfg.ContainerProjectDir)
	ForwardCredentialEnv(client, name, cfg)

	log.Ok("Container %s ready", name)
	return nil
}

// StartExisting starts an existing container and runs setup.
func StartExisting(client LXDClient, name string, cfg config.Config) error {
	if ContainerRunning(client, name) {
		log.Info("Container %s already running", name)
	} else {
		log.Info("Starting container %s", name)
		if err := startWithIdmapFallback(client, name); err != nil {
			return err
		}
		if err := WaitFull(client, name); err != nil {
			return err
		}
	}

	setupTerminfo(client, name)
	SetupGUI(client, name, cfg)
	ForwardCredentialEnv(client, name, cfg)
	RunUpdaters(client, name, cfg)

	return nil
}

// StopContainer force-stops a container.
func StopContainer(client LXDClient, name string) error {
	op, err := client.UpdateInstanceState(name, api.InstanceStatePut{
		Action:  "stop",
		Timeout: -1,
		Force:   true,
	}, "")
	if err != nil {
		return err
	}
	return op.Wait()
}

// DestroyContainer force-deletes a container.
func DestroyContainer(client LXDClient, name string) error {
	op, err := client.DeleteInstance(name, true)
	if err != nil {
		return err
	}
	return op.Wait()
}

func startInstance(client LXDClient, name string) error {
	op, err := client.UpdateInstanceState(name, api.InstanceStatePut{
		Action:  "start",
		Timeout: -1,
	}, "")
	if err != nil {
		if ContainerRunning(client, name) {
			log.Warn("Start returned error but container is running — continuing")
			return nil
		}
		return err
	}
	return op.Wait()
}

func restartWithIdmapFallback(client LXDClient, name string) error {
	StopContainer(client, name)

	if err := startInstance(client, name); err != nil {
		log.Warn("Restart failed (raw.idmap may not be supported) — retrying without idmap")
		return unsetIdmapAndRestart(client, name)
	}
	return nil
}

func startWithIdmapFallback(client LXDClient, name string) error {
	if err := startInstance(client, name); err != nil {
		if ContainerRunning(client, name) {
			log.Warn("Start returned error but container is running — continuing")
			return nil
		}
		log.Warn("Start failed — retrying without raw.idmap")
		return unsetIdmapAndRestart(client, name)
	}
	return nil
}

func unsetIdmapAndRestart(client LXDClient, name string) error {
	inst, etag, err := client.GetInstance(name)
	if err != nil {
		return err
	}
	delete(inst.Config, "raw.idmap")
	op, err := client.UpdateInstance(name, inst.Writable(), etag)
	if err != nil {
		return err
	}
	if err := op.Wait(); err != nil {
		return err
	}

	StopContainer(client, name)
	return startInstance(client, name)
}

func chownHome(client LXDClient, name, user, projectDir string) {
	cmd := fmt.Sprintf("find /home/%s -maxdepth 1 ! -path %s -exec chown -R %s:%s {} + 2>/dev/null || true",
		user, projectDir, user, user)
	ExecSimple(client, name, []string{"bash", "-c", cmd})
}

func setupTerminfo(client LXDClient, name string) {
	term := os.Getenv("TERM")
	if term == "" {
		term = "xterm-256color"
	}

	firstChar := string(term[0])
	hostPath := fmt.Sprintf("/usr/share/terminfo/%s/%s", firstChar, term)

	if _, err := os.Stat(hostPath); err != nil {
		return
	}

	parentDir := fmt.Sprintf("/usr/share/terminfo/%s", firstChar)
	ExecSimple(client, name, []string{"mkdir", "-p", parentDir})

	if err := PushFile(client, name, hostPath, hostPath, 0, 0); err != nil {
		log.Warn("Failed to push terminfo: %v", err)
	}
}

// ForwardCredentialEnv sets credential environment variables on the container
// and writes them to a shell profile so they survive su -l.
func ForwardCredentialEnv(client LXDClient, name string, cfg config.Config) {
	var exports strings.Builder

	for _, envVar := range cfg.CredentialEnv {
		val := os.Getenv(envVar)
		if val == "" {
			continue
		}
		exports.WriteString(fmt.Sprintf("export %s=%s\n", envVar, shellQuoteValue(val)))
	}

	if exports.Len() == 0 {
		log.Info("No credential env vars set on host — skipping forwarding")
		return
	}

	// Set as persistent container env vars
	inst, etag, err := client.GetInstance(name)
	if err != nil {
		log.Warn("Failed to get container for env forwarding: %v", err)
		return
	}

	for _, envVar := range cfg.CredentialEnv {
		val := os.Getenv(envVar)
		if val == "" {
			continue
		}
		inst.Config["environment."+envVar] = val
	}

	op, err := client.UpdateInstance(name, inst.Writable(), etag)
	if err != nil {
		log.Warn("Failed to forward env vars: %v", err)
	} else {
		op.Wait()
	}

	// Also write to profile so su -l picks them up
	user := cfg.ContainerUser
	envFile := fmt.Sprintf("/home/%s/.config/lb-env.sh", user)
	ExecSimple(client, name, []string{"mkdir", "-p", fmt.Sprintf("/home/%s/.config", user)})

	if err := PushContent(client, name, envFile, exports.String(), 1000, 1000, 0644); err != nil {
		log.Warn("Failed to write %s: %v", envFile, err)
		return
	}

	// Source from .profile and .bashrc
	sourceLine := fmt.Sprintf("[ -f %s ] && . %s", envFile, envFile)
	for _, rcFile := range []string{
		fmt.Sprintf("/home/%s/.profile", user),
		fmt.Sprintf("/home/%s/.bashrc", user),
	} {
		out, _, _ := ExecSimple(client, name, []string{"bash", "-c",
			fmt.Sprintf("grep -qF '%s' %s 2>/dev/null && echo found || echo missing", sourceLine, rcFile)})
		if strings.TrimSpace(out) != "found" {
			ExecSimple(client, name, []string{"bash", "-c",
				fmt.Sprintf("echo '%s' >> %s", sourceLine, rcFile)})
		}
	}

	log.Info("Forwarded %d env vars", strings.Count(exports.String(), "\n"))
}

func shellQuoteValue(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// RunUpdaters runs the updater commands on an existing container.
func RunUpdaters(client LXDClient, name string, cfg config.Config) {
	if len(cfg.Updaters) == 0 {
		return
	}
	log.Info("Running updaters...")
	pathPreamble := agent.PathPreamble()
	for _, updater := range cfg.Updaters {
		cmd := []string{"su", "-", cfg.ContainerUser, "bash", "-c", pathPreamble + updater}
		out, exitCode, err := ExecSimple(client, name, cmd)
		if err != nil || exitCode != 0 {
			log.Warn("Updater failed: %s\n%s", updater, strings.TrimSpace(out))
		}
	}
}

// SetupGUI configures GPU, X11, and display environment if GUI mode is active.
func SetupGUI(client LXDClient, name string, cfg config.Config) {
	display := os.Getenv("DISPLAY")
	waylandDisplay := os.Getenv("WAYLAND_DISPLAY")

	if display == "" && waylandDisplay == "" && !cfg.GUI {
		return
	}

	log.Info("Setting up GUI support...")

	inst, etag, err := client.GetInstance(name)
	if err != nil {
		log.Warn("Failed to get container for GUI setup: %v", err)
		return
	}

	if inst.Devices == nil {
		inst.Devices = map[string]map[string]string{}
	}

	// GPU passthrough
	if _, exists := inst.Devices["mygpu"]; !exists {
		inst.Devices["mygpu"] = map[string]string{"type": "gpu"}
	}

	// X11 socket
	if _, err := os.Stat("/tmp/.X11-unix"); err == nil {
		if _, exists := inst.Devices["x11-socket"]; !exists {
			inst.Devices["x11-socket"] = map[string]string{
				"type":   "disk",
				"source": "/tmp/.X11-unix",
				"path":   "/tmp/.X11-unix",
			}
		}
	}

	// Display env vars
	if display == "" {
		display = ":0"
	}
	inst.Config["environment.DISPLAY"] = display
	inst.Config["environment.XDG_RUNTIME_DIR"] = "/run/user/1000"
	if waylandDisplay != "" {
		inst.Config["environment.WAYLAND_DISPLAY"] = waylandDisplay
	}

	op, err := client.UpdateInstance(name, inst.Writable(), etag)
	if err != nil {
		log.Warn("Failed to apply GUI config: %v", err)
		return
	}
	if err := op.Wait(); err != nil {
		log.Warn("GUI config apply error: %v", err)
	}

	xhostLocal()

	ExecSimple(client, name, []string{"mkdir", "-p", "/run/user/1000"})
	ExecSimple(client, name, []string{"chown", "1000:1000", "/run/user/1000"})

	writeGUIProfile(client, name, cfg.ContainerUser, display, waylandDisplay)
}

func xhostLocal() {
	exec.Command("xhost", "+local:").Run()
}

func writeGUIProfile(client LXDClient, name, user, display, waylandDisplay string) {
	var exports strings.Builder
	exports.WriteString(fmt.Sprintf("export DISPLAY=%s\n", display))
	exports.WriteString("export XDG_RUNTIME_DIR=/run/user/1000\n")
	if waylandDisplay != "" {
		exports.WriteString(fmt.Sprintf("export WAYLAND_DISPLAY=%s\n", waylandDisplay))
	}

	configDir := fmt.Sprintf("/home/%s/.config", user)
	ExecSimple(client, name, []string{"mkdir", "-p", configDir})

	envFile := fmt.Sprintf("/home/%s/.config/lb-gui-env.sh", user)
	PushContent(client, name, envFile, exports.String(), 1000, 1000, 0644)

	sourceLine := fmt.Sprintf("[ -f %s ] && . %s", envFile, envFile)
	for _, rcFile := range []string{
		fmt.Sprintf("/home/%s/.profile", user),
		fmt.Sprintf("/home/%s/.bashrc", user),
	} {
		out, _, _ := ExecSimple(client, name, []string{"bash", "-c", fmt.Sprintf("grep -qF '%s' %s 2>/dev/null && echo found || echo missing", sourceLine, rcFile)})
		if strings.TrimSpace(out) != "found" {
			ExecSimple(client, name, []string{"bash", "-c", fmt.Sprintf("echo '%s' >> %s", sourceLine, rcFile)})
		}
	}
}
