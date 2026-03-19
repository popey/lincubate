package agent

import "testing"

func TestLookup(t *testing.T) {
	tests := []struct {
		name   string
		binary string
		ok     bool
	}{
		{"claude", "claude", true},
		{"gemini", "gemini", true},
		{"codex", "codex", true},
		{"cursor-gui", "cursor", true},
		{"unknown", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, ok := Lookup(tt.name)
			if ok != tt.ok {
				t.Errorf("Lookup(%q) ok = %v, want %v", tt.name, ok, tt.ok)
			}
			if ok && a.Binary != tt.binary {
				t.Errorf("Lookup(%q).Binary = %q, want %q", tt.name, a.Binary, tt.binary)
			}
		})
	}
}

func TestNeedsNvmForInstall(t *testing.T) {
	if !NeedsNvmForInstall([]string{"gemini"}) {
		t.Error("gemini should need nvm")
	}
	if NeedsNvmForInstall([]string{"claude", "aider"}) {
		t.Error("claude+aider should not need nvm")
	}
	if !NeedsNvmForInstall([]string{"claude", "codex"}) {
		t.Error("list with codex should need nvm")
	}
}

func TestAllAgentNames(t *testing.T) {
	names := AllAgentNames()
	if len(names) != 7 {
		t.Errorf("AllAgentNames() returned %d, want 7", len(names))
	}
	// cursor-gui should not be in the list
	for _, n := range names {
		if n == "cursor-gui" {
			t.Error("cursor-gui should not be in AllAgentNames()")
		}
	}
}
