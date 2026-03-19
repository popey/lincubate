package agent

// InstallCommands returns the commands needed to install an agent inside a container.
// Returns (rootCmds, userCmds) - commands to run as root and as the container user respectively.
func InstallCommands(name, user string) (rootCmds []string, userCmds []string) {
	nvm := NvmPreamble()

	switch name {
	case "claude":
		userCmds = []string{`curl -fsSL https://claude.ai/install.sh | bash`}

	case "opencode":
		userCmds = []string{
			`mkdir -p "$HOME/.local/bin" && curl -fL -o /tmp/opencode.tar.gz "https://github.com/anomalyco/opencode/releases/latest/download/opencode-linux-$(uname -m | sed 's/x86_64/x64/;s/aarch64/arm64/').tar.gz" && tar -xzf /tmp/opencode.tar.gz -C "$HOME/.local/bin" opencode && rm -f /tmp/opencode.tar.gz`,
		}

	case "gemini":
		userCmds = []string{nvm + `npm install -g @google/gemini-cli@latest 2>&1 | tail -1`}

	case "copilot":
		userCmds = []string{`curl -fsSL https://gh.io/copilot-install | bash`}

	case "aider":
		rootCmds = []string{`apt-get install -y -qq python3-pip python3-venv pipx > /dev/null`}
		userCmds = []string{
			`pipx ensurepath`,
			`pipx install --force aider-chat`,
		}

	case "codex":
		rootCmds = []string{`apt-get install -y -qq bubblewrap > /dev/null`}
		userCmds = []string{nvm + `npm install -g @openai/codex@latest 2>&1 | tail -1`}

	case "cursor":
		userCmds = []string{`curl -fsSL https://cursor.com/install | bash`}

	case "cursor-gui":
		rootCmds = []string{
			`DEB_URL=$(curl -s "https://cursor.com/api/download?platform=linux-x64&releaseTrack=stable" | grep -o '"debUrl":"[^"]*"' | cut -d'"' -f4) && curl -fL "$DEB_URL" -o /tmp/cursor.deb && dpkg -i /tmp/cursor.deb || true && apt-get install -f -y && rm -f /tmp/cursor.deb`,
		}

	case "windsurf-gui":
		rootCmds = []string{
			`apt-get install -y -qq wget gpg > /dev/null`,
			`wget -qO- "https://windsurf-stable.codeiumdata.com/wVxQEIWkwPUEAGf3/windsurf.gpg" | gpg --dearmor > /tmp/windsurf-stable.gpg && install -D -o root -g root -m 644 /tmp/windsurf-stable.gpg /etc/apt/keyrings/windsurf-stable.gpg && rm -f /tmp/windsurf-stable.gpg`,
			`echo "deb [arch=amd64 signed-by=/etc/apt/keyrings/windsurf-stable.gpg] https://windsurf-stable.codeiumdata.com/wVxQEIWkwPUEAGf3/apt stable main" > /etc/apt/sources.list.d/windsurf.list`,
			`apt-get update -qq && apt-get install -y -qq windsurf > /dev/null`,
		}
	}

	return rootCmds, userCmds
}

// NeedsNvmForInstall returns true if any agent in the list requires npm/nvm.
func NeedsNvmForInstall(agents []string) bool {
	for _, name := range agents {
		a, ok := Registry[name]
		if ok && a.NeedsNvm {
			return true
		}
	}
	return false
}
