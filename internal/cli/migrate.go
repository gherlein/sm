package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/config"
	"github.com/gherlein/sm/internal/legacy"
	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/state"
	"github.com/gherlein/sm/internal/store"
)

const (
	// newStoreSpelling is how migrate writes the default store into
	// "sources": the form a person would type.
	newStoreSpelling = "~/skills"
	newStoreDirMode  = 0o755
	mapConfigPrefix  = "map-"
)

// unsafeNameRune matches what may not appear in a generated config name.
var unsafeNameRune = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// plannedConfig is one config migrate will write, with the ledger it gets.
type plannedConfig struct {
	path       string
	file       config.File
	ledgerPath string
	targets    map[string]state.Target
	origin     string
}

// migrationPlan is everything migrate will do, computed before anything is
// written so a dry run and a real run report the same thing.
type migrationPlan struct {
	legacyConfig string
	legacyState  string
	createStore  string
	configs      []plannedConfig
	notes        []string
}

func runMigrate(ctx commandContext) int {
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dryRun := flags.Bool("dry-run", false, "report what would be written without writing")
	if code, done := parseFlags(flags, ctx); done {
		return code
	}
	plan, err := planMigration()
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: migrate: %v\n", err)
		return exitError
	}
	if *dryRun {
		printMigration(ctx.stdout, plan, true)
		fmt.Fprintln(ctx.stdout, "dry run: nothing written")
		return exitOK
	}
	if err := applyMigration(plan); err != nil {
		fmt.Fprintf(ctx.stderr, "sm: migrate: %v\n", err)
		return exitError
	}
	printMigration(ctx.stdout, plan, false)
	fmt.Fprintf(ctx.stdout, "left in place: %s, its profiles folder and %s; delete them once 'sm status' looks right\n", plan.legacyConfig, plan.legacyState)
	return exitOK
}

// planMigration converts agents.toml, the old profiles and the old state file
// into new configs and their ledgers. It refuses when config.json already
// exists, so it can never overwrite a config or start a second ledger for it.
func planMigration() (migrationPlan, error) {
	configPath, err := config.DefaultPath()
	if err != nil {
		return migrationPlan{}, err
	}
	if exists, err := config.Exists(configPath); err != nil {
		return migrationPlan{}, err
	} else if exists {
		return migrationPlan{}, fmt.Errorf("%s already exists; nothing to migrate", configPath)
	}
	legacyConfig, err := legacy.ConfigPath()
	if err != nil {
		return migrationPlan{}, err
	}
	if present, err := legacy.Exists(legacyConfig); err != nil {
		return migrationPlan{}, err
	} else if !present {
		return migrationPlan{}, fmt.Errorf("no %s to migrate; run 'sm probe' or 'sm init' to start a config", legacyConfig)
	}
	agentsFile, err := legacy.ReadAgents(legacyConfig)
	if err != nil {
		return migrationPlan{}, err
	}
	legacyState, err := legacy.StatePath()
	if err != nil {
		return migrationPlan{}, err
	}
	oldTargets, err := legacy.ReadState(legacyState)
	if err != nil {
		return migrationPlan{}, err
	}
	plan := migrationPlan{legacyConfig: legacyConfig, legacyState: legacyState}

	sources, createStore, err := migratedSources(agentsFile.Stores)
	if err != nil {
		return migrationPlan{}, err
	}
	plan.createStore = createStore

	main := plannedConfig{path: configPath, file: config.File{Sources: sources}, targets: map[string]state.Target{}, origin: "agents.toml"}
	// agentDirs holds every agent directory, as written and symlink-resolved,
	// so a mapped folder that is also an agent's directory is recognized.
	agentDirs := map[string]bool{}
	for _, agent := range agentsFile.Agents {
		expanded, err := agents.Expand(agent.Dir)
		if err != nil {
			return migrationPlan{}, fmt.Errorf("agent %q in %s: %w", agent.Label, legacyConfig, err)
		}
		agentDirs[expanded] = true
		if resolved, err := pathutil.ResolveExisting(expanded); err == nil {
			agentDirs[resolved] = true
		}
		main.file.Dests = append(main.file.Dests, config.FileDest{Name: agent.Label, Dir: agent.Dir, Copy: copyOnly(oldTargets[expanded])})
	}
	taken := map[string]bool{configPath: true}
	var extra []plannedConfig
	for _, dir := range sortedLegacyDirs(oldTargets) {
		target := oldTargets[dir]
		// A folder that was both mapped and an agent's directory was managed
		// by sync too (each run undid the other's selection); its records
		// belong to the default config, which keeps managing that agent.
		if !target.Mapped || isAgentDir(dir, agentDirs) {
			main.targets[dir] = state.Target{Links: target.Links, Copies: target.Copies}
			continue
		}
		// A mapped folder deleted by hand has nothing left on disk; 0.3's
		// clean --orphans dropped such records, and so does migrate.
		if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
			plan.notes = append(plan.notes, fmt.Sprintf("dropped the record of sm map folder %s: the folder no longer exists", dir))
			continue
		}
		names := recordedNames(target)
		if len(names) == 0 {
			plan.notes = append(plan.notes, fmt.Sprintf("dropped the empty record of sm map folder %s", dir))
			continue
		}
		path, err := freeConfigPath(mapConfigPrefix+filepath.Base(dir), taken)
		if err != nil {
			return migrationPlan{}, err
		}
		file := config.File{
			Sources: sources,
			Dests:   []config.FileDest{{Name: filepath.Base(dir), Dir: dir, Copy: copyOnly(target)}},
			Skills:  &names,
		}
		extra = append(extra, plannedConfig{
			path:    path,
			file:    file,
			targets: map[string]state.Target{dir: {Links: target.Links, Copies: target.Copies}},
			origin:  "sm map folder " + dir,
		})
	}

	profilesDir, err := legacy.ProfilesDir()
	if err != nil {
		return migrationPlan{}, err
	}
	profiles, err := legacy.ReadProfiles(profilesDir)
	if err != nil {
		return migrationPlan{}, err
	}
	for _, profile := range profiles {
		if len(profile.Skills) == 0 {
			plan.notes = append(plan.notes, fmt.Sprintf("skipped profile %s: it lists no skills", profile.Name))
			continue
		}
		path, err := freeConfigPath(profile.Name, taken)
		if err != nil {
			return migrationPlan{}, err
		}
		skills, _ := dedupeNames(profile.Skills)
		extra = append(extra, plannedConfig{
			path:    path,
			file:    config.File{Sources: sources, Skills: &skills},
			targets: map[string]state.Target{},
			origin:  "profile " + profile.Name,
		})
		plan.notes = append(plan.notes, fmt.Sprintf("%s has no dests yet: add one before 'sm sync --config %s'",
			path, strings.TrimSuffix(filepath.Base(path), ".json")))
	}

	// The default config is written last, so a failure part way leaves no
	// config.json and migrate can simply be run again.
	plan.configs = append(extra, main)
	for index := range plan.configs {
		ledgerPath, err := state.PathFor(plan.configs[index].path)
		if err != nil {
			return migrationPlan{}, err
		}
		plan.configs[index].ledgerPath = ledgerPath
	}
	return plan, nil
}

