package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/store"
)

// storeFlagUsage is the --store help shared by every verb that reads stores.
const storeFlagUsage = "use only this skills store; ignores [store] in agents.toml and $" + store.DefaultStoreEnv

// resolveStores returns the stores a run reads, symlink-resolved so they key
// state like the agent directories do. --store DIR means DIR alone: the
// default store and the [store] extras are both ignored, so a library can be
// tried in isolation. Otherwise the default store comes first and the extras
// follow sorted by resolved path. An entry that resolves to a folder already
// listed (the default store or another entry) is read once; a store nested
// inside another is refused.
func resolveStores(cfg agents.Config, storeFlag string) ([]string, error) {
	if storeFlag != "" {
		absolute, err := pathutil.Abs(storeFlag)
		if err != nil {
			return nil, err
		}
		resolved, err := pathutil.ResolveExisting(absolute)
		if err != nil {
			return nil, err
		}
		return []string{resolved}, nil
	}
	defaultStore, err := store.DefaultPath()
	if err != nil {
		return nil, err
	}
	resolvedDefault, err := pathutil.ResolveExisting(defaultStore)
	if err != nil {
		return nil, err
	}
	// A [store] entry that resolves to a folder already in the list (the
	// default store, or another entry) names the same skills, so it is read
	// once rather than refused. Only a store nested in another is an error.
	seen := map[string]bool{resolvedDefault: true}
	extras := make([]string, 0, len(cfg.Stores))
	for _, extra := range cfg.Stores {
		resolved, err := pathutil.ResolveExisting(extra)
		if err != nil {
			return nil, fmt.Errorf("store %s: %w", extra, err)
		}
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		extras = append(extras, resolved)
	}
	sort.Strings(extras)
	storeDirs := append([]string{resolvedDefault}, extras...)
	if err := store.RequireDistinct(storeDirs); err != nil {
		return nil, err
	}
	return storeDirs, nil
}

// rerootAgentsFromHomes rebases each agent's skills directory from home into
// agentHome, so a dir such as <home>/.claude/skills becomes
// <agentHome>/.claude/skills. This lets a whole set of agent skills be laid
// out under a folder that another process can be launched against as its HOME.
// An agent dir may be spelled under any of the given spellings of home (e.g.
// the unresolved $HOME and its symlink-resolved form), so both spellings
// re-root to the same directory.
//
// Re-rooting is defined only for directories under home: a dir outside it has
// no home-relative part to transplant, so it is a loud error rather than a
// silent passthrough that would write links to an unexpected place.
func rerootAgentsFromHomes(cfg agents.Config, homes []string, agentHome string) (agents.Config, error) {
	rerooted := make([]agents.Agent, 0, len(cfg.Agents))
	for _, agent := range cfg.Agents {
		relative, found := "", false
		for _, home := range homes {
			rel, err := filepath.Rel(home, agent.Dir)
			if err != nil {
				return agents.Config{}, fmt.Errorf("agent %s: locate %q under home %q: %w", agent.Name, agent.Dir, home, err)
			}
			if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			relative, found = rel, true
			break
		}
		if !found {
			return agents.Config{}, fmt.Errorf("agent %s: skills dir %q is not under home %q; --agent-home cannot re-root it", agent.Name, agent.Dir, strings.Join(homes, " or "))
		}
		rerooted = append(rerooted, agents.Agent{Name: agent.Name, Dir: filepath.Join(agentHome, relative)})
	}
	return agents.Config{Agents: rerooted}, nil
}

// agentAlias records an agent dropped from the effective config because its
// directory resolves to the same real directory as owner's.
type agentAlias struct {
	name    string
	owner   string
	realDir string
}

// aliasWarnings renders one warning per dropped agent, naming both agents so
// the user can fix agents.toml.
func aliasWarnings(aliases []agentAlias) []string {
	warnings := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		warnings = append(warnings, fmt.Sprintf("agent %s maps to the same directory as agent %s (%s); syncing it once under %s", alias.name, alias.owner, alias.realDir, alias.owner))
	}
	return warnings
}

// applyOverrides is overrideAgents with the dropped aliases rendered as
// warnings, for the commands that only need to report them.
func applyOverrides(storeDirs []string, cfg agents.Config, agentHomeFlag string) (agents.Config, []string, error) {
	effective, aliases, err := overrideAgents(storeDirs, cfg, agentHomeFlag)
	if err != nil {
		return agents.Config{}, nil, err
	}
	return effective, aliasWarnings(aliases), nil
}

// overrideAgents applies the --agent-home flag. An empty flag is a no-op, so
// the configured agents flow through unchanged. The flag path expands only "~"
// (the shell has already expanded variables) and is symlink-resolved so
// aliases of one directory key state identically.
//
// Agent directories are then validated: too-broad dirs and dirs overlapping
// any store are errors (copy mode would recurse into itself), and agents that
// share a real directory collapse to the first, each dropped agent returned as
// an alias of the one kept.
func overrideAgents(storeDirs []string, cfg agents.Config, agentHomeFlag string) (agents.Config, []agentAlias, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return agents.Config{}, nil, fmt.Errorf("resolve home directory: %w", err)
	}
	effectiveHome, err := pathutil.ResolveExisting(home)
	if err != nil {
		return agents.Config{}, nil, err
	}
	if agentHomeFlag != "" {
		absolute, err := pathutil.Abs(agentHomeFlag)
		if err != nil {
			return agents.Config{}, nil, err
		}
		agentHome, err := pathutil.ResolveExisting(absolute)
		if err != nil {
			return agents.Config{}, nil, err
		}
		cfg, err = rerootAgentsFromHomes(cfg, []string{home, effectiveHome}, agentHome)
		if err != nil {
			return agents.Config{}, nil, err
		}
		effectiveHome = agentHome
	}
	resolvedStores := make([]string, 0, len(storeDirs))
	for _, storeDir := range storeDirs {
		resolved, err := pathutil.ResolveExisting(storeDir)
		if err != nil {
			return agents.Config{}, nil, err
		}
		resolvedStores = append(resolvedStores, resolved)
	}

	kept := make([]agents.Agent, 0, len(cfg.Agents))
	ownerByRealDir := make(map[string]string, len(cfg.Agents))
	var aliases []agentAlias
	for _, agent := range cfg.Agents {
		resolvedDir, err := pathutil.ResolveExisting(agent.Dir)
		if err != nil {
			return agents.Config{}, nil, fmt.Errorf("agent %s: %w", agent.Name, err)
		}
		// Check the resolved forms so a symlink alias of home, or a spelling
		// using "..", cannot slip past the guard.
		if err := agents.CheckDir(resolvedDir, effectiveHome); err != nil {
			return agents.Config{}, nil, fmt.Errorf("agent %s: %w", agent.Name, err)
		}
		for index, resolvedStore := range resolvedStores {
			if pathutil.Overlaps(resolvedStore, resolvedDir) {
				return agents.Config{}, nil, fmt.Errorf("agent %s: skills dir %q overlaps the store %q", agent.Name, agent.Dir, storeDirs[index])
			}
		}
		if owner, seen := ownerByRealDir[resolvedDir]; seen {
			aliases = append(aliases, agentAlias{name: agent.Name, owner: owner, realDir: resolvedDir})
			continue
		}
		ownerByRealDir[resolvedDir] = agent.Name
		kept = append(kept, agent)
	}
	return agents.Config{Agents: kept, Stores: cfg.Stores}, aliases, nil
}
