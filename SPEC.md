# lincubate (lb) — Go Reimplementation Technical Specification

## 1. Overview

lincubate (`lb`) launches AI coding agents inside sandboxed LXD containers with the host project directory bind-mounted in. The user's IDE runs on the host; the agent runs isolated inside the container. Files are shared seamlessly via UID-mapped bind mounts.

This document specifies the behaviour of the current ~1200-line Bash implementation in enough detail to produce a functionally equivalent Go binary from scratch, using the LXD Go client library instead of shelling out to the `lxc` CLI.

### 1.1 Design goals for the Go port

- Single static binary, no runtime dependencies beyond a running LXD daemon.
- Use the [canonical/lxd](https://github.com/canonical/lxd) Go client library (`client` package) for all container operations — no shelling out to `lxc`.
- Preserve the existing CLI UX exactly (`lb claude`, `lb destroy`, etc.).
- Replace shell-sourced `.conf` files with a structured format (TOML recommended) while keeping the same config surface area.
- Maintain testability: separate pure logic from LXD I/O behind interfaces.

---

## 2. CLI Interface

### 2.1 Top-level usage

```
lb [options] [agent] [-- agent-args...]
lb [options] <subcommand>
```

### 2.2 Subcommands

| Subcommand | Description |
|---|---|
| *(none)* | Set up container, drop into interactive bash shell |
| `snapshot` | Stop container, publish as base image, restart |
| `destroy` | Force-delete the container for the current directory |
| `base-destroy` | Delete the base image so the next run rebuilds from scratch |
| `--generate-config` | Write default config to a file (respects `-c`; refuses to overwrite) |

### 2.3 Agents

| Agent name | Binary / launch command | Install method | Needs nvm/Node |
|---|---|---|---|
| `claude` | `claude` | `curl \| bash` (claude.ai/install.sh) | No |
| `codex` | `codex` | `npm install -g @openai/codex@latest` | Yes |
| `cursor` | `cursor-agent` | `curl \| bash` (cursor.com/install) | No |
| `cursor-gui` | `cursor --no-sandbox` | `.deb` download + `dpkg` install | No |
| `opencode` | `opencode` | `curl \| bash` (opencode.ai/install) | No |
| `gemini` | `gemini` | `npm install -g @google/gemini-cli@latest` | Yes |
| `copilot` | `copilot` | `curl \| bash` (gh.io/copilot-install) | No |
| `aider` | `aider` | `pipx install --force aider-chat` | No (needs pipx/python3) |

When no agent is specified, the tool drops the user into an interactive bash shell at the project directory inside the container.

### 2.4 Options

```
-c, --config FILE               Use an alternative config file
-h, --help                      Show help and exit

--allow-claude-auth              Copy Claude OAuth credentials into container
--allow-claude-settings          Mount Claude settings.json (read-only)
--allow-claude-skills            Mount Claude skills/ directory (read-only)
--allow-claude-commands          Mount Claude commands/ directory (read-only)
--allow-claude-global-config     Enable all Claude config sharing (umbrella)

--allow-cursor-auth              Copy Cursor auth.json into container

--allow-aider-auth               Copy Aider config into container
--allow-aider-global-config      Enable all Aider config sharing (umbrella)

--allow-opencode-auth            Copy OpenCode config into container
--allow-opencode-global-config   Enable all OpenCode config sharing (umbrella)

--allow-gemini-auth              Copy Gemini config into container
--allow-gemini-global-config     Enable all Gemini config sharing (umbrella)

--gui                            Enable GUI app support (X11/Wayland/GPU)
```

CLI flags override config file values. Umbrella flags (`*_global_config`) set all their child flags to true.

### 2.5 Argument parsing

1. Parse global options (flags and `-c`) by consuming arguments left-to-right until an unrecognised argument is hit.
2. The first non-option argument is the agent name or subcommand.
3. If `--` appears, everything after it becomes agent arguments.
4. If no `--` appears, remaining arguments after the agent name are still passed as agent arguments.

---

## 3. Configuration

### 3.1 Config resolution order (first match wins)

1. Explicit `-c FILE`
2. `lb.toml` (or `lb.conf` for backwards compat) next to the binary
3. `$XDG_CONFIG_HOME/lincubate/lb.toml` (default: `~/.config/lincubate/lb.toml`)
4. Built-in defaults (no config file needed — the tool must work with zero config)

### 3.2 Config schema

The Go implementation should use a structured format. Recommended: TOML. The full set of fields with defaults:

```toml
# Container settings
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

# Hooks run inside container as container_user in the project directory
pre_agent_hooks = []
pre_agent_hooks_interactive = []   # These get a TTY allocated
post_agent_hooks = []

# GUI support
gui = false

# Claude config seeding — copy lb_CLAUDE.md / lb_.claude/ templates into new projects
seed_claude_config = true

# Agent credential sharing
[claude]
allow_auth = true             # Copy ~/.claude/.credentials.json + ~/.claude.json
allow_settings = false        # Mount ~/.claude/settings.json (read-only)
allow_skills = false          # Mount ~/.claude/skills/ (read-only)
allow_commands = false        # Mount ~/.claude/commands/ (read-only)
allow_global_config = false   # Umbrella: sets all above to true

[cursor]
allow_auth = true             # Copy ~/.config/cursor/auth.json

[aider]
allow_auth = false            # Copy ~/.aider.conf.yml
allow_global_config = false

[opencode]
allow_auth = false            # Copy ~/.config/opencode/config.json
allow_global_config = false

[gemini]
allow_auth = false            # Copy ~/.config/gemini/config.json
allow_global_config = false

# Environment variables forwarded from host into the container
credential_env = ["ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY"]

# Agents to pre-install in the base image
# "all" | "none" | ["claude", "aider", ...]
base_agents = "all"
```

### 3.3 Config override precedence

1. Built-in defaults (hardcoded in Go struct tags or init)
2. Config file values (override defaults)
3. CLI flags (override config file — only the flags that were explicitly passed)

### 3.4 Umbrella flag resolution

After merging config + CLI overrides, resolve umbrella flags:

- If `claude.allow_global_config` is true, set `claude.allow_auth`, `claude.allow_settings`, `claude.allow_skills`, `claude.allow_commands` all to true.
- If `aider.allow_global_config` is true, set `aider.allow_auth` to true.
- If `opencode.allow_global_config` is true, set `opencode.allow_auth` to true.
- If `gemini.allow_global_config` is true, set `gemini.allow_auth` to true.

### 3.5 `--generate-config`

Write the full default config (with comments) to the target path. If `-c` was given, use that path; otherwise default to `$XDG_CONFIG_HOME/lincubate/lb.toml`. Refuse to overwrite an existing file (exit 1 with error message). Create parent directories as needed.

---

## 4. Container Naming

The container name is derived deterministically from the current working directory:

```
name = realpath(CWD)
name = strip prefix "$HOME/"
name = replace "/" with "-"
name = remove any character not in [a-zA-Z0-9-]
name = strip leading hyphens
```

Example: `~/Projects/MyGame` becomes `Projects-MyGame`.

This means one container per project directory. Running `lb` from the same directory always targets the same container.

---

## 5. Container Lifecycle

### 5.1 State detection

- **Exists**: Query LXD for a container with the derived name.
- **Running**: Check that the container's status is "Running".

### 5.2 Flow: container does not exist

```
create_container:
  1. If base image does not exist → build_base_image (see 5.3)
  2. Launch container from base_image
  3. Wait for container ready (see 5.5)
  4. Add disk device: source=PROJECT_DIR, path=container_project_dir
  5. Set raw.idmap = "both 1000 1000"
  6. Restart container (force), wait for ready
     - If restart fails (raw.idmap not supported): unset raw.idmap, stop, start, wait
  7. Setup terminfo
  8. Setup GUI (if enabled)
  9. chown /home/<user>/ (excluding project mount) to container_user
  10. Forward credential_env
```

### 5.3 Flow: build base image

```
build_base_image:
  1. Launch a temporary container ("lb-build-<pid>") from the configured `image`
  2. Wait for container ready (including cloud-init + network)
  3. Ensure container_user exists (useradd -m -s /bin/bash -u 1000 if missing)
  4. Set raw.idmap = "both 1000 1000", restart
     - If fails: unset, stop, start, wait (with skip_cloud_init)
  5. Ensure bash, curl, sudo are installed (apt-get or apk)
  6. install_base_deps:
     a. apt-get install all apt_packages
     b. Run each installer as container_user with PATH preamble
  7. install_base_agents (see 5.4)
  8. chown /home/<user> to container_user
  9. Stop container (force)
  10. Publish as base_image (--force to overwrite)
  11. Delete temporary container (force)
```

### 5.4 Base agent pre-installation

Resolve `base_agents`:
- `"all"` → all supported agents: `[claude, opencode, gemini, copilot, aider, codex, cursor]` (note: `cursor-gui` is NOT included)
- `"none"` → empty list
- Array → use as-is

Before installing, if any agent needs npm (gemini, codex), ensure Node.js is available by running the nvm installer.

For each agent in the resolved list, run its install function (see Section 8).

### 5.5 Wait-for-container logic

**Basic wait** (used everywhere): Poll `lxc exec <name> -- true` every 1s, up to 30 retries. Fail if container never becomes exec-ready.

**Cloud-init wait**: If `cloud-init` exists in the container, run `cloud-init status --wait`. Ignore errors.

**Network wait**: Poll connectivity by trying (in order) `curl -sf https://example.com`, `wget -q -O /dev/null https://example.com`, `ping -c1 -W2 example.com`. Retry every 1s, up to 15 times. If still no network after 15 tries, warn but continue.

**Quiet wait**: Same as basic wait but only 10 retries, no cloud-init or network check. Returns success/failure instead of aborting.

The full wait sequence for new containers: basic wait → cloud-init wait → network wait.

### 5.6 Flow: container already exists

```
start_container:
  1. If already running → return
  2. lxc start
     - If start fails but container is now running → warn and continue
     - If start genuinely fails → unset raw.idmap, retry start
  3. Wait for container ready (basic + cloud-init + network)

Then:
  4. Setup terminfo
  5. Setup GUI
  6. Forward credential_env
  7. Run updaters
```

### 5.7 PATH preamble

All installers, updaters, and hooks execute with this PATH prepended:

```bash
export PATH="$HOME/.local/bin:$HOME/.cargo/bin:$HOME/.nvm/versions/node/$(ls $HOME/.nvm/versions/node/ 2>/dev/null | tail -1)/bin:$HOME/.local/share/uv/bin:/usr/local/go/bin:$HOME/go/bin:$PATH"
```

This ensures tools installed by earlier installers (nvm, cargo, uv) are available to later commands.

---

## 6. Subcommands

### 6.1 `snapshot`

1. Verify container exists (error if not).
2. Force-stop the container.
3. Publish container as `base_image` (with `--force` / overwrite alias).
4. Start the container again.

### 6.2 `destroy`

1. Verify container exists (error if not).
2. Force-delete the container.
3. Project files on the host are NOT affected.

### 6.3 `base-destroy`

1. Delete the image with alias `base_image`.
2. If image doesn't exist, warn but don't error.
3. Print message that next run will rebuild.

---

## 7. Agent Lifecycle (main flow)

This is the main execution path when an agent (or no agent / shell mode) is specified:

```
main:
  1. If agent is "cursor-gui" → force gui=true
  2. Print info: agent name, container name, project dir
  3. Validate agent name (error on unknown)
  4. If container exists:
       start_container, setup_terminfo, setup_gui, forward_credential_env, run_updaters
     Else:
       create_container
  5. If agent specified:
       - cursor-gui → always run install_cursor_gui
       - If agent binary already exists in container (check PATH) → skip install
       - Else → run the appropriate install_<agent> function
  6. Mount/copy agent config (auth credentials, settings, etc.) — AFTER agent install
  7. If agent specified:
       - Run pre_agent_hooks (non-interactive, then interactive with TTY)
       - Seed Claude config templates (if enabled)
  8. If no agent:
       - exec into container: su -l <user> -c "cd <project_dir> && exec bash -l"
       - (replaces the current process — no return)
  9. Launch agent:
       - Build command string with nvm preamble if needed
       - Append agent args (properly quoted)
       - exec into container with TTY: su -l <user> -c "cd <project_dir> && exec <cmd> <args>"
       - Ignore exit code from agent (|| true)
  10. Run post_agent_hooks
```

### 7.1 Agent binary detection

To check if an agent is already installed (from the base image), run:

```
su - <user> bash -c '<PATH_PREAMBLE> command -v <binary>'
```

Binary names per agent:

| Agent | Binary to check |
|---|---|
| claude | `claude` |
| opencode | `opencode` |
| gemini | `gemini` |
| copilot | `copilot` |
| aider | `aider` |
| codex | `codex` |
| cursor | `cursor-agent` |

### 7.2 Nvm preamble for agent launch

Agents that need nvm (gemini, codex) get this prepended to their launch command:

```bash
export NVM_DIR="$HOME/.nvm"; [ -s "$NVM_DIR/nvm.sh" ] && . "$NVM_DIR/nvm.sh";
```

### 7.3 Agent argument quoting

Each agent argument must be shell-escaped (equivalent to `printf '%q'`) and appended to the command string.

---

## 8. Agent Installation

All install commands run inside the container. Commands run as `container_user` unless noted.

### 8.1 claude

```bash
su - <user> -c 'curl -fsSL https://claude.ai/install.sh | bash'
```

### 8.2 opencode

```bash
su - <user> -c 'curl -fsSL https://opencode.ai/install | bash'
```

### 8.3 gemini

```bash
su - <user> bash -c '
  export NVM_DIR="$HOME/.nvm"
  [ -s "$NVM_DIR/nvm.sh" ] && . "$NVM_DIR/nvm.sh"
  npm install -g @google/gemini-cli@latest 2>&1 | tail -1
'
```

### 8.4 copilot

```bash
su - <user> bash -c '
  curl -fsSL https://gh.io/copilot-install | bash
'
```

### 8.5 aider

Runs as **root** first to install pipx, then as user:

```bash
# As root:
apt-get install -y -qq python3-pip python3-venv pipx > /dev/null
# As user:
su - <user> -c 'pipx ensurepath'
su - <user> -c 'pipx install --force aider-chat'
```

### 8.6 codex

```bash
su - <user> bash -c '
  export NVM_DIR="$HOME/.nvm"
  [ -s "$NVM_DIR/nvm.sh" ] && . "$NVM_DIR/nvm.sh"
  npm install -g @openai/codex@latest 2>&1 | tail -1
'
```

### 8.7 cursor (CLI agent)

```bash
su - <user> -c 'curl -fsSL https://cursor.com/install | bash'
```

### 8.8 cursor-gui (IDE)

Runs as **root**:

```bash
DEB_URL=$(curl -s "https://cursor.com/api/download?platform=linux-x64&releaseTrack=stable" | grep -o '"debUrl":"[^"]*"' | cut -d'"' -f4)
curl -fL "$DEB_URL" -o /tmp/cursor.deb
dpkg -i /tmp/cursor.deb || true
apt-get install -f -y
rm -f /tmp/cursor.deb
```

---

## 9. Credential and Config Sharing

### 9.1 Two mechanisms

1. **Copy** (for auth tokens agents need to write/refresh): `lxc file push` the file into the container, then `chown` to `container_user`. The container gets its own writable copy.

2. **Read-only mount** (for settings/skills/commands): Add an LXC disk device with `readonly=true`. Changes inside the container are not possible.

### 9.2 Credential file mapping

Before mounting/copying, ensure parent directories exist inside the container:
```
mkdir -p ~/.claude ~/.config/cursor ~/.config/opencode ~/.config/gemini
```

| Config flag | Mechanism | Host path | Container path |
|---|---|---|---|
| `claude.allow_auth` | Copy | `~/.claude/.credentials.json` | `/home/<user>/.claude/.credentials.json` |
| `claude.allow_auth` | Copy | `~/.claude.json` | `/home/<user>/.claude.json` |
| `claude.allow_settings` | RO mount | `~/.claude/settings.json` | `/home/<user>/.claude/settings.json` |
| `claude.allow_skills` | RO mount | `~/.claude/skills/` | `/home/<user>/.claude/skills/` |
| `claude.allow_commands` | RO mount | `~/.claude/commands/` | `/home/<user>/.claude/commands/` |
| `cursor.allow_auth` | Copy | `~/.config/cursor/auth.json` | `/home/<user>/.config/cursor/auth.json` |
| `aider.allow_auth` | Copy | `~/.aider.conf.yml` | `/home/<user>/.aider.conf.yml` |
| `opencode.allow_auth` | Copy | `~/.config/opencode/config.json` | `/home/<user>/.config/opencode/config.json` |
| `gemini.allow_auth` | Copy | `~/.config/gemini/config.json` | `/home/<user>/.config/gemini/config.json` |

### 9.3 Graceful handling

- If the host file/directory does not exist, skip silently — do not error.
- If a push/mount fails, warn but continue.
- If an RO mount device already exists on the container (by device name), skip — don't add a duplicate.

Device names for RO mounts: `claude-settings`, `claude-skills`, `claude-commands`.

### 9.4 Environment variable forwarding

For each variable name in `credential_env`:
- If the variable is set on the host (non-empty), set it as a persistent container environment variable via `lxc config set <container> environment.<VAR> <VALUE>`.
- If not set, skip (do not forward empty/unset vars).

These persist across container restarts — no need to re-set them.

---

## 10. Claude Config Seeding

When `seed_claude_config` is true, and an agent is being launched:

1. If `<project_dir>/CLAUDE.md` does not exist AND `<script_dir>/lb_CLAUDE.md` exists:
   - Copy `lb_CLAUDE.md` → `<project_dir>/CLAUDE.md`

2. If `<project_dir>/.claude/` does not exist AND `<script_dir>/lb_.claude/` exists:
   - Recursively copy `lb_.claude/` → `<project_dir>/.claude/`

In the Go version, "script_dir" should be the directory containing the `lb` binary (resolved from `os.Executable()`). Template files use the `lb_` prefix to avoid conflicting with the tool's own config.

---

## 11. Terminal Setup

Copy the host's terminfo entry into the container so TUI applications render correctly:

1. Read `$TERM` (default: `xterm-256color`).
2. Compute the terminfo path: `/usr/share/terminfo/<first-char>/<TERM>`.
3. If that file exists on the host, push it into the container at the same path (creating the parent directory first).

This runs on every container start (both new and existing containers).

---

## 12. GUI Support

GUI setup triggers if any of these are true:
- `$DISPLAY` is set on the host
- `$WAYLAND_DISPLAY` is set on the host
- `gui` config is `true` (or `--gui` flag)

Additionally, the agent `cursor-gui` forces `gui=true`.

### 12.1 GPU passthrough

Add a `gpu` device named `mygpu` to the container. If the device already exists, skip. If the add fails, warn but continue.

### 12.2 X11 socket forwarding

If `/tmp/.X11-unix` exists on the host, add a disk device:
- Name: `x11-socket`
- Source: `/tmp/.X11-unix`
- Path: `/tmp/.X11-unix`
- (Not read-only — X11 sockets need write access)

Skip if device already exists. Ignore errors.

### 12.3 xhost

If `xhost` is available on the host, run `xhost +local:` to allow local X11 connections. Ignore errors.

### 12.4 Display environment variables

Set these as persistent container environment variables:
- `DISPLAY` = host's `$DISPLAY` (default `:0`)
- `XDG_RUNTIME_DIR` = `/run/user/1000`
- `WAYLAND_DISPLAY` = host's `$WAYLAND_DISPLAY` (only if set)

### 12.5 Runtime directory

Create `/run/user/1000` inside the container, owned by UID 1000.

### 12.6 User profile integration

Because `su -l` resets environment, the GUI env vars must also be written to the user's shell profile. Write a file `/home/<user>/.config/lb-gui-env.sh` containing the export statements, and source it from both `.profile` and `.bashrc` (only add the source line if not already present).

---

## 13. Hooks and Command Execution

### 13.1 Installers

Run during base image build only. Each entry is a shell command string executed as:
```
lxc exec <container> -- su - <user> bash -c '<PATH_PREAMBLE> <command>'
```

### 13.2 Updaters

Run on every re-launch of an existing container (not on first create). Same execution pattern as installers.

### 13.3 Pre-agent hooks

Run after agent install, before agent launch. Only run when an agent is specified (not in shell mode).

**Non-interactive hooks** (`pre_agent_hooks`):
```
lxc exec <container> -- su - <user> bash -c '<PATH_PREAMBLE> cd <project_dir> && <hook>'
```
Errors are ignored (`|| true`).

**Interactive hooks** (`pre_agent_hooks_interactive`):
Same as above but with TTY allocated (`-t` flag on lxc exec). Used for login prompts etc.
Errors are ignored.

### 13.4 Post-agent hooks

Run after the agent exits. Same execution pattern as non-interactive pre-hooks. Errors ignored.

---

## 14. Output and Logging

All user-facing output uses coloured prefixes:

| Function | Colour | Prefix |
|---|---|---|
| `info` | Blue | `[lb]` |
| `ok` | Green | `[lb]` |
| `warn` | Yellow | `[lb]` |
| `err` | Red | `[lb]` (to stderr) |

Colour codes: Red `\033[0;31m`, Green `\033[0;32m`, Yellow `\033[1;33m`, Blue `\033[0;34m`, Reset `\033[0m`.

Detect if stdout is a TTY; disable colours if not (the Bash version does not do this, but the Go version should).

---

## 15. LXD API Mapping

The Bash implementation shells out to `lxc`. The Go version should use the LXD Go client library. Key operation mapping:

| Bash (`lxc` CLI) | Go client equivalent |
|---|---|
| `lxc launch <image> <name>` | `CreateContainerFromImage` + `UpdateContainerState(start)` |
| `lxc start <name>` | `UpdateContainerState("start")` |
| `lxc stop <name> --force` | `UpdateContainerState("stop", force=true)` |
| `lxc delete <name> --force` | `DeleteContainer(<name>)` |
| `lxc info <name>` | `GetContainer(<name>)` |
| `lxc exec <name> -- <cmd>` | `ExecContainer(<name>, cmd, ...)` |
| `lxc exec <name> -t -- <cmd>` | `ExecContainer` with interactive/TTY options |
| `lxc config set <name> <key> <val>` | `UpdateContainer` (modify config map) |
| `lxc config unset <name> <key>` | `UpdateContainer` (remove from config map) |
| `lxc config device add <name> ...` | `UpdateContainer` (add to devices map) |
| `lxc config device show <name>` | `GetContainer` (read devices map) |
| `lxc file push <src> <name><path>` | `CreateContainerFile` |
| `lxc publish <name> --alias <alias>` | `CreateImage` from container |
| `lxc image info <alias>` | `GetImageAlias` + `GetImage` |
| `lxc image delete <alias>` | `DeleteImage` |

Connect to the LXD daemon via the local Unix socket (default: `/var/snap/lxd/common/lxd/unix.socket` for snap installs, or `/var/lib/lxd/unix.socket`).

---

## 16. Error Handling

### 16.1 Fatal errors (exit 1)

- `lxc` / LXD not available
- Container fails to become ready after 30 retries
- Unknown agent name
- `--generate-config` target file already exists
- `snapshot` when no container exists
- `destroy` when no container exists

### 16.2 Warnings (continue execution)

- `raw.idmap` not supported (UID mapping disabled)
- Network not available after 15 retries
- GPU passthrough fails
- File copy/mount fails for credentials
- Base image not found during `base-destroy`

### 16.3 Ignored errors (silent)

- `xhost +local:` failure
- Post-hook failures
- `chown` failures on home directory
- Missing credential source files

---

## 17. Suggested Go Architecture

### 17.1 Package layout

```
cmd/lb/
    main.go              # Cobra root command, flag parsing
    cmd_snapshot.go
    cmd_destroy.go
    cmd_base_destroy.go
    cmd_generate_config.go

internal/
    config/
        config.go        # Config struct, defaults, TOML parsing
        resolve.go       # Config file resolution, CLI override merge, umbrella flags
    container/
        naming.go        # Container name derivation from CWD
        lifecycle.go     # Create, start, stop, wait, destroy
        base_image.go    # Base image build + publish
        exec.go          # Command execution inside containers
    agent/
        registry.go      # Agent definitions (name, binary, install cmd, needs_nvm)
        install.go       # Install functions per agent
        detect.go        # Check if agent binary exists in container
    mount/
        credentials.go   # Copy auth files, RO mount logic
        env.go           # credential_env forwarding
        gui.go           # GUI device setup
        terminfo.go      # Terminfo copy
    hook/
        hooks.go         # Pre/post hook + installer/updater execution
    seed/
        claude.go        # Claude config template seeding
    log/
        log.go           # Coloured output (info, ok, warn, err)
```

### 17.2 Key interfaces

```go
// LXDClient abstracts LXD operations for testing
type LXDClient interface {
    GetContainer(name string) (*api.Container, string, error)
    CreateContainer(container api.ContainersPost) (lxd.Operation, error)
    UpdateContainer(name string, container api.ContainerPut, ETag string) (lxd.Operation, error)
    DeleteContainer(name string) (lxd.Operation, error)
    UpdateContainerState(name string, state api.ContainerStatePut, ETag string) (lxd.Operation, error)
    ExecContainer(name string, exec api.ContainerExecPost, args *lxd.ContainerExecArgs) (lxd.Operation, error)
    CreateContainerFile(name string, path string, args lxd.ContainerFileArgs) error
    GetImageAlias(name string) (*api.ImageAliasesEntry, string, error)
    CreateImage(image api.ImagesPost, args *lxd.CreateImageArgs) (lxd.Operation, error)
    DeleteImage(fingerprint string) (lxd.Operation, error)
    // ... etc
}
```

This interface allows unit tests to use a mock LXD client without requiring a real LXD daemon.

### 17.3 Dependencies

| Dependency | Purpose |
|---|---|
| `github.com/canonical/lxd/client` | LXD API client |
| `github.com/canonical/lxd/shared/api` | LXD API types |
| `github.com/spf13/cobra` | CLI framework |
| `github.com/BurntSushi/toml` | Config parsing |
| `golang.org/x/term` | TTY detection for colour output |

### 17.4 Build

```
CGO_ENABLED=0 go build -o lb ./cmd/lb/
```

Single static binary. Cross-compilation to linux/amd64 and linux/arm64.

---

## 18. Testing Strategy

### 18.1 Unit tests (no LXD required)

- Container name derivation (various paths, special characters, edge cases)
- Config parsing (TOML loading, defaults, override merge, umbrella resolution)
- Agent registry (command lookup, binary name lookup, nvm detection)
- Argument quoting
- Config file resolution order

### 18.2 Integration tests (require LXD)

Port the existing Bats tests to Go's `testing` package with build tag `//go:build integration`:

- Agent launch: each agent starts and reports version
- Auth credential forwarding: files are copied / mounted correctly
- credential_env forwarding: env vars appear inside container
- RO mount enforcement: write attempts fail
- Missing credentials handled gracefully
- Umbrella flag enables all child flags
- Snapshot / destroy / base-destroy subcommands

### 18.3 Test helpers

- `makeTestDir()` → creates a temp directory
- `cleanupContainer()` → destroys container + removes temp dir
- `containerExec()` → runs a command inside a container and returns output
- `containerNameFor()` → derives container name from a path

---

## 19. Migration Notes

### 19.1 Config format migration

The Go version should attempt to detect and warn about old `.conf` (shell) format config files. Consider shipping a `lb config migrate` subcommand that reads an `lb.conf` and writes an equivalent `lb.toml`.

### 19.2 Backwards compatibility

- Container names are derived identically — existing containers work with the Go version.
- Base images use the same alias (`lincubate-base`) — existing base images work.
- The CLI interface is identical — scripts calling `lb claude` continue to work.
- Only the config file format changes (shell → TOML).

### 19.3 Hooks and installers remain shell

Installers, updaters, and hooks are shell command strings executed inside the container. This does not change — the Go binary still sends these as arguments to `bash -c` inside the container. The arbitrary shell flexibility is preserved.

---

## 20. Edge Cases and Gotchas

1. **UID mapping fallback**: Not all LXD installations support `raw.idmap`. The tool must handle the failure gracefully: unset the config, restart, and warn that file ownership may differ.

2. **Cloud-init blocking**: Some images have cloud-init that takes a long time. The wait includes a cloud-init step, but it must not block forever — ignore errors from `cloud-init status --wait`.

3. **Non-zero exit from `lxc start`**: LXD sometimes returns non-zero even when the container started successfully (e.g. warnings about raw.idmap). Check running state after a failed start before treating it as a real failure.

4. **su -l resets environment**: Container-level environment variables (`lxc config set environment.X`) are not visible after `su -l`. This is why GUI env vars are additionally written to shell profile files.

5. **Agent install may reset config dirs**: Auth credentials are mounted/copied AFTER agent installation, because some install scripts create/overwrite config directories.

6. **cursor-gui always runs installer**: Unlike other agents that skip install if the binary exists, `cursor-gui` always runs its installer (to ensure the latest `.deb` is installed).

7. **Shell mode skips hooks and seeding**: When no agent is specified, pre/post hooks and Claude config seeding are not executed.

8. **Agent args with special characters**: Arguments passed after `--` must be properly shell-escaped when embedded in the `su -c` command string.

9. **Exec replaces process in shell mode**: In shell mode (no agent), the current process is replaced with `exec` — the Go version should use `syscall.Exec` or equivalent to hand off the terminal.

10. **Multiple configs for different project types**: Users may have `lb-web.conf`, `lb-game.conf` etc. The `-c` flag supports this. Config files are completely standalone — they are not merged.
