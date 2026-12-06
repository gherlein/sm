package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/config"
	"github.com/gherlein/sm/internal/probe"
)

// loadForProbe returns the config file at cfgPath as written and its loaded
// dests. A missing config means "no dests yet", not a failure, because probe
// is a way a first config gets created.
func loadForProbe(cfgPath string) (config.File, []agents.Agent, error) {
	file, err := config.Read(cfgPath)
	if errors.Is(err, fs.ErrNotExist) {
		return config.File{}, nil, nil
	}
	if err != nil {
		return config.File{}, nil, err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return config.File{}, nil, err
	}
	return file, cfg.Agents, nil
}

// doProbe detects installed agents and adds the confirmed ones to the
// config's dests, writing the file only when something was added.
func doProbe(cfgPath string, home string, onPath func(string) bool, confirm func(probe.Found) bool, out io.Writer) ([]string, error) {
	found, err := probe.Detect(agents.Registry(), home, onPath)
	if err != nil {
		return nil, err
	}
	file, configured, err := loadForProbe(cfgPath)
	if err != nil {
		return nil, err
	}
	updated, added := probe.AddMissing(file, configured, found, confirm)
	if len(added) == 0 {
		fmt.Fprintln(out, "no new agents added")
		return added, nil
	}
	if err := config.Write(cfgPath, updated); err != nil {
		return nil, err
	}
	fmt.Fprintf(out, "added to %s: %s\n", cfgPath, strings.Join(added, ", "))
	return added, nil
}

// doProbeDryRun reports the agents probe would add without touching cfgPath.
func doProbeDryRun(cfgPath, home string, onPath func(string) bool, out io.Writer) ([]string, error) {
	found, err := probe.Detect(agents.Registry(), home, onPath)
	if err != nil {
		return nil, err
	}
	_, configured, err := loadForProbe(cfgPath)
	if err != nil {
		return nil, err
	}
	var wouldAdd []string
	for _, candidate := range probe.Missing(configured, found) {
		fmt.Fprintf(out, "would add %s (%s)\n", candidate.Name, candidate.Dir)
		wouldAdd = append(wouldAdd, candidate.Name)
	}
	if len(wouldAdd) == 0 {
		fmt.Fprintln(out, "dry run: no new agents to add")
		return wouldAdd, nil
	}
	fmt.Fprintf(out, "dry run: %d agent(s) would be added; nothing written\n", len(wouldAdd))
	return wouldAdd, nil
}

func runProbe(ctx commandContext) int {
	flags := flag.NewFlagSet("probe", flag.ContinueOnError)
	configFlag := flags.String("config", "", configFlagUsage)
	assumeYes := flags.Bool("yes", false, "add every detected agent without prompting")
	dryRun := flags.Bool("dry-run", false, "report detected agents without writing")
	if code, done := parseFlags(flags, ctx); done {
		return code
	}

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return exitError
	}
	configPath, err := config.Resolve(*configFlag)
	if err != nil {
		fmt.Fprintf(ctx.stderr, "sm: %v\n", err)
		return exitError
	}
	if exists, err := config.Exists(configPath); err == nil && !exists {
		if hint := migrateHint(configPath); hint != "" {
			fmt.Fprintf(ctx.stderr, "sm: probe refused: %s\n", hint)
			return exitError
		}
	}

	stdin := bufio.NewReader(os.Stdin)
	confirm := func(candidate probe.Found) bool {
		fmt.Fprintf(ctx.stdout, "add %s (%s)? [y/N] ", candidate.Name, candidate.Dir)
		// EOF or a read error means no answer, which is the safe default of "no".
		answer, readErr := stdin.ReadString('\n')
		if readErr != nil && answer == "" {
			return false
		}
		return isYes(answer)
	}
	if *assumeYes {
		confirm = func(probe.Found) bool { return true }
	}
	if *dryRun {
		if _, err := doProbeDryRun(configPath, home, lookPathFound, ctx.stdout); err != nil {
			fmt.Fprintf(ctx.stderr, "sm: probe failed: %v\n", err)
			return exitError
		}
		return exitOK
	}

	if _, err := doProbe(configPath, home, lookPathFound, confirm, ctx.stdout); err != nil {
		fmt.Fprintf(ctx.stderr, "sm: probe failed: %v\n", err)
		return exitError
	}
	return exitOK
}

func lookPathFound(binary string) bool {
	_, err := exec.LookPath(binary)
	return err == nil
}

func isYes(answer string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(answer))
	return trimmed == "y" || trimmed == "yes"
}
