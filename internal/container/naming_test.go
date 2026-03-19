package container

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeriveContainerName(t *testing.T) {
	home, _ := os.UserHomeDir()

	tests := []struct {
		name     string
		subpath  string // relative to home, created as temp dir
		expected string
	}{
		{"simple project under home", "test-lb/Projects/MyGame", "test-lb-Projects-MyGame"},
		{"nested path", "test-lb/work/clients/acme", "test-lb-work-clients-acme"},
		{"special characters stripped", "test-lb/my.project_v2", "test-lb-myprojectv2"},
		{"hyphens preserved", "test-lb/my-project", "test-lb-my-project"},
	}

	// Use a single parent for easy cleanup
	testRoot := filepath.Join(home, "test-lb")
	defer os.RemoveAll(testRoot)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(home, tt.subpath)
			os.MkdirAll(dir, 0755)

			got := DeriveContainerName(dir)
			if got != tt.expected {
				t.Errorf("DeriveContainerName(%q) = %q, want %q", dir, got, tt.expected)
			}
		})
	}
}

func TestDeriveContainerName_EdgeCases(t *testing.T) {
	home, _ := os.UserHomeDir()

	tests := []struct {
		name     string
		dir      string
		check    func(string) bool
		describe string
	}{
		{
			name:     "starts with digit gets prefix",
			dir:      filepath.Join(home, "123project"),
			check:    func(s string) bool { return len(s) > 0 && s[0] >= 'a' && s[0] <= 'z' },
			describe: "should start with a letter",
		},
		{
			name: "very long path is truncated",
			dir:  filepath.Join(home, "a-very-long-project-name-that-exceeds-the-sixty-three-character-limit-for-lxd-instance-names"),
			check: func(s string) bool {
				return len(s) <= 63 && len(s) > 0 && s[len(s)-1] != '-'
			},
			describe: "should be <= 63 chars with no trailing hyphen",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.MkdirAll(tt.dir, 0755)
			defer os.RemoveAll(tt.dir)

			got := DeriveContainerName(tt.dir)
			if !tt.check(got) {
				t.Errorf("DeriveContainerName(%q) = %q: %s", tt.dir, got, tt.describe)
			}
		})
	}
}
