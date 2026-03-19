package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/popey/lincubate/internal/agent"
	"github.com/popey/lincubate/internal/config"
	"github.com/popey/lincubate/internal/container"
	"github.com/popey/lincubate/internal/hook"
	"github.com/popey/lincubate/internal/log"
	"github.com/popey/lincubate/internal/mount"
	"github.com/popey/lincubate/internal/seed"
	"github.com/spf13/cobra"
)

var (
	cfgFile string
	cfg     config.Config

	// CLI flag overrides
	flagGUI                    bool
	flagAllowClaudeAuth        bool
	flagAllowClaudeSettings    bool
	flagAllowClaudeSkills      bool
	flagAllowClaudeCommands    bool
	flagAllowClaudeGlobalCfg   bool
	flagAllowCursorAuth        bool
	flagAllowAiderAuth         bool
	flagAllowAiderGlobalCfg    bool
	flagAllowOpencodeAuth      bool
	flagAllowOpencodeGlobalCfg bool
	flagAllowGeminiAuth        bool
	flagAllowGeminiGlobalCfg   bool
	flagQuiet                  bool
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "lb [options] [agent] [-- agent-args...]",
		Short: "Launch AI coding agents inside sandboxed LXD containers",
		Long:  "lincubate (lb) launches AI coding agents inside sandboxed LXD containers with the host project directory bind-mounted in.",
		Args:  cobra.ArbitraryArgs,
		RunE:  runMain,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	// Global flags
	f := rootCmd.PersistentFlags()
	f.StringVarP(&cfgFile, "config", "c", "", "Use an alternative config file")
	f.BoolVar(&flagGUI, "gui", false, "Enable GUI app support (X11/Wayland/GPU)")
	f.BoolVar(&flagAllowClaudeAuth, "allow-claude-auth", false, "Copy Claude OAuth credentials into container")
	f.BoolVar(&flagAllowClaudeSettings, "allow-claude-settings", false, "Mount Claude settings.json (read-only)")
	f.BoolVar(&flagAllowClaudeSkills, "allow-claude-skills", false, "Mount Claude skills/ directory (read-only)")
	f.BoolVar(&flagAllowClaudeCommands, "allow-claude-commands", false, "Mount Claude commands/ directory (read-only)")
	f.BoolVar(&flagAllowClaudeGlobalCfg, "allow-claude-global-config", false, "Enable all Claude config sharing")
	f.BoolVar(&flagAllowCursorAuth, "allow-cursor-auth", false, "Copy Cursor auth.json into container")
	f.BoolVar(&flagAllowAiderAuth, "allow-aider-auth", false, "Copy Aider config into container")
	f.BoolVar(&flagAllowAiderGlobalCfg, "allow-aider-global-config", false, "Enable all Aider config sharing")
	f.BoolVar(&flagAllowOpencodeAuth, "allow-opencode-auth", false, "Copy OpenCode config into container")
	f.BoolVar(&flagAllowOpencodeGlobalCfg, "allow-opencode-global-config", false, "Enable all OpenCode config sharing")
	f.BoolVar(&flagAllowGeminiAuth, "allow-gemini-auth", false, "Copy Gemini config into container")
	f.BoolVar(&flagAllowGeminiGlobalCfg, "allow-gemini-global-config", false, "Enable all Gemini config sharing")
	f.BoolVarP(&flagQuiet, "quiet", "q", false, "Suppress info/warning log output")

	// Subcommands
	rootCmd.AddCommand(snapshotCmd())
	rootCmd.AddCommand(stopCmd())
	rootCmd.AddCommand(allStopCmd())
	rootCmd.AddCommand(upgradeCmd())
	rootCmd.AddCommand(baseUpgradeCmd())
	rootCmd.AddCommand(destroyCmd())
	rootCmd.AddCommand(baseDestroyCmd())
	rootCmd.AddCommand(generateConfigCmd())

	if err := rootCmd.Execute(); err != nil {
		log.Err("%v", err)
		os.Exit(1)
	}
}

func loadConfig() error {
	if flagQuiet {
		log.SetQuiet(true)
	}
	path := config.ResolveConfigPath(cfgFile)
	if path != "" {
		log.Info("Config: %s", path)
	}
	var err error
	cfg, err = config.Load(path)
	if err != nil {
		return err
	}
	applyCLIOverrides()
	cfg.ResolveUmbrellas()
	return nil
}

func applyCLIOverrides() {
	if flagGUI {
		cfg.GUI = true
	}
	if flagAllowClaudeAuth {
		cfg.Claude.AllowAuth = true
	}
	if flagAllowClaudeSettings {
		cfg.Claude.AllowSettings = true
	}
	if flagAllowClaudeSkills {
		cfg.Claude.AllowSkills = true
	}
	if flagAllowClaudeCommands {
		cfg.Claude.AllowCommands = true
	}
	if flagAllowClaudeGlobalCfg {
		cfg.Claude.AllowGlobalConfig = true
	}
	if flagAllowCursorAuth {
		cfg.Cursor.AllowAuth = true
	}
	if flagAllowAiderAuth {
		cfg.Aider.AllowAuth = true
	}
	if flagAllowAiderGlobalCfg {
		cfg.Aider.AllowGlobalConfig = true
	}
	if flagAllowOpencodeAuth {
		cfg.Opencode.AllowAuth = true
	}
	if flagAllowOpencodeGlobalCfg {
		cfg.Opencode.AllowGlobalConfig = true
	}
	if flagAllowGeminiAuth {
		cfg.Gemini.AllowAuth = true
	}
	if flagAllowGeminiGlobalCfg {
		cfg.Gemini.AllowGlobalConfig = true
	}
}

