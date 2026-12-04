package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/link"
	"github.com/gherlein/sm/internal/mapsel"
	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/profile"
	"github.com/gherlein/sm/internal/state"
	"github.com/gherlein/sm/internal/store"
)

const mapUsage = "usage: sm map [--profile NAME | --from PATH] [--copy] [--dry-run] [--store DIR] <target-dir> [skill ...]"

// runMap projects a profile-named subset of the store into one caller-named
// folder as reconciled symlinks (or copies with --copy). The target is taken
// literally. It reuses sync's reconcile primitives against a synthetic agent
// whose directory is the target, and marks that state target Mapped so
// clean --orphans leaves it alone.
func runMap(ctx commandContext) int {
	flags := flag.NewFlagSet("map", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	profileName := flags.String("profile", "", "named profile in the profiles dir")
	fromPath := flags.String("from", "", "profile file path")
	dryRun := flags.Bool("dry-run", false, "report changes without making them")
	copyMode := flags.Bool("copy", false, "materialize real copied directories instead of symlinks")
	storeFlag := flags.String("store", "", storeFlagUsage)

	// map is the one verb with positionals, so it parses them itself: the
	// shared parseFlags rejects positionals and stdlib flag stops at the first.
	positionals, parseErr := parsePositionals(flags, ctx.args)
	if errors.Is(parseErr, flag.ErrHelp) {
		// Match every other verb's -h/--help: full flag help on stdout, exit 0.
		flags.SetOutput(ctx.stdout)
		fmt.Fprintln(ctx.stdout, mapUsage)
		flags.PrintDefaults()
		return exitOK
	}
	if parseErr != nil || len(positionals) == 0 {
		fmt.Fprintln(ctx.stderr, mapUsage)
		return exitUsage
	}
	targetDir := positionals[0]
	adhoc := positionals[1:]

	sources := 0
	if *profileName != "" {
		sources++
	}
	if *fromPath != "" {
		sources++
	}
	if len(adhoc) > 0 {
		sources++
	}
	if sources != 1 {
		fmt.Fprintln(ctx.stderr, mapUsage)
		return exitUsage
	}

	names, duplicates, err := mapNames(*profileName, *fromPath, adhoc)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
		return exitError
	}
	if len(duplicates) > 0 {
		fmt.Fprintf(ctx.stderr, "sm map: warning: profile lists more than once: %s\n", strings.Join(duplicates, ", "))
	}

	storeDirs, err := mapStores(*storeFlag)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
		return exitError
	}
	listing, _, err := store.EnumerateStores(storeDirs)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
		return exitError
	}
	for _, storeDir := range storeDirs {
		if err := store.RequireNotWorldWritable(storeDir); err != nil {
			fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
			return exitError
		}
	}
	for _, warning := range listing.Warnings {
		fmt.Fprintf(ctx.stderr, "sm map: warning: %s\n", warning)
	}

	selected, err := mapsel.Select(listing, names)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
		return exitError
	}

	resolvedTarget, err := pathutil.Abs(targetDir)
	if err == nil {
		resolvedTarget, err = pathutil.ResolveExisting(resolvedTarget)
	}
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
		return exitError
	}

	desired := make(map[string]string, len(selected))
	pins := make(map[string]link.StorePin, len(selected))
	for _, skill := range selected {
		desired[skill.Name] = skill.Dir
		pins[skill.Name] = link.StorePin{Dir: skill.Identity, Manifest: skill.ManifestIdentity}
	}
	unusable := make(map[string]bool, len(listing.Unusable))
	for _, name := range listing.Unusable {
		unusable[name] = true
	}

	statePath, err := state.DefaultPath()
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
		return exitError
	}

	agent := agents.Agent{Name: resolvedTarget, Dir: resolvedTarget}
	opts := syncOptions{CopyMode: *copyMode, DryRun: *dryRun, Verbose: ctx.verbose}

	if !*dryRun {
		if err := tightenStateDir(statePath); err != nil {
			fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
			return exitError
		}
		unlock, lockErr := state.Lock(statePath, stateLockHolder)
		if lockErr != nil {
			fmt.Fprintf(ctx.stderr, "sm map: %v\n", lockErr)
			return exitError
		}
		defer func() {
			if unlockErr := unlock(); unlockErr != nil {
				fmt.Fprintf(ctx.stderr, "sm map: %v\n", unlockErr)
			}
		}()
	}

	current, err := state.Load(statePath)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm map: %v\n", err)
		return exitError
	}
	// Mark the target before applying; setLinks/setCopies preserve it.
	marked := current.Targets[resolvedTarget]
	marked.Mapped = true
	current.Targets[resolvedTarget] = marked

	var counts syncCounts
	var skillErrors []error
	if *copyMode {
		counts, skillErrors, err = applyCopyTarget(&current, agent, desired, pins, unusable, statePath, opts, ctx.stderr)
	} else {
		counts, err = applyLinkTarget(&current, agent, desired, unusable, statePath, opts, ctx.stderr)
	}
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm map: %s\n", pathutil.PrintableLines(errors.Join(append(skillErrors, err)...).Error()))
		return exitError
	}

	if !*dryRun {
		if saveErr := current.Save(statePath); saveErr != nil {
			fmt.Fprintf(ctx.stderr, "sm map: %v\n", saveErr)
			return exitError
		}
	}

	if *copyMode {
		fmt.Fprintf(ctx.stdout, "map: +%d ~%d -%d\n", counts.created, counts.refreshed, counts.removed)
	} else {
		fmt.Fprintf(ctx.stdout, "map: +%d -%d\n", counts.created, counts.removed)
	}
	if len(skillErrors) > 0 {
		fmt.Fprintf(ctx.stderr, "sm map: %s\n", pathutil.PrintableLines(errors.Join(skillErrors...).Error()))
		return exitError
	}
	return exitOK
}

