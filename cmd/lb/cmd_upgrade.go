package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/log"
	"github.com/spf13/cobra"
)

func upgradeCmd() *cobra.Command {
	var reinstallAgents bool

	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade the container for the current directory",
		Long:  "Runs upgrade commands (apt upgrade, etc.) and optionally re-installs agents.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := loadConfig(); err != nil {
				return err
			}

			cwd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("getting working directory: %w", err)
			}
			name := container.DeriveContainerName(cwd)

			client, err := container.ConnectLXD()
			if err != nil {
				return err
			}

			if !container.ContainerExists(client, name) {
				return fmt.Errorf("container %s does not exist — run lb first to create it", name)
			}

			// Start if not running
			if !container.ContainerRunning(client, name) {
				log.Info("Starting container %s...", name)
				if err := container.StartExisting(client, name, cfg); err != nil {
					return err
				}
			}

			// Run upgrade commands as root
			if len(cfg.UpgradeCommands) > 0 {
				log.Info("Running upgrade commands...")
				for _, uc := range cfg.UpgradeCommands {
					log.Info("  %s", truncateStr(uc, 80))
					out, exitCode, _ := container.ExecSimple(client, name, []string{"bash", "-c", uc})
					if exitCode != 0 {
						log.Warn("Upgrade command failed (exit %d): %s", exitCode, strings.TrimSpace(out))
					}
				}
			}

			// Re-install agents
			if reinstallAgents {
				agents := cfg.ResolveBaseAgents()
				if len(agents) > 0 {
					log.Info("Re-installing agents: %v", agents)
					for _, agentName := range agents {
						installAgent(client, name, agentName)
					}
				}
			}

			log.Ok("Container %s upgraded", name)
			return nil
		},
	}

	cmd.Flags().BoolVar(&reinstallAgents, "agents", false, "Re-install all base agents")

	return cmd
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
