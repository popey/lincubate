package container

import (
	"fmt"
	"os"
	"strings"

	"github.com/canonical/lxd/shared/api"
	"github.com/popey/lincubate/internal/agent"
	"github.com/popey/lincubate/internal/config"
	"github.com/popey/lincubate/internal/log"
)

// BuildBaseImage creates a temporary container, installs deps and agents, then publishes as the base image.
func BuildBaseImage(client LXDClient, cfg config.Config) error {
	buildName := fmt.Sprintf("lb-build-%d", os.Getpid())
	log.Info("Building base image (container: %s)...", buildName)

	if err := LaunchInstance(client, buildName, cfg.Image); err != nil {
		return fmt.Errorf("creating build container: %w", err)
	}

	cleanup := func() {
		StopContainer(client, buildName)
		client.DeleteInstance(buildName, true)
	}

	if err := startInstance(client, buildName); err != nil {
		cleanup()
		return fmt.Errorf("starting build container: %w", err)
	}

	if err := WaitFull(client, buildName); err != nil {
		cleanup()
		return err
	}

	// Ensure container_user exists
	log.Info("Ensuring user %s exists...", cfg.ContainerUser)
	ExecSimple(client, buildName, []string{"bash", "-c",
		fmt.Sprintf("id %s >/dev/null 2>&1 || useradd -m -s /bin/bash -u 1000 %s", cfg.ContainerUser, cfg.ContainerUser),
	})

	// Set raw.idmap and restart
	inst, etag, err := client.GetInstance(buildName)
	if err != nil {
		cleanup()
		return err
	}
	inst.Config["raw.idmap"] = "both 1000 1000"
	updateOp, err := client.UpdateInstance(buildName, inst.Writable(), etag)
	if err != nil {
		cleanup()
		return err
	}
	if err := updateOp.Wait(); err != nil {
		cleanup()
		return err
	}

	if err := restartWithIdmapFallback(client, buildName); err != nil {
		log.Warn("idmap restart failed, continuing: %v", err)
	}

	if !WaitReady(client, buildName, 30, false) {
		cleanup()
		return errContainerNotReady(buildName)
	}

	// Ensure bash, curl, sudo
	log.Info("Installing base packages...")
	ExecSimple(client, buildName, []string{"bash", "-c",
		"apt-get update -qq && apt-get install -y -qq bash curl sudo > /dev/null 2>&1",
	})

	// Install apt_packages
	if len(cfg.AptPackages) > 0 {
		pkgs := strings.Join(cfg.AptPackages, " ")
		log.Info("Installing apt packages: %s", pkgs)
		out, exitCode, _ := ExecSimple(client, buildName, []string{"bash", "-c",
			fmt.Sprintf("apt-get install -y -qq %s > /dev/null 2>&1", pkgs),
		})
		if exitCode != 0 {
			log.Warn("apt install returned %d: %s", exitCode, strings.TrimSpace(out))
		}
	}

	// Run installers
	pathPreamble := agent.PathPreamble()
	for _, installer := range cfg.Installers {
		log.Info("Running installer: %s", truncate(installer, 80))
		cmd := []string{"su", "-", cfg.ContainerUser, "bash", "-c", pathPreamble + installer}
		out, exitCode, err := ExecSimple(client, buildName, cmd)
		if err != nil || exitCode != 0 {
			log.Warn("Installer failed (exit %d): %s", exitCode, strings.TrimSpace(out))
		}
	}

	// Install base agents
	installBaseAgents(client, buildName, cfg)

	// chown home
	chownHome(client, buildName, cfg.ContainerUser, cfg.ContainerProjectDir)

	// Stop container
	log.Info("Stopping build container...")
	if err := StopContainer(client, buildName); err != nil {
		log.Warn("Failed to stop build container: %v", err)
	}

	// Publish as base image
	log.Info("Publishing base image as %q...", cfg.BaseImage)
	publishOp, err := client.CreateImage(api.ImagesPost{
		Aliases: []api.ImageAlias{{Name: cfg.BaseImage}},
		Source: &api.ImagesPostSource{
			Type: "container",
			Name: buildName,
		},
	}, nil)
	if err != nil {
		// If alias exists, delete old image and retry
		if alias, _, aliasErr := client.GetImageAlias(cfg.BaseImage); aliasErr == nil {
			client.DeleteImage(alias.Target)
			publishOp, err = client.CreateImage(api.ImagesPost{
				Aliases: []api.ImageAlias{{Name: cfg.BaseImage}},
				Source: &api.ImagesPostSource{
					Type: "container",
					Name: buildName,
				},
			}, nil)
		}
		if err != nil {
			cleanup()
			return fmt.Errorf("publishing image: %w", err)
		}
	}
	if err := publishOp.Wait(); err != nil {
		cleanup()
		return fmt.Errorf("waiting for image publish: %w", err)
	}

	// Delete build container
	log.Info("Cleaning up build container...")
	client.DeleteInstance(buildName, true)

	log.Ok("Base image %q built successfully", cfg.BaseImage)
	return nil
}

func installBaseAgents(client LXDClient, buildName string, cfg config.Config) {
	agents := cfg.ResolveBaseAgents()
	if len(agents) == 0 {
		return
	}

	log.Info("Installing base agents: %v", agents)
	pathPreamble := agent.PathPreamble()

	// If any agent needs npm, ensure nvm/node is available
	if agent.NeedsNvmForInstall(agents) {
		nvmInstall := `if [ ! -d "$HOME/.nvm" ]; then curl -fsSL https://raw.githubusercontent.com/nvm-sh/nvm/v0.40.1/install.sh | bash; fi; export NVM_DIR="$HOME/.nvm"; [ -s "$NVM_DIR/nvm.sh" ] && . "$NVM_DIR/nvm.sh"; nvm install --lts`
		cmd := []string{"su", "-", cfg.ContainerUser, "bash", "-c", pathPreamble + nvmInstall}
		ExecSimple(client, buildName, cmd)
	}

	var failed []string
	for _, agentName := range agents {
		log.Info("Installing agent: %s", agentName)
		rootCmds, userCmds := agent.InstallCommands(agentName, cfg.ContainerUser)
		agentFailed := false

		for _, rc := range rootCmds {
			out, exitCode, _ := ExecSimple(client, buildName, []string{"bash", "-c", rc})
			if exitCode != 0 {
				log.Warn("Root install cmd failed for %s (exit %d): %s", agentName, exitCode, strings.TrimSpace(out))
				agentFailed = true
			}
		}

		for _, uc := range userCmds {
			cmd := []string{"su", "-", cfg.ContainerUser, "bash", "-c", pathPreamble + uc}
			out, exitCode, _ := ExecSimple(client, buildName, cmd)
			if exitCode != 0 {
				log.Warn("User install cmd failed for %s (exit %d): %s", agentName, exitCode, strings.TrimSpace(out))
				agentFailed = true
			}
		}

		if agentFailed {
			failed = append(failed, agentName)
		}
	}

	if len(failed) > 0 {
		log.Warn("Some agents failed to install: %v — run lb <agent> to install individually, then lb snapshot to update the base image", failed)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
