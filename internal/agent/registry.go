package agent

type Agent struct {
	Name          string
	Binary        string
	NeedsNvm      bool
	ForceGUI      bool // Automatically enable GUI mode when this agent is selected
	AlwaysInstall bool // Skip the "already installed?" check and always run install
}

var Registry = map[string]Agent{
	"claude":       {Name: "claude", Binary: "claude"},
	"codex":        {Name: "codex", Binary: "codex", NeedsNvm: true},
	"cursor":       {Name: "cursor", Binary: "cursor-agent"},
	"cursor-gui":   {Name: "cursor-gui", Binary: "cursor", ForceGUI: true, AlwaysInstall: true},
	"windsurf-gui": {Name: "windsurf-gui", Binary: "windsurf", ForceGUI: true, AlwaysInstall: true},
	"opencode":     {Name: "opencode", Binary: "opencode"},
	"gemini":       {Name: "gemini", Binary: "gemini", NeedsNvm: true},
	"copilot":      {Name: "copilot", Binary: "copilot"},
	"aider":        {Name: "aider", Binary: "aider"},
}

// AllAgentNames returns the names of all agents suitable for base image pre-installation.
// GUI-only agents (cursor-gui, windsurf-gui) are excluded.
func AllAgentNames() []string {
	return []string{"claude", "opencode", "gemini", "copilot", "aider", "codex", "cursor"}
}

func Lookup(name string) (Agent, bool) {
	a, ok := Registry[name]
	return a, ok
}

func IsValid(name string) bool {
	_, ok := Registry[name]
	return ok
}

// NvmPreamble returns the shell preamble to source nvm.
func NvmPreamble() string {
	return `export NVM_DIR="$HOME/.nvm"; [ -s "$NVM_DIR/nvm.sh" ] && . "$NVM_DIR/nvm.sh"; `
}

// PathPreamble returns the PATH export prepended to all in-container commands.
func PathPreamble() string {
	return `export PATH="$HOME/.local/bin:$HOME/.cargo/bin:$HOME/.nvm/versions/node/$(ls $HOME/.nvm/versions/node/ 2>/dev/null | tail -1)/bin:$HOME/.local/share/uv/bin:/usr/local/go/bin:$HOME/go/bin:$PATH"; `
}
