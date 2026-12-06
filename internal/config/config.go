// Package config loads and writes sm's JSON config files. A config names the
// folders skills are read from (sources), the folders they are placed in
// (dests), and optionally the only skills to place (skills). The default
// config is $XDG_CONFIG_HOME/skills-mapper/config.json; any other config is a
// profile chosen with --config, and each config has its own ledger.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/store"
)

const (
	dirName         = "skills-mapper"
	defaultName     = "config"
	fileExtension   = ".json"
	fileMode        = 0o644
	dirMode         = 0o755
	tempFilePattern = ".config-*.tmp"
)

// File is the on-disk layout. Sources and Skills are pointers so an absent key
// (use the defaults, place every skill) is told apart from an empty list,
// which is an error.
type File struct {
	Sources *[]string  `json:"sources,omitempty"`
	Dests   []FileDest `json:"dests"`
	Skills  *[]string  `json:"skills,omitempty"`
}

// FileDest is one destination as written: Dir may use "~" and $VARIABLES.
type FileDest struct {
	Name string `json:"name,omitempty"`
	Dir  string `json:"dir"`
	Copy bool   `json:"copy,omitempty"`
}

// Config is a loaded, validated config.
type Config struct {
	// Path is the absolute path the config was read from.
	Path string
	// Sources are the expanded, absolute source folders in file order (not
	// symlink-resolved). When DefaultSources is set they are the defaults,
	// and the ones that do not exist are skipped rather than refused.
	Sources        []string
	DefaultSources bool
	// Agents are the destinations, sorted by name. The file calls them dests.
	Agents []agents.Agent
	// Skills is nil to place every skill in the sources, otherwise the only
	// skills to place, de-duplicated in first-seen order.
	Skills []string
	// DuplicateSkills lists names Skills repeated, sorted, so callers can warn.
	DuplicateSkills []string
}

// Dir returns $XDG_CONFIG_HOME/skills-mapper (default ~/.config/skills-mapper).
func Dir() (string, error) {
	configHome, err := pathutil.ConfigHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(configHome, dirName), nil
}

// DefaultPath returns the default config, <Dir>/config.json.
func DefaultPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, defaultName+fileExtension), nil
}

