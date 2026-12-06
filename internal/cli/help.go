package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/gherlein/sm/internal/config"
	"github.com/gherlein/sm/internal/helpinfo"
	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/state"
	"github.com/gherlein/sm/internal/store"
	"github.com/gherlein/sm/version"
)

// helpGroup is one titled block of commands in the top-level help, listed in
// the order a user meets them.
type helpGroup struct {
	title    string
	commands []string
}

var helpGroups = []helpGroup{
	{"everyday", []string{"sync", "status"}},
	{"setup", []string{"probe", "init", "migrate"}},
	{"cleanup", []string{"clean"}},
	{"this tool's own skill", []string{"install-skill", "print-skill"}},
}

const helpNameWidth = 14

// printUsage writes the top-level help: what sm is, its commands grouped by
// task (each with its flags), a quick start, this machine's resolved paths,
// and exit statuses. It only reads; any problem with the setup is shown in
// the text rather than failing the help.
func printUsage(w io.Writer) {
	fmt.Fprintf(w, "sm %s - place skills from source folders into every AI agent's skills folder\n", version.Version)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "usage: sm [-v] <command> [flags]      ('sm <command> -h' for a command's full flag help)")
	for _, group := range helpGroups {
		fmt.Fprintln(w)
		fmt.Fprintln(w, group.title)
		for _, name := range group.commands {
			fmt.Fprintf(w, "  %-*s %s\n", helpNameWidth, name, commands[name].summary)
			fmt.Fprintf(w, "  %-*s flags: %s\n", helpNameWidth, "", commands[name].flagSummary)
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "quick start")
	fmt.Fprintln(w, "  sm probe              detect your agents and add them to config.json")
	fmt.Fprintln(w, "  sm sync --dry-run     preview what would change")
	fmt.Fprintln(w, "  sm sync               link every source skill into every dest")
	fmt.Fprintln(w, "  sm status             check: each dest should show missing=0 unmanaged=0 dangling=0")
	fmt.Fprintln(w, "  (skills an agent already has: copy them into the store first with 'ms <agent skills folder>')")
	fmt.Fprintln(w, "  (upgrading from an earlier release with agents.toml: run 'sm migrate' first)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "configs")
	fmt.Fprintln(w, "  A config is a JSON file: {\"sources\": [...], \"dests\": [{\"name\", \"dir\", \"copy\"}], \"skills\": [...]}.")
	fmt.Fprintln(w, "  Without \"sources\" it reads ~/skills (or $SM_DEFAULT_STORE_DIR) and $XDG_DATA_HOME/skills;")
	fmt.Fprintln(w, "  without \"skills\" it places every skill. --config NAME uses <config dir>/NAME.json, so a")
	fmt.Fprintln(w, "  config listing a few skills and one dest is a profile. Each config has its own ledger.")
	fmt.Fprintln(w)
	printMachine(w)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "sync prints each link it makes or removes; -v or --verbose, anywhere on the")
	fmt.Fprintln(w, "line, adds every other action. --version prints the version.")
	fmt.Fprintln(w, "exit status: 0 ok, 1 error, 2 usage, 3 install-skill refused")
	fmt.Fprintln(w, "more: 'sm print-skill' prints the full guide; README at https://github.com/gherlein/sm")
}

// printMachine writes the paths sm would use right now with the default
// config, resolved from the environment and that config.
func printMachine(w io.Writer) {
	fmt.Fprintln(w, "on this machine")
	fmt.Fprintf(w, "  default store   %s\n", helpinfo.DefaultStore())
	configPath, err := config.DefaultPath()
	if err != nil {
		fmt.Fprintf(w, "  config          error: %s\n", pathutil.Printable(err.Error()))
	} else {
		fmt.Fprintf(w, "  config          %s  %s\n", pathutil.Printable(configPath), describeConfig(configPath))
		printSources(w, configPath)
	}
	stateDir, err := state.Dir()
	if err != nil {
		fmt.Fprintf(w, "  state           error: %s\n", pathutil.Printable(err.Error()))
		return
	}
	fmt.Fprintf(w, "  state           %s  (one ledger per config, the lock, ms's ingest log)\n", pathutil.Printable(stateDir))
}

// printSources lists the folders the default config reads.
func printSources(w io.Writer, configPath string) {
	const label = "  sources         "
	cfg, err := config.Load(configPath)
	if errors.Is(err, fs.ErrNotExist) {
		sources, defaultErr := store.DefaultSources()
		if defaultErr != nil {
			fmt.Fprintln(w, label+"error: "+pathutil.Printable(defaultErr.Error()))
			return
		}
		cfg = config.Config{Sources: sources, DefaultSources: true}
	} else if err != nil {
		fmt.Fprintln(w, label+"unknown (the config cannot be loaded; see above)")
		return
	}
	for index, source := range cfg.Sources {
		prefix := label
		if index > 0 {
			prefix = strings.Repeat(" ", len(label))
		}
		contents := helpinfo.StoreContents(source)
		if cfg.DefaultSources {
			contents += "; default"
		}
		fmt.Fprintf(w, "%s%s  (%s)\n", prefix, pathutil.Printable(source), contents)
	}
}

// describeConfig summarizes the config: its dests, or why there are none.
func describeConfig(configPath string) string {
	cfg, err := config.Load(configPath)
	if errors.Is(err, fs.ErrNotExist) {
		if hint := migrateHint(configPath); hint != "" {
			return "(not found; run 'sm migrate' to convert agents.toml)"
		}
		return "(not found; run 'sm probe' or 'sm init')"
	}
	if err != nil {
		return "error: " + pathutil.Printable(err.Error())
	}
	if len(cfg.Agents) == 0 {
		return "(no dests; run 'sm probe' or edit it)"
	}
	names := make([]string, 0, len(cfg.Agents))
	for _, agent := range cfg.Agents {
		names = append(names, agent.Name)
	}
	return fmt.Sprintf("(%d dests: %s)", len(names), strings.Join(names, ", "))
}
