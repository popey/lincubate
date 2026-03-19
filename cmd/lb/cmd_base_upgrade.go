package main

import (
	"fmt"
	"strings"

	"github.com/canonical/lxd/shared/api"
	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/log"
	"github.com/spf13/cobra"
)

func baseUpgradeCmd() *cobra.Command {
	var reinstallAgents bool

	cmd := &cobra.Command{
		Use:   "base-upgrade",
		Short: "Upgrade the base image in-place",
		Long:  "Launches a temporary container from the base image, runs upgrade commands, and publishes the result as the new base image.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := loadConfig(); err != nil {
				return err
			}

			client, err := container.ConnectLXD()
			if err != nil {
				return err
			}

			// Check base image exists
			alias, _, err := client.GetImageAlias(cfg.BaseImage)
			if err != nil {
				return fmt.Errorf("base image %q not found — run lb first to build it", cfg.BaseImage)
			}

			tempName := "lb-base-upgrade-tmp"

			// Clean up any leftover temp container
			if container.ContainerExists(client, tempName) {
				log.Info("Cleaning up leftover temp container...")
				_ = container.StopContainer(client, tempName)
				op, err := client.DeleteInstance(tempName, true)
				if err == nil {
					_ = op.Wait()
				}
			}

			// Launch temp container from base image
			log.Info("Launching temp container from %q...", cfg.BaseImage)
			op, err := client.CreateInstance(api.InstancesPost{
				Name: tempName,
				Source: api.InstanceSource{
					Type:        "image",
					Fingerprint: alias.Target,
				},
			})
			if err != nil {
				return fmt.Errorf("creating temp container: %w", err)
			}
			if err := op.Wait(); err != nil {
				return fmt.Errorf("waiting for temp container: %w", err)
			}

			// Start it
			startOp, err := client.UpdateInstanceState(tempName, api.InstanceStatePut{Action: "start"}, "")
			if err != nil {
				return fmt.Errorf("starting temp container: %w", err)
			}
			if err := startOp.Wait(); err != nil {
				return fmt.Errorf("waiting for temp container start: %w", err)
			}

			// Wait for network
			container.WaitNetwork(client, tempName)

			// Run upgrade commands as root
			if len(cfg.UpgradeCommands) > 0 {
				log.Info("Running upgrade commands...")
				for _, uc := range cfg.UpgradeCommands {
					log.Info("  %s", truncateStr(uc, 80))
					out, exitCode, _ := container.ExecSimple(client, tempName, []string{"bash", "-c", uc})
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
						installAgent(client, tempName, agentName)
					}
				}
			}

			// Stop temp container
			if err := container.StopContainer(client, tempName); err != nil {
				log.Warn("Stop error: %v", err)
			}

			// Delete old base image
			delOp, err := client.DeleteImage(alias.Target)
			if err != nil {
				return fmt.Errorf("deleting old base image: %w", err)
			}
			if err := delOp.Wait(); err != nil {
				return fmt.Errorf("waiting for old base image deletion: %w", err)
			}

			// Publish temp container as new base image
			log.Info("Publishing updated base image...")
			pubOp, err := client.CreateImage(api.ImagesPost{
				Aliases: []api.ImageAlias{{Name: cfg.BaseImage}},
				Source: &api.ImagesPostSource{
					Type: "container",
					Name: tempName,
				},
			}, nil)
			if err != nil {
				return fmt.Errorf("publishing image: %w", err)
			}
			if err := pubOp.Wait(); err != nil {
				return fmt.Errorf("waiting for publish: %w", err)
			}

			// Delete temp container
			delInstOp, err := client.DeleteInstance(tempName, true)
			if err == nil {
				_ = delInstOp.Wait()
			}

			log.Ok("Base image %q upgraded", cfg.BaseImage)
			return nil
		},
	}

	cmd.Flags().BoolVar(&reinstallAgents, "agents", false, "Re-install all base agents")

	return cmd
}