// migratedSources returns the "sources" for migrated configs and the store
// folder migrate must create, if any. An earlier release read its default
// store plus every [store] entry. With no [store] entries and no
// SM_DEFAULT_STORE_DIR, the new defaults (~/skills and the old
// $XDG_DATA_HOME/skills) already cover that, so "sources" is left out. Any
// other setup needs an explicit list: SM_DEFAULT_STORE_DIR (which still names
// the store ms and install-skill write to), or else ~/skills and the old
// default store when it exists, then the [store] entries as written. ~/skills
// is created when missing, since a listed source must exist and that is where
// install-skill now writes.
func migratedSources(stores []legacy.Labeled) (*[]string, string, error) {
	_, envSet := os.LookupEnv(store.DefaultStoreEnv)
	if !envSet && len(stores) == 0 {
		return nil, "", nil
	}
	var sources []string
	createStore := ""
	if envSet {
		defaultStore, err := store.DefaultPath()
		if err != nil {
			return nil, "", err
		}
		sources = append(sources, defaultStore)
	} else {
		newStore, err := store.DefaultPath()
		if err != nil {
			return nil, "", err
		}
		if _, err := os.Stat(newStore); errors.Is(err, fs.ErrNotExist) {
			createStore = newStore
		} else if err != nil {
			return nil, "", fmt.Errorf("inspect %s: %w", newStore, err)
		}
		sources = append(sources, newStoreSpelling)
		oldStore, err := store.LegacyPath()
		if err != nil {
			return nil, "", err
		}
		if _, err := os.Stat(oldStore); err == nil {
			sources = append(sources, oldStore)
		}
	}
	// A [store] entry naming a folder already listed was read once by 0.3;
	// it is listed once here too.
	listed := map[string]bool{}
	for _, source := range sources {
		listed[sameFolderKey(source)] = true
	}
	for _, entry := range stores {
		key := sameFolderKey(entry.Dir)
		if listed[key] {
			continue
		}
		listed[key] = true
		sources = append(sources, entry.Dir)
	}
	return &sources, createStore, nil
}

// isAgentDir reports whether dir, as written or symlink-resolved, is one of
// the agent directories.
func isAgentDir(dir string, agentDirs map[string]bool) bool {
	if agentDirs[dir] {
		return true
	}
	resolved, err := pathutil.ResolveExisting(dir)
	return err == nil && agentDirs[resolved]
}

