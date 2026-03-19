package main

import (
	"github.com/canonical/lxd/shared/api"
	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/log"
	"github.com/spf13/cobra"
)

func allStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "all-stop",
		Short: "Stop all running lincubate containers",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := container.ConnectLXD()
			if err != nil {
				return err
			}

			instances, err := container.ListLBContainers(client)
			if err != nil {
				return err
			}

			var running []api.Instance
			for _, inst := range instances {
				if inst.StatusCode == api.Running {
					running = append(running, inst)
				}
			}

			if len(running) == 0 {
				log.Info("No running lincubate containers found")
				return nil
			}

			log.Info("Stopping %d container(s)...", len(running))
			for _, inst := range running {
				log.Info("Stopping %s...", inst.Name)
				if err := container.StopContainer(client, inst.Name); err != nil {
					log.Warn("Failed to stop %s: %v", inst.Name, err)
				}
			}

			log.Ok("All lincubate containers stopped")
			return nil
		},
	}
}
