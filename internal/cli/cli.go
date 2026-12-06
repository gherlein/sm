// Package cli implements the sm command line.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"

	"github.com/gherlein/sm/internal/carried"
	"github.com/gherlein/sm/internal/config"
	"github.com/gherlein/sm/internal/legacy"
	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/state"
	"github.com/gherlein/sm/skill"
	"github.com/gherlein/sm/version"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// commandContext carries the parsed global options to a subcommand.
type commandContext struct {
	args    []string
	verbose bool
	stdout  io.Writer
	stderr  io.Writer
}

type command struct {
	summary string
	// flagSummary is the one-line flag listing shown in the top-level usage;
	// each run function owns the authoritative flag definitions.
	flagSummary string
	run         func(commandContext) int
}

// configFlagUsage is the --config help shared by every verb that reads a config.
const configFlagUsage = "config to use: a name (<config dir>/NAME.json) or a path to a .json file (default: config.json)"

// commands is the subcommand registry; new verbs register here.
var commands = map[string]command{
	"sync": {
		summary:     "place the config's skills in each of its dests",
		flagSummary: "[--config NAME|PATH] [--dry-run] [--allow-empty]",
		run:         runSync,
	},
	"init": {
		summary:     "write a starter config",
		flagSummary: "[--config NAME|PATH]",
		run:         runInit,
	},
	"status": {
		summary:     "report linked, missing, unmanaged and dangling skills",
		flagSummary: "[--config NAME|PATH]",
		run:         runStatus,
	},
	"clean": {
		summary:     "remove every link and copy the config's ledger records",
		flagSummary: "[--config NAME|PATH] [--dest NAME] [--orphans]",
		run:         runClean,
	},
	"probe": {
		summary:     "detect installed agents and add them to the config's dests",
		flagSummary: "[--config NAME|PATH] [--yes] [--dry-run]",
		run:         runProbe,
	},
	"migrate": {
		summary:     "convert an earlier release's agents.toml, profiles and state",
		flagSummary: "[--dry-run]",
		run:         runMigrate,
	},
	"install-skill": {
		summary:     "install the carried skill into the store",
		flagSummary: "[--dir DIR] [-f|--force]",
		run:         runInstallSkill,
	},
	"print-skill": {
		summary:     "print the carried skill's SKILL.md to stdout",
		flagSummary: "(no flags)",
		run:         runPrintSkill,
	},
}

// carriedSkill is the one skill this binary embeds and can install or print.
func carriedSkill() carried.Skill {
	return carried.Skill{FS: skill.FS, Name: skill.Name}
}

// runInstallSkill and runPrintSkill satisfy the Skill Self-Installation
// Specification; they deliberately bypass config, state, and target resolution
// so a freshly built binary can install or print its skill before it is set up.
func runInstallSkill(ctx commandContext) int {
	return carried.RunInstall(carriedSkill(), "sm", ctx.args, ctx.stdout, ctx.stderr)
}

func runPrintSkill(ctx commandContext) int {
	return carried.RunPrint(carriedSkill(), "sm", ctx.args, ctx.stdout, ctx.stderr)
}

// Run dispatches args and returns the process exit code. -v/--verbose is
// global and accepted anywhere, so it is stripped before dispatch.
func Run(args []string, stdout, stderr io.Writer) int {
	verbose := false
	var remaining []string
	for _, arg := range args {
		if arg == "-v" || arg == "--verbose" {
			verbose = true
			continue
		}
		remaining = append(remaining, arg)
	}

	if len(remaining) == 0 {
		printUsage(stderr)
		return exitUsage
	}
	switch remaining[0] {
	case "-h", "--help", "help":
		printUsage(stdout)
		return exitOK
	case "--version", "version":
		fmt.Fprintf(stdout, "sm %s\n", version.Version)
		return exitOK
	}
	selected, known := commands[remaining[0]]
	if !known {
		fmt.Fprintf(stderr, "sm: unknown command %q\n", remaining[0])
		printUsage(stderr)
		return exitUsage
	}
	return selected.run(commandContext{args: remaining[1:], verbose: verbose, stdout: stdout, stderr: stderr})
}

