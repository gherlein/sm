// Package legacy reads the files of releases before 0.4 (agents.toml, its
// profiles, and the single state.json under $XDG_DATA_HOME) so `sm migrate`
// can convert them. Nothing else reads them.
package legacy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/gherlein/sm/internal/pathutil"
)

const (
	dirName         = "skills-mapper"
	configFileName  = "agents.toml"
	profilesDirName = "profiles"
	profileSuffix   = ".toml"
	stateFileName   = "state.json"
	stateVersion    = 1
)

// ConfigPath returns $XDG_CONFIG_HOME/skills-mapper/agents.toml.
func ConfigPath() (string, error) {
	configHome, err := pathutil.ConfigHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(configHome, dirName, configFileName), nil
}

// ProfilesDir returns $XDG_CONFIG_HOME/skills-mapper/profiles.
func ProfilesDir() (string, error) {
	configHome, err := pathutil.ConfigHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(configHome, dirName, profilesDirName), nil
}

// StatePath returns $XDG_DATA_HOME/skills-mapper/state.json.
func StatePath() (string, error) {
	dataHome, err := pathutil.DataHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataHome, dirName, stateFileName), nil
}

// Exists reports whether path is present; errors other than "does not exist"
// are returned.
func Exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, fmt.Errorf("inspect %s: %w", path, err)
}

// Labeled is one `label = "dir"` entry, with the directory as written.
type Labeled struct {
	Label string
	Dir   string
}

// AgentsFile is a decoded agents.toml: entries sorted by label.
type AgentsFile struct {
	Agents []Labeled
	Stores []Labeled
}

// ReadAgents decodes agents.toml without expanding any value.
func ReadAgents(path string) (AgentsFile, error) {
	var parsed struct {
		Agents map[string]string `toml:"agents"`
		Store  map[string]string `toml:"store"`
	}
	meta, err := toml.DecodeFile(path, &parsed)
	if err != nil {
		return AgentsFile{}, fmt.Errorf("load %s: %w", path, err)
	}
	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, 0, len(undecoded))
		for _, key := range undecoded {
			keys = append(keys, key.String())
		}
		return AgentsFile{}, fmt.Errorf("load %s: unknown key(s) %s; fix the file before migrating", path, strings.Join(keys, ", "))
	}
	return AgentsFile{Agents: sortedLabeled(parsed.Agents), Stores: sortedLabeled(parsed.Store)}, nil
}

func sortedLabeled(entries map[string]string) []Labeled {
	labeled := make([]Labeled, 0, len(entries))
	for label, dir := range entries {
		labeled = append(labeled, Labeled{Label: label, Dir: dir})
	}
	sort.Slice(labeled, func(left, right int) bool { return labeled[left].Label < labeled[right].Label })
	return labeled
}

// Profile is one profiles/<name>.toml: a list of skill names.
type Profile struct {
	Name   string
	Skills []string
}

// ReadProfiles returns every profile in dir, sorted by name. A missing dir has
// no profiles.
func ReadProfiles(dir string) ([]Profile, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var profiles []Profile
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, profileSuffix) {
			continue
		}
		var parsed struct {
			Skills []string `toml:"skills"`
		}
		path := filepath.Join(dir, name)
		if _, err := toml.DecodeFile(path, &parsed); err != nil {
			return nil, fmt.Errorf("load %s: %w", path, err)
		}
		profiles = append(profiles, Profile{Name: strings.TrimSuffix(name, profileSuffix), Skills: parsed.Skills})
	}
	sort.Slice(profiles, func(left, right int) bool { return profiles[left].Name < profiles[right].Name })
	return profiles, nil
}

// Target is one directory's records in the old state file. Mapped marks a
// folder `sm map` placed a subset in.
type Target struct {
	Links  map[string]string `json:"links"`
	Copies map[string]string `json:"copies,omitempty"`
	Mapped bool              `json:"mapped,omitempty"`
}

// ReadState decodes the old state file. A missing file has no targets.
func ReadState(path string) (map[string]Target, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Target{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state %s: %w", path, err)
	}
	var parsed struct {
		Version int               `json:"version"`
		Targets map[string]Target `json:"targets"`
	}
	if err := json.Unmarshal(content, &parsed); err != nil {
		return nil, fmt.Errorf("parse state %s: %w", path, err)
	}
	if parsed.Version != stateVersion {
		return nil, fmt.Errorf("state %s: unsupported state version %d", path, parsed.Version)
	}
	if parsed.Targets == nil {
		return map[string]Target{}, nil
	}
	return parsed.Targets, nil
}