// sameFolderKey expands and symlink-resolves a source as written, so two
// spellings of one folder compare equal; a value that cannot be expanded is
// its own key.
func sameFolderKey(source string) string {
	expanded, err := agents.Expand(source)
	if err != nil {
		return source
	}
	if resolved, err := pathutil.ResolveExisting(expanded); err == nil {
		return resolved
	}
	return expanded
}

// copyOnly reports whether a directory held only copies, so its dest should
// keep copy mode.
func copyOnly(target legacy.Target) bool {
	return len(target.Copies) > 0 && len(target.Links) == 0
}

func recordedNames(target legacy.Target) []string {
	seen := map[string]bool{}
	for name := range target.Links {
		seen[name] = true
	}
	for name := range target.Copies {
		seen[name] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func dedupeNames(names []string) ([]string, []string) {
	seen := map[string]bool{}
	var unique, duplicates []string
	for _, name := range names {
		if seen[name] {
			duplicates = append(duplicates, name)
			continue
		}
		seen[name] = true
		unique = append(unique, name)
	}
	return unique, duplicates
}

func sortedLegacyDirs(targets map[string]legacy.Target) []string {
	dirs := make([]string, 0, len(targets))
	for dir := range targets {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	return dirs
}

// freeConfigPath returns <config dir>/<name>.json for a sanitized name that
// neither an existing file nor an earlier planned config uses, adding -2, -3,
// ... as needed, and marks it taken.
func freeConfigPath(name string, taken map[string]bool) (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	base := strings.TrimLeft(unsafeNameRune.ReplaceAllString(name, "-"), ".-")
	if base == "" {
		base = "profile"
	}
	for suffix := 1; ; suffix++ {
		candidate := base
		if suffix > 1 {
			candidate = fmt.Sprintf("%s-%d", base, suffix)
		}
		path := filepath.Join(dir, candidate+".json")
		if taken[path] {
			continue
		}
		exists, err := config.Exists(path)
		if err != nil {
			return "", err
		}
		if exists {
			continue
		}
		taken[path] = true
		return path, nil
	}
}

// applyMigration writes every ledger first, then every config, the default
// config last. Both locks are held: the new shared one, and the old state
// file's, so neither a new nor an old sm can run meanwhile.
func applyMigration(plan migrationPlan) (err error) {
	lockPath, err := state.LockPath()
	if err != nil {
		return err
	}
	for _, path := range []string{lockPath, plan.legacyState} {
		unlock, lockErr := state.Lock(path, stateLockHolder)
		if lockErr != nil {
			return lockErr
		}
		defer func() {
			err = errors.Join(err, unlock())
		}()
	}
	if plan.createStore != "" {
		if err := os.MkdirAll(plan.createStore, newStoreDirMode); err != nil {
			return fmt.Errorf("create %s: %w", plan.createStore, err)
		}
	}
	for _, planned := range plan.configs {
		if len(planned.targets) == 0 {
			continue
		}
		ledger := state.State{Config: planned.path, Targets: planned.targets}
		if err := ledger.Save(planned.ledgerPath); err != nil {
			return err
		}
	}
	for _, planned := range plan.configs {
		if err := config.Create(planned.path, planned.file); err != nil {
			return err
		}
	}
	return nil
}

func printMigration(out io.Writer, plan migrationPlan, dryRun bool) {
	verb, createVerb := "wrote", "created"
	if dryRun {
		verb, createVerb = "would write", "would create"
	}
	if plan.createStore != "" {
		fmt.Fprintf(out, "%s store folder %s (ms and install-skill write here now)\n", createVerb, pathutil.Printable(plan.createStore))
	}
	for _, planned := range plan.configs {
		records := 0
		for _, target := range planned.targets {
			records += len(target.Links) + len(target.Copies)
		}
		fmt.Fprintf(out, "%s %s (from %s: %d dest(s)", verb, pathutil.Printable(planned.path), planned.origin, len(planned.file.Dests))
		if planned.file.Skills != nil {
			fmt.Fprintf(out, ", %d skill(s)", len(*planned.file.Skills))
		}
		fmt.Fprintln(out, ")")
		if planned.file.Sources != nil {
			fmt.Fprintf(out, "  sources: %s\n", pathutil.Printable(strings.Join(*planned.file.Sources, ", ")))
		}
		if records > 0 {
			fmt.Fprintf(out, "  ledger %s (%d record(s))\n", pathutil.Printable(planned.ledgerPath), records)
		}
	}
	for _, note := range plan.notes {
		fmt.Fprintf(out, "note: %s\n", pathutil.Printable(note))
	}
}
