package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/gherlein/sm/internal/agents"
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
	{"setup", []string{"probe", "init"}},
	{"subsets", []string{"map", "unmap"}},
	{"cleanup", []string{"clean"}},
	{"this tool's own skill", []string{"install-skill", "print-skill"}},
}

const helpNameWidth = 14

// printUsage writes the top-level help: what sm is, its commands grouped by
// task (each with its flags), a quick start, this machine's resolved paths,
// and exit statuses. It only reads; any problem with the setup is shown in
// the text rather than failing the help.
func printUsage(w io.Writer) {
	fmt.Fprintf(w, "sm %s - mirror one skills store into every AI agent's skills folder\n", version.Version)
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
	fmt.Fprintln(w, "  sm probe              detect your agents and add them to agents.toml")
	fmt.Fprintln(w, "  sm sync --dry-run     preview what would change")
	fmt.Fprintln(w, "  sm sync               link the store into every agent")
	fmt.Fprintln(w, "  sm status             check: each agent should show missing=0 unmanaged=0 dangling=0")
	fmt.Fprintln(w, "  (skills an agent already has: copy them into the store first with 'ms <agent skills folder>')")
	fmt.Fprintln(w)
	printMachine(w)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "sync and map print each link they make or remove; -v or --verbose, anywhere on the")
	fmt.Fprintln(w, "line, adds every other action. --version prints the version.")
	fmt.Fprintln(w, "exit status: 0 ok, 1 error, 2 usage, 3 install-skill refused")
	fmt.Fprintln(w, "more: 'sm print-skill' prints the full guide; README at https://github.com/gherlein/sm")
}

// printMachine writes the paths sm would use right now, resolved from the
// environment and agents.toml.
func printMachine(w io.Writer) {
	fmt.Fprintln(w, "on this machine")
	fmt.Fprintf(w, "  default store   %s\n", helpinfo.DefaultStore())
	configPath, err := agents.DefaultConfigPath()
	if err != nil {
		fmt.Fprintf(w, "  config          error: %s\n", pathutil.Printable(err.Error()))
	} else {
		printExtraStores(w, configPath)
		fmt.Fprintf(w, "  config          %s  %s\n", pathutil.Printable(configPath), describeConfig(configPath))
	}
	statePath, err := state.DefaultPath()
	if err != nil {
		fmt.Fprintf(w, "  state           error: %s\n", pathutil.Printable(err.Error()))
		return
	}
	fmt.Fprintf(w, "  state           %s\n", pathutil.Printable(statePath))
}

// printExtraStores lists the [store] entries. They are read on their own so a
// broken [agents] line does not hide them.
func printExtraStores(w io.Writer, configPath string) {
	const label = "  extra stores    "
	extras, err := agents.LoadStores(configPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fmt.Fprintln(w, label+"none (add a [store] table to agents.toml)")
	case err != nil:
		fmt.Fprintln(w, label+"unknown (agents.toml cannot be loaded; see config below)")
	case len(extras) == 0:
		fmt.Fprintln(w, label+"none (add a [store] table to agents.toml)")
	default:
		for index, extra := range extras {
			prefix := label
			if index > 0 {
				prefix = strings.Repeat(" ", len(label))
			}
			contents := helpinfo.StoreContents(extra)
			if isDefaultStore(extra) {
				contents = "same folder as the default store; read once"
			}
			fmt.Fprintf(w, "%s%s  (%s)\n", prefix, pathutil.Printable(extra), contents)
		}
	}
}

// isDefaultStore reports whether dir resolves to the default store's folder,
// which sync reads once however many times it is listed. A path that cannot be
// resolved is reported as different; its own contents line says why.
func isDefaultStore(dir string) bool {
	defaultStore, err := store.DefaultPath()
	if err != nil {
		return false
	}
	resolvedDefault, err := pathutil.ResolveExisting(defaultStore)
	if err != nil {
		return false
	}
	resolved, err := pathutil.ResolveExisting(dir)
	return err == nil && resolved == resolvedDefault
}

// describeConfig summarizes agents.toml: the enabled agents, or why there
// are none.
func describeConfig(configPath string) string {
	cfg, err := agents.Load(configPath)
	if errors.Is(err, fs.ErrNotExist) {
		return "(not found; run 'sm probe' or 'sm init')"
	}
	if err != nil {
		return "error: " + pathutil.Printable(err.Error())
	}
	if len(cfg.Agents) == 0 {
		return "(no agents enabled; run 'sm probe' or edit it)"
	}
	names := make([]string, 0, len(cfg.Agents))
	for _, agent := range cfg.Agents {
		names = append(names, agent.Name)
	}
	return fmt.Sprintf("(%d agents: %s)", len(names), strings.Join(names, ", "))
}
