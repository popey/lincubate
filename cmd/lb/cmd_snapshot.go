package main

import (
	"fmt"
	"os"

	"github.com/canonical/lxd/shared/api"
	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/log"
	"github.com/spf13/cobra"
)

func snapshotCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "snapshot",
		Short: "Stop container, publish as base image, restart",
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
				return fmt.Errorf("container %s does not exist", name)
			}

			log.Info("Snapshotting container %s as %q...", name, cfg.BaseImage)

			// Stop
			if err := container.StopContainer(client, name); err != nil {
				log.Warn("Stop error: %v", err)
			}

			// Delete existing image if present
			if alias, _, err := client.GetImageAlias(cfg.BaseImage); err == nil {
				delOp, err := client.DeleteImage(alias.Target)
				if err != nil {
					return fmt.Errorf("deleting old base image: %w", err)
				}
				if err := delOp.Wait(); err != nil {
					return fmt.Errorf("waiting for old base image deletion: %w", err)
				}
			}

			// Publish
			op, err := client.CreateImage(api.ImagesPost{
				Aliases: []api.ImageAlias{{Name: cfg.BaseImage}},
				Source: &api.ImagesPostSource{
					Type: "container",
					Name: name,
				},
			}, nil)
			if err != nil {
				return fmt.Errorf("publishing image: %w", err)
			}
			if err := op.Wait(); err != nil {
				return fmt.Errorf("waiting for publish: %w", err)
			}

			// Restart
			if err := container.StartExisting(client, name, cfg); err != nil {
				return fmt.Errorf("restarting: %w", err)
			}

			log.Ok("Snapshot complete — base image updated to %q", cfg.BaseImage)
			return nil
		},
	}
}
