package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/BurntSushi/toml"
	"github.com/popey/lincubate/internal/agent"
)

var validUsername = regexp.MustCompile(`^[a-z_][a-z0-9_-]*$`)

type ClaudeConfig struct {
	AllowAuth         bool `toml:"allow_auth"`
	AllowSettings     bool `toml:"allow_settings"`
	AllowSkills       bool `toml:"allow_skills"`
	AllowCommands     bool `toml:"allow_commands"`
	AllowGlobalConfig bool `toml:"allow_global_config"`
}

type CursorConfig struct {
	AllowAuth bool `toml:"allow_auth"`
}

type AiderConfig struct {
	AllowAuth         bool `toml:"allow_auth"`
	AllowGlobalConfig bool `toml:"allow_global_config"`
}

type OpencodeConfig struct {
	AllowAuth         bool `toml:"allow_auth"`
	AllowGlobalConfig bool `toml:"allow_global_config"`
}

type GeminiConfig struct {
	AllowAuth         bool `toml:"allow_auth"`
	AllowGlobalConfig bool `toml:"allow_global_config"`
}

// BaseAgents can be "all", "none", or a list of agent names.
type BaseAgents struct {
	Mode  string   // "all", "none", or "list"
	Names []string // populated when Mode == "list"
}

func (b *BaseAgents) UnmarshalTOML(data any) error {
	switch v := data.(type) {
	case string:
		if v != "all" && v != "none" {
			return fmt.Errorf("base_agents must be \"all\", \"none\", or a list of agent names")
		}
		b.Mode = v
		return nil
	case []any:
		b.Mode = "list"
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return fmt.Errorf("base_agents list items must be strings")
			}
			b.Names = append(b.Names, s)
		}
		return nil
	default:
		return fmt.Errorf("base_agents must be \"all\", \"none\", or a list of agent names")
	}
}

type Config struct {
	Image               string   `toml:"image"`
	BaseImage           string   `toml:"base_image"`
	ContainerUser       string   `toml:"container_user"`
	ContainerProjectDir string   `toml:"container_project_dir"`
	AptPackages         []string `toml:"apt_packages"`
	Installers          []string `toml:"installers"`
	Updaters            []string `toml:"updaters"`
	UpgradeCommands     []string `toml:"upgrade_commands"`
	PreAgentHooks       []string `toml:"pre_agent_hooks"`
	PreAgentHooksInteractive []string `toml:"pre_agent_hooks_interactive"`
	PostAgentHooks      []string `toml:"post_agent_hooks"`
	GUI                 bool     `toml:"gui"`
	SeedClaudeConfig    bool     `toml:"seed_claude_config"`
	CredentialEnv       []string `toml:"credential_env"`
	BaseAgentsRaw       BaseAgents `toml:"base_agents"`

	Claude   ClaudeConfig   `toml:"claude"`
	Cursor   CursorConfig   `toml:"cursor"`
	Aider    AiderConfig    `toml:"aider"`
	Opencode OpencodeConfig `toml:"opencode"`
	Gemini   GeminiConfig   `toml:"gemini"`
}

func Defaults() Config {
	return Config{
		Image:               "ubuntu:24.04",
		BaseImage:           "lincubate-base",
		ContainerUser:       "ubuntu",
		ContainerProjectDir: "/home/ubuntu/project",
		AptPackages:         []string{"curl", "git", "build-essential", "unzip"},
		Installers: []string{
			`if [ ! -d "$HOME/.nvm" ]; then curl -fsSL https://raw.githubusercontent.com/nvm-sh/nvm/v0.40.1/install.sh | bash; fi; export NVM_DIR="$HOME/.nvm"; [ -s "$NVM_DIR/nvm.sh" ] && . "$NVM_DIR/nvm.sh"; nvm install --lts`,
		},
		Updaters:                 []string{},
		UpgradeCommands: []string{
			"apt-get update -qq && apt-get upgrade -y -qq",
		},
		PreAgentHooks:            []string{},
		PreAgentHooksInteractive: []string{},
		PostAgentHooks:           []string{},
		GUI:                      false,
		SeedClaudeConfig:         true,
		CredentialEnv:            []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY"},
		BaseAgentsRaw:            BaseAgents{Mode: "all"},
	}
}

