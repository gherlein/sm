// Package probe detects which well-known agents are installed and adds the
// newly found ones to a config's dests.
package probe

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/config"
)

const homePrefix = "~"

// Found is a detected agent: Dir is its expanded absolute default skills dir,
// Written is the same directory as it goes into the config ("~/..." form).
type Found struct {
	Name    string
	Dir     string
	Written string
}

// Detect reports the registry agents that are installed: ConfigDir exists
// under home, or the binary is on the path. A leading "~" in ConfigDir is
// resolved against the given home rather than the real user home so callers
// (and tests) can probe a fake home; any other ConfigDir must already be
// absolute. DefaultDir is expanded against the real user home because it is
// the directory that will be written into the config.
func Detect(registry []agents.Known, home string, onPath func(bin string) bool) ([]Found, error) {
	var found []Found
	for _, known := range registry {
		installed, err := configDirExists(known.ConfigDir, home)
		if err != nil {
			return nil, fmt.Errorf("probe %s: %w", known.Name, err)
		}
		if !installed && !onPath(known.Binary) {
			continue
		}
		dir, err := agents.Expand(known.DefaultDir)
		if err != nil {
			return nil, fmt.Errorf("expand default dir for %s: %w", known.Name, err)
		}
		found = append(found, Found{Name: known.Name, Dir: dir, Written: known.DefaultDir})
	}
	return found, nil
}

func configDirExists(configDir, home string) (bool, error) {
	resolved := configDir
	if configDir == homePrefix || strings.HasPrefix(configDir, homePrefix+"/") {
		resolved = home + configDir[len(homePrefix):]
	}
	if !filepath.IsAbs(resolved) {
		return false, fmt.Errorf("config dir %q is not absolute after expansion", resolved)
	}
	_, err := os.Stat(resolved)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, fmt.Errorf("stat %s: %w", resolved, err)
}

// AddMissing appends a dest to file for each found agent that is not already
// configured, by name or by directory, and that confirm accepts. It returns
// the updated file and the names added; file is not written here.
func AddMissing(file config.File, configured []agents.Agent, found []Found, confirm func(Found) bool) (config.File, []string) {
	names := make(map[string]bool, len(configured))
	dirs := make(map[string]bool, len(configured))
	for _, agent := range configured {
		names[agent.Name] = true
		dirs[agent.Dir] = true
	}
	var added []string
	for _, candidate := range found {
		if names[candidate.Name] || dirs[candidate.Dir] {
			continue
		}
		if !confirm(candidate) {
			continue
		}
		file.Dests = append(file.Dests, config.FileDest{Name: candidate.Name, Dir: candidate.Written})
		added = append(added, candidate.Name)
	}
	return file, added
}

// Missing returns the found agents not already configured, by name or by
// directory.
func Missing(configured []agents.Agent, found []Found) []Found {
	_, names := AddMissing(config.File{}, configured, found, func(Found) bool { return true })
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	var missing []Found
	for _, candidate := range found {
		if wanted[candidate.Name] {
			missing = append(missing, candidate)
		}
	}
	return missing
}
