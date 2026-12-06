// Package agents holds the registry of well-known agents and the rules for
// destination directories: how a configured path is expanded and which
// directories are too broad to manage.
package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gherlein/sm/internal/pathutil"
)

const homePrefix = "~"

// Agent is one destination sm places skills in: usually an agent's skills
// folder, but any folder works. Dir is an absolute, expanded directory; Copy
// places real copied directories instead of symlinks.
type Agent struct {
	Name string
	Dir  string
	Copy bool
}

// Known is a well-known agent used for suggestions; the directories may
// contain a leading "~".
type Known struct {
	Name       string
	DefaultDir string
	ConfigDir  string
	Binary     string
}

// Registry returns the built-in well-known agents.
func Registry() []Known {
	return []Known{
		{Name: "claude-code", DefaultDir: "~/.claude/skills", ConfigDir: "~/.claude", Binary: "claude"},
		{Name: "copilot", DefaultDir: "~/.copilot/skills", ConfigDir: "~/.copilot", Binary: "copilot"},
		{Name: "hax", DefaultDir: "~/.config/hax/skills", ConfigDir: "~/.config/hax", Binary: "hax"},
		// pi (pi-coding-agent) keeps its user skills under its agent dir,
		// ~/.pi/agent (PI_CODING_AGENT_DIR overrides it at run time).
		{Name: "pi", DefaultDir: "~/.pi/agent/skills", ConfigDir: "~/.pi/agent", Binary: "pi"},
		{Name: "oh-my-pi", DefaultDir: "~/.config/agents/skills", ConfigDir: "~/.config/agents", Binary: "omp"},
		{Name: "kit", DefaultDir: "~/.config/kit/skills", ConfigDir: "~/.config/kit", Binary: "kit"},
	}
}

// Expand resolves a leading "~" and environment variables, and requires the
// result to be absolute and non-empty. The tilde is recognized on the string
// as written only, so a "~" that arrives inside a variable's value stays
// literal; the home directory is inserted verbatim after the variables are
// expanded, so a "$" inside the home path itself is not a variable reference
// and is never expanded again. An undefined variable is an error:
// os.ExpandEnv would silently turn "$NOPE/skills" into "/skills", pointing an
// agent at the wrong directory.
func Expand(path string) (string, error) {
	hasTilde := path == homePrefix || strings.HasPrefix(path, homePrefix+"/")
	remainder := path
	if hasTilde {
		remainder = path[len(homePrefix):]
	}
	var undefined []string
	expanded := os.Expand(remainder, func(name string) string {
		value := os.Getenv(name)
		// An empty value is as dangerous as an unset one: "$X/skills" would
		// silently become "/skills".
		if value == "" {
			undefined = append(undefined, name)
		}
		return value
	})
	if len(undefined) > 0 {
		return "", fmt.Errorf("undefined or empty environment variable $%s in %q", undefined[0], path)
	}
	if hasTilde {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		expanded = home + expanded
	}
	if expanded == "" {
		return "", fmt.Errorf("path %q expands to an empty string", path)
	}
	if !filepath.IsAbs(expanded) {
		return "", fmt.Errorf("path %q is not absolute after expansion", expanded)
	}
	return filepath.Clean(expanded), nil
}

// CheckDir refuses agent skills directories that are too broad to manage: the
// home directory itself or any ancestor of it (including the filesystem root),
// since syncing into such a directory would manage the user's whole tree.
func CheckDir(dir, home string) error {
	if pathutil.Within(dir, home) {
		return fmt.Errorf("skills directory %q is the home directory %q or contains it", dir, home)
	}
	return nil
}