// parseFlags parses a subcommand's arguments. The second result is true when
// the caller must return the first immediately: flag.ErrHelp is a successful
// request for help (exit 0, usage on stdout), any other parse failure, a
// positional argument, or an explicitly empty flag value is a usage error
// (exit 2, diagnostics on stderr).
//
// No subcommand takes positional arguments, and the stdlib stops parsing at
// the first one, so "sm sync now --dry-run" would silently drop --dry-run and
// "sm clean a" would clean every agent; both are refused. An empty value (for
// example an unset shell variable) would otherwise read as "flag not given"
// and widen the scope to the defaults, such as the real agent directories.
func parseFlags(flags *flag.FlagSet, ctx commandContext) (int, bool) {
	flags.SetOutput(io.Discard)
	err := flags.Parse(ctx.args)
	if errors.Is(err, flag.ErrHelp) {
		flags.SetOutput(ctx.stdout)
		fmt.Fprintln(ctx.stdout, usageLine(flags))
		flags.PrintDefaults()
		return exitOK, true
	}
	if err == nil {
		err = argumentError(flags)
	}
	if err == nil {
		return exitOK, false
	}
	fmt.Fprintf(ctx.stderr, "sm %s: %v\n", flags.Name(), err)
	fmt.Fprintln(ctx.stderr, usageLine(flags))
	flags.PrintDefaults()
	return exitUsage, true
}

// argumentError reports a positional argument or an explicitly provided flag
// whose value is empty. flag.Visit sees only flags that were set, so an empty
// default is never mistaken for an empty value; a boolean flag's value is
// never empty.
func argumentError(flags *flag.FlagSet) error {
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	var emptyFlag string
	flags.Visit(func(set *flag.Flag) {
		if emptyFlag == "" && set.Value.String() == "" {
			emptyFlag = set.Name
		}
	})
	if emptyFlag != "" {
		return fmt.Errorf("--%s must not be empty", emptyFlag)
	}
	return nil
}

// usageLine omits the "[flags]" placeholder for a command that has none, so
// the header does not advertise flags that do not exist.
func usageLine(flags *flag.FlagSet) string {
	hasFlags := false
	flags.VisitAll(func(*flag.Flag) { hasFlags = true })
	if !hasFlags {
		return fmt.Sprintf("usage: sm %s", flags.Name())
	}
	return fmt.Sprintf("usage: sm %s [flags]", flags.Name())
}

// loadConfig resolves the --config value and loads that config, reporting any
// failure on stderr. A missing default config next to an earlier release's
// agents.toml points at 'sm migrate': running 'sm init' there would start an
// empty ledger and leave every existing link unmanaged.
func loadConfig(ctx commandContext, configFlag string) (config.Config, bool) {
	configPath, err := config.Resolve(configFlag)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return config.Config{}, false
	}
	cfg, err := config.Load(configPath)
	if err == nil {
		return cfg, true
	}
	if !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return config.Config{}, false
	}
	if hint := migrateHint(configPath); hint != "" {
		fmt.Fprintf(ctx.stderr, "sm: %s\n", hint)
		return config.Config{}, false
	}
	initCommand := "sm init"
	if configFlag != "" {
		initCommand += " --config " + configFlag
	}
	fmt.Fprintf(ctx.stderr, "sm: %v (run '%s' or 'sm probe' to create it)\n", err, initCommand)
	return config.Config{}, false
}

// migrateHint returns the message telling the user to run 'sm migrate', when
// configPath is the default config and an earlier release's agents.toml
// exists; otherwise "".
func migrateHint(configPath string) string {
	defaultPath, err := config.DefaultPath()
	if err != nil || configPath != defaultPath {
		return ""
	}
	legacyPath, err := legacy.ConfigPath()
	if err != nil {
		return ""
	}
	present, err := legacy.Exists(legacyPath)
	if err != nil || !present {
		return ""
	}
	return fmt.Sprintf("%s does not exist, but %s from an earlier release does; run 'sm migrate' to convert it", configPath, legacyPath)
}

// noSourcesMessage says that none of a config's default source folders
// exists, and how to fix it.
func noSourcesMessage(cfg config.Config) string {
	return fmt.Sprintf("no source folder exists (looked in %s); create %s, or add \"sources\" to %s",
		strings.Join(cfg.Sources, ", "), cfg.Sources[0], cfg.Path)
}

