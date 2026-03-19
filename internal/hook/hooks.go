package hook

import (
	"strings"

	"github.com/popey/lincubate/internal/agent"
	"github.com/popey/lincubate/internal/config"
	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/log"
)

// RunPreAgentHooks runs non-interactive and interactive pre-agent hooks.
func RunPreAgentHooks(client container.LXDClient, containerName string, cfg config.Config) {
	pathPreamble := agent.PathPreamble()
	projectDir := cfg.ContainerProjectDir

	for _, hook := range cfg.PreAgentHooks {
		cmd := []string{"su", "-", cfg.ContainerUser, "bash", "-c",
			pathPreamble + "cd " + projectDir + " && " + hook}
		out, _, err := container.ExecSimple(client, containerName, cmd)
		if err != nil {
			log.Warn("Pre-agent hook failed: %s\n%s", hook, strings.TrimSpace(out))
		}
	}

	for _, hook := range cfg.PreAgentHooksInteractive {
		cmd := []string{"su", "-", cfg.ContainerUser, "bash", "-c",
			pathPreamble + "cd " + projectDir + " && " + hook}
		// Interactive hooks need TTY
		if err := container.ExecInteractive(client, containerName, cmd, nil); err != nil {
			log.Warn("Interactive pre-agent hook failed: %s", hook)
		}
	}
}

// RunPostAgentHooks runs post-agent hooks.
func RunPostAgentHooks(client container.LXDClient, containerName string, cfg config.Config) {
	pathPreamble := agent.PathPreamble()
	projectDir := cfg.ContainerProjectDir

	for _, hook := range cfg.PostAgentHooks {
		cmd := []string{"su", "-", cfg.ContainerUser, "bash", "-c",
			pathPreamble + "cd " + projectDir + " && " + hook}
		out, _, err := container.ExecSimple(client, containerName, cmd)
		if err != nil {
			log.Warn("Post-agent hook failed: %s\n%s", hook, strings.TrimSpace(out))
		}
	}
}