func runMain(cmd *cobra.Command, args []string) error {
	if err := loadConfig(); err != nil {
		return err
	}

	// Parse agent name and agent args
	var agentName string
	var agentArgs []string

	if len(args) > 0 {
		agentName = args[0]
		agentArgs = args[1:]
	}

	// Validate agent if specified
	if agentName != "" && !agent.IsValid(agentName) {
		return fmt.Errorf("unknown agent: %s", agentName)
	}

	// Check if agent forces GUI mode
	if agentName != "" {
		if a, ok := agent.Lookup(agentName); ok && a.ForceGUI {
			cfg.GUI = true
		}
	}

	// Derive container name
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}
	containerName := container.DeriveContainerName(cwd)

	log.Info("Agent: %s", orDefault(agentName, "(shell)"))
	log.Info("Container: %s", containerName)
	log.Info("Project: %s", cwd)

	// Connect to LXD
	client, err := container.ConnectLXD()
	if err != nil {
		return err
	}

	// Container lifecycle
	if container.ContainerExists(client, containerName) {
		if err := container.StartExisting(client, containerName, cfg); err != nil {
			return err
		}
	} else {
		if err := container.CreateContainer(client, containerName, cwd, cfg); err != nil {
			return err
		}
	}

	// Install agent if needed
	if agentName != "" {
		agentDef, _ := agent.Lookup(agentName)
		if agentDef.AlwaysInstall || !agentInstalled(client, containerName, agentName, cfg.ContainerUser) {
			installAgent(client, containerName, agentName)
		}
	}

	// Mount/copy credentials AFTER agent install
	mount.SetupCredentials(client, containerName, cfg)

	if agentName != "" {
		// Run pre-agent hooks
		hook.RunPreAgentHooks(client, containerName, cfg)

		// Seed Claude config
		if cfg.SeedClaudeConfig {
			seed.SeedClaudeConfig(cwd)
		}
	}

	// UID/GID inside the container — matches useradd -u 1000 in base image build
	const containerUID, containerGID uint32 = 1000, 1000

	execOpts := &container.ExecOpts{
		User:  containerUID,
		Group: containerGID,
		Cwd:   cfg.ContainerProjectDir,
		Environment: map[string]string{
			"TERM": os.Getenv("TERM"),
			"HOME": fmt.Sprintf("/home/%s", cfg.ContainerUser),
			"USER": cfg.ContainerUser,
			"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		},
	}
	if execOpts.Environment["TERM"] == "" {
		execOpts.Environment["TERM"] = "xterm-256color"
	}

	// Shell mode — no agent
	if agentName == "" {
		// Ignore exit code — non-zero is normal for interactive shells
		container.ExecInteractive(client, containerName, []string{
			"bash", "--login", "-i",
		}, execOpts)
		log.Info("Exited container %s", containerName)
		return nil
	}

	// Launch agent (ignore exit code — agent may exit non-zero normally)
	agentDef, _ := agent.Lookup(agentName)
	launchCmd := buildAgentCommand(agentDef, agentArgs, cfg)
	container.ExecInteractive(client, containerName, []string{
		"bash", "--login", "-c", launchCmd,
	}, execOpts)

	// Post-agent hooks (ignore agent exit code)
	hook.RunPostAgentHooks(client, containerName, cfg)

	// Drop into shell so user can restart agent or inspect
	log.Info("Dropping into container shell (exit to return to host)")
	container.ExecInteractive(client, containerName, []string{
		"bash", "--login", "-i",
	}, execOpts)

	log.Info("Exited container %s", containerName)
	return nil
}

func agentInstalled(client container.LXDClient, containerName, agentName, user string) bool {
	a, ok := agent.Lookup(agentName)
	if !ok {
		return false
	}
	pathPreamble := agent.PathPreamble()
	cmd := []string{"su", "-", user, "bash", "-c", pathPreamble + "command -v " + a.Binary}
	_, exitCode, _ := container.ExecSimple(client, containerName, cmd)
	return exitCode == 0
}

func installAgent(client container.LXDClient, containerName, agentName string) {
	log.Info("Installing agent: %s", agentName)
	pathPreamble := agent.PathPreamble()
	rootCmds, userCmds := agent.InstallCommands(agentName, cfg.ContainerUser)
	failed := false

	for _, rc := range rootCmds {
		out, exitCode, _ := container.ExecSimple(client, containerName, []string{"bash", "-c", rc})
		if exitCode != 0 {
			log.Warn("Root install failed for %s (exit %d): %s", agentName, exitCode, strings.TrimSpace(out))
			failed = true
		}
	}

	for _, uc := range userCmds {
		cmd := []string{"su", "-", cfg.ContainerUser, "bash", "-c", pathPreamble + uc}
		out, exitCode, _ := container.ExecSimple(client, containerName, cmd)
		if exitCode != 0 {
			log.Warn("Install failed for %s (exit %d): %s", agentName, exitCode, strings.TrimSpace(out))
			failed = true
		}
	}

	if failed {
		log.Err("Agent %s failed to install — try running lb %s again to retry", agentName, agentName)
	}
}

func buildAgentCommand(a agent.Agent, args []string, cfg config.Config) string {
	var parts []string

	if a.NeedsNvm {
		parts = append(parts, agent.NvmPreamble())
	}

	parts = append(parts, a.Binary)

	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}

	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	// Use single quotes, escaping any embedded single quotes
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
