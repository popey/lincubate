package log

import (
	"fmt"
	"os"

	"golang.org/x/term"
)

var (
	quiet       bool
	colorRed    = "\033[0;31m"
	colorGreen  = "\033[0;32m"
	colorYellow = "\033[1;33m"
	colorBlue   = "\033[0;34m"
	colorReset  = "\033[0m"
)

// SetQuiet suppresses Info, Ok, and Warn output. Errors are always shown.
func SetQuiet(q bool) {
	quiet = q
}

func init() {
	if !term.IsTerminal(int(os.Stderr.Fd())) {
		colorRed = ""
		colorGreen = ""
		colorYellow = ""
		colorBlue = ""
		colorReset = ""
	}
}

func Info(format string, args ...any) {
	if quiet {
		return
	}
	fmt.Fprintf(os.Stderr, "%s[lb]%s %s\n", colorBlue, colorReset, fmt.Sprintf(format, args...))
}

func Ok(format string, args ...any) {
	if quiet {
		return
	}
	fmt.Fprintf(os.Stderr, "%s[lb]%s %s\n", colorGreen, colorReset, fmt.Sprintf(format, args...))
}

func Warn(format string, args ...any) {
	if quiet {
		return
	}
	fmt.Fprintf(os.Stderr, "%s[lb]%s %s\n", colorYellow, colorReset, fmt.Sprintf(format, args...))
}

func Err(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%s[lb]%s %s\n", colorRed, colorReset, fmt.Sprintf(format, args...))
}