// ResolveBaseAgents returns the list of agent names to pre-install.
func (c *Config) ResolveBaseAgents() []string {
	switch c.BaseAgentsRaw.Mode {
	case "none":
		return nil
	case "list":
		return c.BaseAgentsRaw.Names
	default: // "all"
		return agent.AllAgentNames()
	}
}

// ResolveUmbrellas expands umbrella flags.
func (c *Config) ResolveUmbrellas() {
	if c.Claude.AllowGlobalConfig {
		c.Claude.AllowAuth = true
		c.Claude.AllowSettings = true
		c.Claude.AllowSkills = true
		c.Claude.AllowCommands = true
	}
	if c.Aider.AllowGlobalConfig {
		c.Aider.AllowAuth = true
	}
	if c.Opencode.AllowGlobalConfig {
		c.Opencode.AllowAuth = true
	}
	if c.Gemini.AllowGlobalConfig {
		c.Gemini.AllowAuth = true
	}
}

// Load loads the config from the given path, falling back to defaults.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("reading config: %w", err)
	}

	if err := toml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parsing config: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return cfg, err
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if !validUsername.MatchString(c.ContainerUser) {
		return fmt.Errorf("invalid container_user %q: must match [a-z_][a-z0-9_-]*", c.ContainerUser)
	}
	if !filepath.IsAbs(c.ContainerProjectDir) {
		return fmt.Errorf("invalid container_project_dir %q: must be an absolute path", c.ContainerProjectDir)
	}
	return nil
}

// ResolveConfigPath finds the config file to use.
func ResolveConfigPath(explicit string) string {
	if explicit != "" {
		return explicit
	}

	// Next to the binary
	exe, err := os.Executable()
	if err == nil {
		p := filepath.Join(filepath.Dir(exe), "lb.toml")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	// XDG config
	xdgConfig := os.Getenv("XDG_CONFIG_HOME")
	if xdgConfig == "" {
		home, _ := os.UserHomeDir()
		xdgConfig = filepath.Join(home, ".config")
	}
	p := filepath.Join(xdgConfig, "lincubate", "lb.toml")
	if _, err := os.Stat(p); err == nil {
		return p
	}

	return "" // no config file found, use defaults
}

// DefaultConfigContent returns the full default config with comments.
func DefaultConfigContent() string {
	return `# Container settings
image = "ubuntu:24.04"
base_image = "lincubate-base"
container_user = "ubuntu"
container_project_dir = "/home/ubuntu/project"

# Packages installed via apt during base image build
apt_packages = ["curl", "git", "build-essential", "unzip"]

# Shell commands run as container_user during base image build (first launch)
installers = [
    '''if [ ! -d "$HOME/.nvm" ]; then curl -fsSL https://raw.githubusercontent.com/nvm-sh/nvm/v0.40.1/install.sh | bash; fi; export NVM_DIR="$HOME/.nvm"; [ -s "$NVM_DIR/nvm.sh" ] && . "$NVM_DIR/nvm.sh"; nvm install --lts'''
]

# Shell commands run as container_user on every re-launch of an existing container
updaters = []

# Shell commands run as root during lb upgrade
upgrade_commands = ["apt-get update -qq && apt-get upgrade -y -qq"]

# Hooks run inside container as container_user in the project directory
pre_agent_hooks = []
pre_agent_hooks_interactive = []
post_agent_hooks = []

# GUI support
gui = false

# Claude config seeding
seed_claude_config = true

# Environment variables forwarded from host into the container
credential_env = ["ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY"]

# Agents to pre-install in the base image
# "all" | "none" | ["claude", "aider", ...]
base_agents = "all"

# Agent credential sharing — all off by default, enable per-project as needed
# NOTE: [sections] must come last in TOML — all top-level keys must be above.
[claude]
allow_auth = false
allow_settings = false
allow_skills = false
allow_commands = false
allow_global_config = false

[cursor]
allow_auth = false

[aider]
allow_auth = false
allow_global_config = false

[opencode]
allow_auth = false
allow_global_config = false

[gemini]
allow_auth = false
allow_global_config = false
`
}
