package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaults(t *testing.T) {
	cfg := Defaults()

	if cfg.Image != "ubuntu:24.04" {
		t.Errorf("default image = %q, want %q", cfg.Image, "ubuntu:24.04")
	}
	if cfg.BaseImage != "lincubate-base" {
		t.Errorf("default base_image = %q, want %q", cfg.BaseImage, "lincubate-base")
	}
	if cfg.ContainerUser != "ubuntu" {
		t.Errorf("default container_user = %q, want %q", cfg.ContainerUser, "ubuntu")
	}
	if cfg.Claude.AllowAuth {
		t.Error("default claude.allow_auth should be false")
	}
	if cfg.Cursor.AllowAuth {
		t.Error("default cursor.allow_auth should be false")
	}
	if cfg.Claude.AllowSettings {
		t.Error("default claude.allow_settings should be false")
	}
}

func TestResolveUmbrellas(t *testing.T) {
	cfg := Defaults()
	cfg.Claude.AllowGlobalConfig = true
	cfg.ResolveUmbrellas()

	if !cfg.Claude.AllowAuth {
		t.Error("umbrella should set allow_auth")
	}
	if !cfg.Claude.AllowSettings {
		t.Error("umbrella should set allow_settings")
	}
	if !cfg.Claude.AllowSkills {
		t.Error("umbrella should set allow_skills")
	}
	if !cfg.Claude.AllowCommands {
		t.Error("umbrella should set allow_commands")
	}
}

func TestResolveBaseAgents(t *testing.T) {
	tests := []struct {
		name     string
		agents   BaseAgents
		expected int
	}{
		{"all", BaseAgents{Mode: "all"}, 7},
		{"none", BaseAgents{Mode: "none"}, 0},
		{"list", BaseAgents{Mode: "list", Names: []string{"claude", "aider"}}, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Defaults()
			cfg.BaseAgentsRaw = tt.agents
			got := cfg.ResolveBaseAgents()
			if len(got) != tt.expected {
				t.Errorf("ResolveBaseAgents() returned %d agents, want %d", len(got), tt.expected)
			}
		})
	}
}

func TestLoadTOML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lb.toml")

	content := `
image = "ubuntu:22.04"
base_image = "my-base"
gui = true

[claude]
allow_auth = false
allow_global_config = true
`
	os.WriteFile(path, []byte(content), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Image != "ubuntu:22.04" {
		t.Errorf("image = %q, want %q", cfg.Image, "ubuntu:22.04")
	}
	if cfg.BaseImage != "my-base" {
		t.Errorf("base_image = %q, want %q", cfg.BaseImage, "my-base")
	}
	if !cfg.GUI {
		t.Error("gui should be true")
	}
	if cfg.Claude.AllowAuth {
		t.Error("claude.allow_auth should be false from config")
	}
	if !cfg.Claude.AllowGlobalConfig {
		t.Error("claude.allow_global_config should be true")
	}
}

func TestValidateContainerUser(t *testing.T) {
	tests := []struct {
		name    string
		user    string
		wantErr bool
	}{
		{"valid", "ubuntu", false},
		{"valid with underscore", "_backup", false},
		{"valid with hyphen", "my-user", false},
		{"valid with numbers", "user123", false},
		{"empty", "", true},
		{"starts with hyphen", "-bad", true},
		{"starts with number", "1user", true},
		{"contains shell metachar", "ubuntu;rm", true},
		{"contains space", "my user", true},
		{"contains slash", "user/name", true},
		{"uppercase", "Ubuntu", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "lb.toml")
			content := fmt.Sprintf("container_user = %q\n", tt.user)
			os.WriteFile(path, []byte(content), 0644)

			_, err := Load(path)
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() with container_user=%q: error=%v, wantErr=%v", tt.user, err, tt.wantErr)
			}
		})
	}
}

func TestValidateContainerProjectDir(t *testing.T) {
	tests := []struct {
		name    string
		dir     string
		wantErr bool
	}{
		{"valid absolute", "/home/ubuntu/project", false},
		{"relative path", "relative/path", true},
		{"empty", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "lb.toml")
			content := fmt.Sprintf("container_project_dir = %q\n", tt.dir)
			os.WriteFile(path, []byte(content), 0644)

			_, err := Load(path)
			if (err != nil) != tt.wantErr {
				t.Errorf("Load() with container_project_dir=%q: error=%v, wantErr=%v", tt.dir, err, tt.wantErr)
			}
		})
	}
}

func TestResolveConfigPath(t *testing.T) {
	t.Run("explicit path returned as-is", func(t *testing.T) {
		got := ResolveConfigPath("/some/explicit/path.toml")
		if got != "/some/explicit/path.toml" {
			t.Errorf("ResolveConfigPath() = %q, want explicit path", got)
		}
	})

	t.Run("XDG config found", func(t *testing.T) {
		dir := t.TempDir()
		xdgDir := filepath.Join(dir, "lincubate")
		os.MkdirAll(xdgDir, 0755)
		configPath := filepath.Join(xdgDir, "lb.toml")
		os.WriteFile(configPath, []byte(""), 0644)

		t.Setenv("XDG_CONFIG_HOME", dir)

		got := ResolveConfigPath("")
		if got != configPath {
			t.Errorf("ResolveConfigPath() = %q, want %q", got, configPath)
		}
	})

	t.Run("no config returns empty", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", dir)

		got := ResolveConfigPath("")
		// May find next-to-binary config, but won't find XDG one
		if got == filepath.Join(dir, "lincubate", "lb.toml") {
			t.Error("should not find config that doesn't exist")
		}
	})

	t.Run("explicit takes priority over XDG", func(t *testing.T) {
		dir := t.TempDir()
		xdgDir := filepath.Join(dir, "lincubate")
		os.MkdirAll(xdgDir, 0755)
		os.WriteFile(filepath.Join(xdgDir, "lb.toml"), []byte(""), 0644)

		t.Setenv("XDG_CONFIG_HOME", dir)

		got := ResolveConfigPath("/explicit.toml")
		if got != "/explicit.toml" {
			t.Errorf("explicit should take priority, got %q", got)
		}
	})
}

func TestLoadEmpty(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Image != "ubuntu:24.04" {
		t.Errorf("empty path should return defaults, got image = %q", cfg.Image)
	}
}
