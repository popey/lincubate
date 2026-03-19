package main

import (
	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/log"
	"github.com/spf13/cobra"
)

func baseDestroyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "base-destroy",
		Short: "Delete the base image so the next run rebuilds from scratch",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := loadConfig(); err != nil {
				return err
			}

			client, err := container.ConnectLXD()
			if err != nil {
				return err
			}

			alias, _, err := client.GetImageAlias(cfg.BaseImage)
			if err != nil {
				log.Warn("Base image %q not found — nothing to delete", cfg.BaseImage)
				return nil
			}

			op, err := client.DeleteImage(alias.Target)
			if err != nil {
				return err
			}
			if err := op.Wait(); err != nil {
				return err
			}

			log.Ok("Base image %q deleted — next run will rebuild", cfg.BaseImage)
			return nil
		},
	}
}
