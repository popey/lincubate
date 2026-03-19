package mount

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/popey/lincubate/internal/config"
	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/log"
)

type credentialEntry struct {
	flag      bool
	mechanism string // "copy", "copy-once", or "mount"
	hostPath  string
	contPath  string
	device    string // device name for RO mounts
}

// SetupCredentials copies or mounts agent credentials into the container.
func SetupCredentials(client container.LXDClient, containerName string, cfg config.Config) {
	home, _ := os.UserHomeDir()
	user := cfg.ContainerUser
	contHome := fmt.Sprintf("/home/%s", user)

	// Ensure parent dirs exist
	container.ExecSimple(client, containerName, []string{"su", "-", user, "-c",
		fmt.Sprintf("mkdir -p %s/.claude %s/.config/cursor %s/.config/opencode %s/.config/gemini",
			contHome, contHome, contHome, contHome),
	})

	entries := []credentialEntry{
		{cfg.Claude.AllowAuth, "copy", filepath.Join(home, ".claude", ".credentials.json"), contHome + "/.claude/.credentials.json", ""},
		{cfg.Claude.AllowAuth, "copy-once", filepath.Join(home, ".claude.json"), contHome + "/.claude.json", ""},
		{cfg.Claude.AllowSettings, "mount", filepath.Join(home, ".claude", "settings.json"), contHome + "/.claude/settings.json", "claude-settings"},
		{cfg.Claude.AllowSkills, "mount", filepath.Join(home, ".claude", "skills"), contHome + "/.claude/skills", "claude-skills"},
		{cfg.Claude.AllowCommands, "mount", filepath.Join(home, ".claude", "commands"), contHome + "/.claude/commands", "claude-commands"},
		{cfg.Cursor.AllowAuth, "copy", filepath.Join(home, ".config", "cursor", "auth.json"), contHome + "/.config/cursor/auth.json", ""},
		{cfg.Aider.AllowAuth, "copy", filepath.Join(home, ".aider.conf.yml"), contHome + "/.aider.conf.yml", ""},
		{cfg.Opencode.AllowAuth, "copy", filepath.Join(home, ".config", "opencode", "config.json"), contHome + "/.config/opencode/config.json", ""},
		{cfg.Gemini.AllowAuth, "copy", filepath.Join(home, ".config", "gemini", "config.json"), contHome + "/.config/gemini/config.json", ""},
	}

	// Collect pending RO mounts to batch into a single UpdateInstance call
	var mounts []pendingMount

	for _, e := range entries {
		if !e.flag {
			continue
		}

		if _, err := os.Stat(e.hostPath); err != nil {
			continue // skip silently if host file doesn't exist
		}

		switch e.mechanism {
		case "copy":
			if err := container.PushFile(client, containerName, e.hostPath, e.contPath, 1000, 1000); err != nil {
				log.Warn("Failed to copy %s: %v", e.hostPath, err)
			}
		case "copy-once":
			// Only copy if the file doesn't already exist in the container
			_, exitCode, _ := container.ExecSimple(client, containerName, []string{"test", "-f", e.contPath})
			if exitCode != 0 {
				if err := container.PushFile(client, containerName, e.hostPath, e.contPath, 1000, 1000); err != nil {
					log.Warn("Failed to copy %s: %v", e.hostPath, err)
				}
			}
		case "mount":
			mounts = append(mounts, pendingMount{e.device, e.hostPath, e.contPath})
		}
	}

	if len(mounts) > 0 {
		if err := addROMounts(client, containerName, mounts); err != nil {
			log.Warn("Failed to add RO mounts: %v", err)
		}
	}
}

type pendingMount struct {
	device string
	source string
	path   string
}

func addROMounts(client container.LXDClient, containerName string, mounts []pendingMount) error {
	inst, etag, err := client.GetInstance(containerName)
	if err != nil {
		return err
	}

	if inst.Devices == nil {
		inst.Devices = map[string]map[string]string{}
	}

	added := 0
	for _, m := range mounts {
		if _, exists := inst.Devices[m.device]; exists {
			continue
		}
		inst.Devices[m.device] = map[string]string{
			"type":     "disk",
			"source":   m.source,
			"path":     m.path,
			"readonly": "true",
		}
		added++
	}

	if added == 0 {
		return nil
	}

	op, err := client.UpdateInstance(containerName, inst.Writable(), etag)
	if err != nil {
		return err
	}
	return op.Wait()
}
