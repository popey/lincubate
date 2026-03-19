package container

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var nonAlnumHyphen = regexp.MustCompile(`[^a-zA-Z0-9-]`)

// DeriveContainerName computes the container name from the given directory path.
// The result is a valid LXD instance name: starts with a letter, 1-63 chars,
// containing only [a-zA-Z0-9-].
func DeriveContainerName(dir string) string {
	dir, _ = filepath.EvalSymlinks(dir)
	dir, _ = filepath.Abs(dir)

	home, err := os.UserHomeDir()
	if err == nil {
		dir = strings.TrimPrefix(dir, home+"/")
	}

	name := strings.ReplaceAll(dir, "/", "-")
	name = nonAlnumHyphen.ReplaceAllString(name, "")
	name = strings.TrimLeft(name, "-")

	// Must start with a letter
	if len(name) == 0 || (name[0] >= '0' && name[0] <= '9') {
		name = "lb-" + name
	}

	// LXD max instance name length is 63
	if len(name) > 63 {
		name = name[:63]
	}

	// Trim trailing hyphens from truncation
	name = strings.TrimRight(name, "-")

	if name == "" {
		name = "lb-default"
	}

	return name
}
