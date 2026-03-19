package main

import (
	"strings"
	"testing"

	"github.com/popey/lincubate/internal/agent"
	"github.com/popey/lincubate/internal/config"
)

func TestShellQuote(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"", "''"},
		{"simple", "'simple'"},
		{"has space", "'has space'"},
		{"has'quote", `'has'\''quote'`},
		{`has"double`, `'has"double'`},
		{"has$var", "'has$var'"},
		{"has;semicolon", "'has;semicolon'"},
		{"has\nnewline", "'has\nnewline'"},
		{"has\\backslash", `'has\backslash'`},
		{"multi'ple'quotes", `'multi'\''ple'\''quotes'`},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := shellQuote(tt.input)
			if got != tt.expected {
				t.Errorf("shellQuote(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

func TestArgParsing(t *testing.T) {
	tests := []struct {
		name          string
		args          []string
		wantAgent     string
		wantAgentArgs []string
	}{
		{"no args", []string{}, "", nil},
		{"agent only", []string{"claude"}, "claude", []string{}},
		{"agent with args", []string{"claude", "--model=opus"}, "claude", []string{"--model=opus"}},
		{"agent with multiple args", []string{"claude", "--model", "opus", "--verbose"}, "claude", []string{"--model", "opus", "--verbose"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var agentName string
			var agentArgs []string
			if len(tt.args) > 0 {
				agentName = tt.args[0]
				agentArgs = tt.args[1:]
			}
			if agentName != tt.wantAgent {
				t.Errorf("agent = %q, want %q", agentName, tt.wantAgent)
			}
			if len(agentArgs) != len(tt.wantAgentArgs) {
				t.Errorf("agentArgs = %v, want %v", agentArgs, tt.wantAgentArgs)
			}
		})
	}
}

func TestBuildAgentCommand(t *testing.T) {
	tests := []struct {
		name     string
		agent    agent.Agent
		args     []string
		contains string
	}{
		{
			name:     "no args",
			agent:    agent.Agent{Binary: "claude"},
			args:     nil,
			contains: "claude",
		},
		{
			name:     "with args",
			agent:    agent.Agent{Binary: "claude"},
			args:     []string{"--model=opus"},
			contains: "claude '--model=opus'",
		},
		{
			name:     "args with spaces",
			agent:    agent.Agent{Binary: "claude"},
			args:     []string{"--prompt", "hello world"},
			contains: "claude '--prompt' 'hello world'",
		},
		{
			name:     "nvm agent",
			agent:    agent.Agent{Binary: "gemini", NeedsNvm: true},
			args:     nil,
			contains: "gemini",
		},
	}

	cfg := config.Defaults()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildAgentCommand(tt.agent, tt.args, cfg)
			if !strings.Contains(got, tt.contains) {
				t.Errorf("buildAgentCommand() = %q, want it to contain %q", got, tt.contains)
			}
			if tt.agent.NeedsNvm && !strings.Contains(got, "NVM_DIR") {
				t.Errorf("buildAgentCommand() = %q, want nvm preamble", got)
			}
		})
	}
}
