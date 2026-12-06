package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/config"
	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/store"
)

// resolveStores returns the source folders a run reads, symlink-resolved so
// they key state like the dest directories do, in config order. A listed
// source that is missing is left in, so enumeration fails loudly: an unmounted
// share must not look like a store whose skills were deleted. A default
// source that does not exist is skipped instead, since the defaults are only
// places skills may be. A source that resolves to a folder already listed is
// read once; a source nested inside another is refused.
func resolveStores(cfg config.Config) ([]string, error) {
	storeDirs := make([]string, 0, len(cfg.Sources))
	seen := make(map[string]bool, len(cfg.Sources))
	for _, source := range cfg.Sources {
		if cfg.DefaultSources {
			if _, err := os.Stat(source); errors.Is(err, fs.ErrNotExist) {
				continue
			}
		}
		resolved, err := pathutil.ResolveExisting(source)
		if err != nil {
			return nil, fmt.Errorf("source %s: %w", source, err)
		}
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		storeDirs = append(storeDirs, resolved)
	}
	if err := store.RequireDistinct(storeDirs); err != nil {
		return nil, err
	}
	return storeDirs, nil
}

// agentAlias records a dest dropped from the effective config because its
// directory resolves to the same real directory as owner's.
type agentAlias struct {
	name    string
	owner   string
	realDir string
}

// aliasWarnings renders one warning per dropped dest, naming both so the user
// can fix the config.
func aliasWarnings(aliases []agentAlias) []string {
	warnings := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		warnings = append(warnings, fmt.Sprintf("dest %s maps to the same directory as dest %s (%s); syncing it once under %s", alias.name, alias.owner, alias.realDir, alias.owner))
	}
	return warnings
}

// applyOverrides is overrideAgents with the dropped aliases rendered as
// warnings, for the commands that only need to report them.
func applyOverrides(storeDirs []string, cfg config.Config) (config.Config, []string, error) {
	effective, aliases, err := overrideAgents(storeDirs, cfg)
	if err != nil {
		return config.Config{}, nil, err
	}
	return effective, aliasWarnings(aliases), nil
}

// overrideAgents validates the dest directories against their resolved
// forms: too-broad dirs and dirs overlapping any source are errors (copy mode
// would recurse into itself), and dests that share a real directory collapse
// to the first, each dropped dest returned as an alias of the one kept.
func overrideAgents(storeDirs []string, cfg config.Config) (config.Config, []agentAlias, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return config.Config{}, nil, fmt.Errorf("resolve home directory: %w", err)
	}
	effectiveHome, err := pathutil.ResolveExisting(home)
	if err != nil {
		return config.Config{}, nil, err
	}

	kept := make([]agents.Agent, 0, len(cfg.Agents))
	ownerByRealDir := make(map[string]string, len(cfg.Agents))
	var aliases []agentAlias
	for _, agent := range cfg.Agents {
		resolvedDir, err := pathutil.ResolveExisting(agent.Dir)
		if err != nil {
			return config.Config{}, nil, fmt.Errorf("dest %s: %w", agent.Name, err)
		}
		// Check the resolved forms so a symlink alias of home, or a spelling
		// using "..", cannot slip past the guard.
		if err := agents.CheckDir(resolvedDir, effectiveHome); err != nil {
			return config.Config{}, nil, fmt.Errorf("dest %s: %w", agent.Name, err)
		}
		for _, storeDir := range storeDirs {
			if pathutil.Overlaps(storeDir, resolvedDir) {
				return config.Config{}, nil, fmt.Errorf("dest %s: directory %q overlaps the source %q", agent.Name, agent.Dir, storeDir)
			}
		}
		if owner, seen := ownerByRealDir[resolvedDir]; seen {
			aliases = append(aliases, agentAlias{name: agent.Name, owner: owner, realDir: resolvedDir})
			continue
		}
		ownerByRealDir[resolvedDir] = agent.Name
		kept = append(kept, agent)
	}
	cfg.Agents = kept
	return cfg, aliases, nil
}
