package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/popey/lincubate/internal/config"
	"github.com/popey/lincubate/internal/log"
	"github.com/spf13/cobra"
)

func generateConfigCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "generate-config",
		Short: "Write default config to a file",
		RunE: func(cmd *cobra.Command, args []string) error {
			target := cfgFile
			if target == "" {
				xdgConfig := os.Getenv("XDG_CONFIG_HOME")
				if xdgConfig == "" {
					home, _ := os.UserHomeDir()
					xdgConfig = filepath.Join(home, ".config")
				}
				target = filepath.Join(xdgConfig, "lincubate", "lb.toml")
			}

			if _, err := os.Stat(target); err == nil {
				return fmt.Errorf("file already exists: %s", target)
			}

			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return fmt.Errorf("creating directory: %w", err)
			}

			content := config.DefaultConfigContent()
			if err := os.WriteFile(target, []byte(content), 0644); err != nil {
				return fmt.Errorf("writing config: %w", err)
			}

			log.Ok("Config written to %s", target)
			return nil
		},
	}
}