// mapNames resolves the selection to a list of skill names from exactly one of
// a named profile, a profile file path, or an ad-hoc command-line list. It also
// returns the names a profile listed more than once, so the caller can warn.
func mapNames(profileName, fromPath string, adhoc []string) (names, duplicates []string, err error) {
	switch {
	case profileName != "":
		if err := profile.ValidName(profileName); err != nil {
			return nil, nil, err
		}
		dir, err := profile.DefaultDir()
		if err != nil {
			return nil, nil, err
		}
		return readProfile(profile.NamePath(dir, profileName))
	case fromPath != "":
		return readProfile(fromPath)
	default:
		return adhoc, nil, nil
	}
}

func readProfile(path string) (names, duplicates []string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return profile.Parse(data)
}

// mapStores returns the stores sm map reads. map does not need agents.toml,
// so a missing file means no [store] extras; a file that exists but is
// malformed is still an error, since its [store] table cannot be trusted. Only
// [store] is expanded: map never uses [agents]. Under --store the config is
// not read at all.
func mapStores(storeFlag string) ([]string, error) {
	if storeFlag != "" {
		return resolveStores(agents.Config{}, storeFlag)
	}
	configPath, err := agents.DefaultConfigPath()
	if err != nil {
		return nil, err
	}
	stores, err := agents.LoadStores(configPath)
	if errors.Is(err, fs.ErrNotExist) {
		stores = nil
	} else if err != nil {
		return nil, err
	}
	return resolveStores(agents.Config{Stores: stores}, "")
}

// parsePositionals parses flags that may appear anywhere among positional
// arguments: it re-parses after each positional so a flag following the target
// is still honored. It returns the parse error (including flag.ErrHelp) so the
// caller can distinguish a help request from a malformed flag.
func parsePositionals(flags *flag.FlagSet, args []string) (positionals []string, err error) {
	rem := args
	for {
		if parseErr := flags.Parse(rem); parseErr != nil {
			return nil, parseErr
		}
		rem = flags.Args()
		if len(rem) == 0 {
			return positionals, nil
		}
		positionals = append(positionals, rem[0])
		rem = rem[1:]
	}
}