// noDestsMessage is the whole sync or clean output when the config has no
// dests; a bare "sync:" would read as a silent no-op instead of a gap.
func noDestsMessage(configPath string) string {
	return "no dests in " + configPath + " (run 'sm probe' or edit it)"
}

func runSync(ctx commandContext) int {
	flags := flag.NewFlagSet("sync", flag.ContinueOnError)
	configFlag := flags.String("config", "", configFlagUsage)
	dryRun := flags.Bool("dry-run", false, "report changes without making them")
	allowEmpty := flags.Bool("allow-empty", false, "let sources with no skills remove every entry sm recorded (refused by default)")
	if code, done := parseFlags(flags, ctx); done {
		return code
	}
	resolved, ok := resolvePaths(ctx, *configFlag)
	if !ok {
		return exitError
	}
	// With none of the default folders present there is nothing to place;
	// carrying on would only reconcile toward an empty set.
	if len(resolved.cfg.Agents) > 0 && resolved.cfg.DefaultSources && len(resolved.storeDirs) == 0 {
		fmt.Fprintf(ctx.stderr, "sm: %s; no changes made\n", noSourcesMessage(resolved.cfg))
		return exitError
	}
	cfg, warnings, err := applyOverrides(resolved.storeDirs, resolved.cfg)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return exitError
	}
	for _, warning := range warnings {
		fmt.Fprintf(ctx.stderr, "sm: warning: %s\n", warning)
	}

	if !*dryRun {
		if err := tightenStateDir(resolved.statePath); err != nil {
			fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
			return exitError
		}
	}
	options := syncOptions{DryRun: *dryRun, Verbose: ctx.verbose, AllowEmpty: *allowEmpty}
	summary, err := doSync(cfg, resolved.storeDirs, resolved.statePath, resolved.lockPath, options, ctx.stderr)
	// A run whose only failures were isolated per-skill copy errors still
	// returns its summary, so what did happen is reported before the errors.
	if summary != "" {
		fmt.Fprintln(ctx.stdout, summary)
	}
	if err != nil {
		// Copy errors name files inside store skills, which can be
		// third-party content ingested by ms; they are printed terminal-safe.
		fmt.Fprintf(ctx.stderr, "sm: sync failed: %s\n", pathutil.PrintableLines(err.Error()))
		return exitError
	}
	return exitOK
}

// resolvedPaths bundles what every config-reading command needs: the loaded
// config, its symlink-resolved source folders, its ledger and the shared lock.
type resolvedPaths struct {
	cfg       config.Config
	storeDirs []string
	statePath string
	lockPath  string
}

// resolvePaths loads the config named by configFlag and resolves its sources,
// its ledger and the lock, reporting any failure on stderr.
func resolvePaths(ctx commandContext, configFlag string) (resolvedPaths, bool) {
	cfg, ok := loadConfig(ctx, configFlag)
	if !ok {
		return resolvedPaths{}, false
	}
	for _, duplicate := range cfg.DuplicateSkills {
		fmt.Fprintf(ctx.stderr, "sm: warning: %s lists skill %s more than once\n", cfg.Path, duplicate)
	}
	storeDirs, err := resolveStores(cfg)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return resolvedPaths{}, false
	}
	statePath, err := state.PathFor(cfg.Path)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return resolvedPaths{}, false
	}
	lockPath, err := state.LockPath()
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return resolvedPaths{}, false
	}
	return resolvedPaths{cfg: cfg, storeDirs: storeDirs, statePath: statePath, lockPath: lockPath}, true
}

func runInit(ctx commandContext) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	configFlag := flags.String("config", "", configFlagUsage)
	if code, done := parseFlags(flags, ctx); done {
		return code
	}
	configPath, err := config.Resolve(*configFlag)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return exitError
	}
	if hint := migrateHint(configPath); hint != "" {
		fmt.Fprintf(ctx.stderr, "sm: init refused: %s\n", hint)
		return exitError
	}
	if err := config.Create(configPath, config.File{}); err != nil {
		fmt.Fprintf(ctx.stderr, "sm: init failed: %v\n", err)
		return exitError
	}
	fmt.Fprintf(ctx.stdout, "wrote starter config to %s; add dests with 'sm probe' or by editing it\n", configPath)
	return exitOK
}

func sortedCommandNames() []string {
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