// Resolve maps a --config value to a config path. An empty value is the
// default config. A value with a path separator, or ending in .json, is a path
// (a leading "~" is expanded; a relative path is taken from the current
// directory). Anything else is a name: <Dir>/<name>.json.
func Resolve(value string) (string, error) {
	if value == "" {
		return DefaultPath()
	}
	if strings.ContainsAny(value, `/\`) || strings.HasSuffix(value, fileExtension) {
		return pathutil.Abs(value)
	}
	if strings.HasPrefix(value, ".") {
		return "", fmt.Errorf("invalid config name %q (a name may not start with '.'; give a path instead)", value)
	}
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, value+fileExtension), nil
}

// Read decodes the file at path strictly: an unknown key, a value of the wrong
// type, or anything after the top-level object is an error, since each would
// otherwise be silently ignored. A missing file is an error that wraps
// fs.ErrNotExist.
func Read(path string) (File, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return File{}, fmt.Errorf("load %s: %w", path, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var parsed File
	if err := decoder.Decode(&parsed); err != nil {
		return File{}, fmt.Errorf("load %s: %w", path, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return File{}, fmt.Errorf("load %s: unexpected content after the top-level object", path)
	}
	return parsed, nil
}

// Load reads and validates the config at path. Directories are expanded ("~"
// and $VARIABLES, which must be set and non-empty) and must be absolute. A
// destination that is the home directory or an ancestor of it is refused.
// Destination names default to the directory as written and must be unique.
func Load(path string) (Config, error) {
	absolute, err := pathutil.Abs(path)
	if err != nil {
		return Config{}, err
	}
	parsed, err := Read(absolute)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{Path: absolute}

	if parsed.Sources == nil {
		defaults, err := store.DefaultSources()
		if err != nil {
			return Config{}, err
		}
		cfg.Sources, cfg.DefaultSources = defaults, true
	} else {
		if len(*parsed.Sources) == 0 {
			return Config{}, fmt.Errorf("load %s: \"sources\" is empty; list at least one folder, or remove the key to use the defaults", absolute)
		}
		for _, source := range *parsed.Sources {
			expanded, err := agents.Expand(source)
			if err != nil {
				return Config{}, fmt.Errorf("source %q in %s: %w", source, absolute, err)
			}
			cfg.Sources = append(cfg.Sources, expanded)
		}
	}

	home := ""
	seenNames := make(map[string]bool, len(parsed.Dests))
	for index, dest := range parsed.Dests {
		if dest.Dir == "" {
			return Config{}, fmt.Errorf("dest %d in %s: \"dir\" is missing or empty", index+1, absolute)
		}
		name := dest.Name
		if name == "" {
			name = dest.Dir
		}
		if seenNames[name] {
			return Config{}, fmt.Errorf("dest %q in %s: the name is used more than once", name, absolute)
		}
		seenNames[name] = true
		expanded, err := agents.Expand(dest.Dir)
		if err != nil {
			return Config{}, fmt.Errorf("dest %q in %s: %w", name, absolute, err)
		}
		// Resolved lazily so a config with no dests loads without HOME.
		if home == "" {
			home, err = os.UserHomeDir()
			if err != nil {
				return Config{}, fmt.Errorf("resolve home directory: %w", err)
			}
		}
		if err := agents.CheckDir(expanded, home); err != nil {
			return Config{}, fmt.Errorf("dest %q in %s: %w", name, absolute, err)
		}
		cfg.Agents = append(cfg.Agents, agents.Agent{Name: name, Dir: expanded, Copy: dest.Copy})
	}
	sort.Slice(cfg.Agents, func(left, right int) bool { return cfg.Agents[left].Name < cfg.Agents[right].Name })

	if parsed.Skills != nil {
		if len(*parsed.Skills) == 0 {
			return Config{}, fmt.Errorf("load %s: \"skills\" is empty; list the skills to place, or remove the key to place every skill", absolute)
		}
		cfg.Skills, cfg.DuplicateSkills = dedupe(*parsed.Skills)
	}
	return cfg, nil
}

func dedupe(names []string) (unique, duplicates []string) {
	seen := make(map[string]bool, len(names))
	duplicated := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			duplicated[name] = true
			continue
		}
		seen[name] = true
		unique = append(unique, name)
	}
	for name := range duplicated {
		duplicates = append(duplicates, name)
	}
	sort.Strings(duplicates)
	return unique, duplicates
}

// Exists reports whether a config file is present at path. Any error other
// than "does not exist" is returned so a permission problem is not mistaken
// for a missing file.
func Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, fmt.Errorf("inspect %s: %w", path, err)
}

// Encode renders a config file: indented JSON with a trailing newline.
func Encode(file File) ([]byte, error) {
	if file.Dests == nil {
		file.Dests = []FileDest{}
	}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	return append(content, '\n'), nil
}

// Write replaces the config at path with file. A symlinked config (dotfiles
// setups), including one whose target does not exist yet, is followed so the
// link survives. The write is a same-directory temp file plus rename so a
// crash can never truncate a hand-edited config; an existing file keeps its
// mode.
func Write(path string, file File) error {
	content, err := Encode(file)
	if err != nil {
		return err
	}
	absolute, err := pathutil.Abs(path)
	if err != nil {
		return err
	}
	target, err := pathutil.ResolveExisting(absolute)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(target), dirMode); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	return writeAtomically(target, content)
}

// Create writes file to path only if nothing is there yet.
func Create(path string, file File) error {
	exists, err := Exists(path)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("%s already exists; edit it, or remove it first", path)
	}
	return Write(path, file)
}

func writeAtomically(path string, content []byte) (err error) {
	mode := os.FileMode(fileMode)
	info, statErr := os.Stat(path)
	switch {
	case statErr == nil:
		mode = info.Mode().Perm()
	case !errors.Is(statErr, fs.ErrNotExist):
		return fmt.Errorf("stat %s: %w", path, statErr)
	}
	temp, err := os.CreateTemp(filepath.Dir(path), tempFilePattern)
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", path, err)
	}
	tempPath := temp.Name()
	closed := false
	defer func() {
		if err == nil {
			return
		}
		if !closed {
			err = errors.Join(err, temp.Close())
		}
		if removeErr := os.Remove(tempPath); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	if err := temp.Chmod(mode); err != nil {
		return fmt.Errorf("chmod %s: %w", tempPath, err)
	}
	if _, err := temp.Write(content); err != nil {
		return fmt.Errorf("write %s: %w", tempPath, err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", tempPath, err)
	}
	closed = true
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", tempPath, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
