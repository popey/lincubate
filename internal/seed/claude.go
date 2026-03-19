package seed

import (
	"os"
	"path/filepath"

	"github.com/popey/lincubate/internal/log"
)

// SeedClaudeConfig copies lb_CLAUDE.md and lb_.claude/ templates into the project if not present.
func SeedClaudeConfig(projectDir string) {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	scriptDir := filepath.Dir(exePath)

	// Seed CLAUDE.md
	claudeMD := filepath.Join(projectDir, "CLAUDE.md")
	templateMD := filepath.Join(scriptDir, "lb_CLAUDE.md")
	if _, err := os.Stat(claudeMD); os.IsNotExist(err) {
		if data, err := os.ReadFile(templateMD); err == nil {
			log.Info("Seeding CLAUDE.md into %s", projectDir)
			if err := os.WriteFile(claudeMD, data, 0644); err != nil {
				log.Warn("Failed to seed CLAUDE.md: %v", err)
			}
		}
	}

	// Seed .claude/
	claudeDir := filepath.Join(projectDir, ".claude")
	templateDir := filepath.Join(scriptDir, "lb_.claude")
	if _, err := os.Stat(claudeDir); os.IsNotExist(err) {
		if _, err := os.Stat(templateDir); err == nil {
			log.Info("Seeding .claude/ into %s", projectDir)
			if err := copyDir(templateDir, claudeDir); err != nil {
				log.Warn("Failed to seed .claude/: %v", err)
			}
		}
	}
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, _ := filepath.Rel(src, path)
		dstPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(dstPath, info.Mode())
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dstPath, data, info.Mode())
	})
}
