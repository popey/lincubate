package main

import (
	"fmt"
	"os"

	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/log"
	"github.com/spf13/cobra"
)

func stopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the container for the current directory",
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

			if !container.ContainerRunning(client, name) {
				log.Info("Container %s is already stopped", name)
				return nil
			}

			log.Info("Stopping container %s...", name)
			if err := container.StopContainer(client, name); err != nil {
				return fmt.Errorf("stopping container: %w", err)
			}

			log.Ok("Container %s stopped", name)
			return nil
		},
	}
}
