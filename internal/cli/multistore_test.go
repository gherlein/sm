package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeStoreConfig writes agents.toml with one claude-code agent and the
// given extra stores under [store], labelled store1, store2, ...
func writeStoreConfig(t *testing.T, environment testEnv, agentDir string, extraStores ...string) {
	t.Helper()
	var builder strings.Builder
	builder.WriteString("[store]\n")
	for index, extra := range extraStores {
		builder.WriteString(fmt.Sprintf("store%d = %q\n", index+1, extra))
	}
	builder.WriteString(fmt.Sprintf("\n[agents]\nclaude-code = %q\n", agentDir))
	writeFile(t, environment.configPath, builder.String())
}

func TestMultiStore_SyncLinksFromAllStores(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, extra, "beta")
	writeStoreConfig(t, environment, agentDir, extra)

	mustRun(t, "sync")
	assertLink(t, filepath.Join(agentDir, "alpha"), filepath.Join(environment.storeDir, "alpha"))
	assertLink(t, filepath.Join(agentDir, "beta"), filepath.Join(extra, "beta"))
}

func TestMultiStore_DuplicateRefusesAndChangesNothing(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkills(t, environment.storeDir, "alpha", "gamma")
	addSkill(t, extra, "alpha")
	writeStoreConfig(t, environment, agentDir, extra)
	mkdir(t, agentDir)
	before := snapshot(t, environment.root)

	r := run("sync")
	expectCode(t, r, exitError)
	for _, want := range []string{filepath.Join(environment.storeDir, "alpha"), filepath.Join(extra, "alpha")} {
		if !strings.Contains(r.stderr, want) {
			t.Fatalf("stderr must name %q\n%s", want, r)
		}
	}
	assertSnapshotsEqual(t, before, snapshot(t, environment.root))
}

func TestMultiStore_StoreFlagIgnoresExtras(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	only := filepath.Join(environment.root, "only")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, extra, "beta")
	addSkill(t, only, "delta")
	writeStoreConfig(t, environment, agentDir, extra)

	mustRun(t, "sync", "--store", only)
	assertNames(t, agentDir, "delta")
}

func TestMultiStore_EnvSelectsDefault(t *testing.T) {
	environment := newEnv(t)
	envStore := filepath.Join(environment.root, "envstore")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, envStore, "epsilon")
	writeAgents(t, environment, map[string]string{"claude-code": agentDir})
	t.Setenv(defaultStoreEnv, envStore)

	mustRun(t, "sync")
	assertNames(t, agentDir, "epsilon")
	assertLink(t, filepath.Join(agentDir, "epsilon"), filepath.Join(envStore, "epsilon"))
}

func TestMultiStore_EnvTildeExpands(t *testing.T) {
	environment := newEnv(t)
	envStore := filepath.Join(environment.home, "my-skills")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, envStore, "epsilon")
	writeAgents(t, environment, map[string]string{"claude-code": agentDir})
	t.Setenv(defaultStoreEnv, "~/my-skills")

	mustRun(t, "sync")
	assertLink(t, filepath.Join(agentDir, "epsilon"), filepath.Join(envStore, "epsilon"))
}

func TestMultiStore_EnvPlusExtras(t *testing.T) {
	environment := newEnv(t)
	envStore := filepath.Join(environment.root, "envstore")
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, envStore, "epsilon")
	addSkill(t, extra, "beta")
	writeStoreConfig(t, environment, agentDir, extra)
	t.Setenv(defaultStoreEnv, envStore)

	mustRun(t, "sync")
	assertNames(t, agentDir, "beta", "epsilon")
}

func TestMultiStore_StoreFlagBeatsEnv(t *testing.T) {
	environment := newEnv(t)
	envStore := filepath.Join(environment.root, "envstore")
	only := filepath.Join(environment.root, "only")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, envStore, "epsilon")
	addSkill(t, only, "delta")
	writeAgents(t, environment, map[string]string{"claude-code": agentDir})
	t.Setenv(defaultStoreEnv, envStore)

	mustRun(t, "sync", "--store", only)
	assertNames(t, agentDir, "delta")
}

func TestMultiStore_EmptyEnvIsError(t *testing.T) {
	environment := newEnv(t)
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	writeAgents(t, environment, map[string]string{"claude-code": agentDir})
	t.Setenv(defaultStoreEnv, "")

	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, defaultStoreEnv) {
		t.Fatalf("stderr must name %s\n%s", defaultStoreEnv, r)
	}
	assertAbsent(t, agentDir)
}

func TestMultiStore_MissingExtraIsErrorNoChange(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, extra, "beta")
	writeStoreConfig(t, environment, agentDir, extra)
	mustRun(t, "sync")
	stateBefore := readStateBytes(t, environment)

	if err := os.RemoveAll(extra); err != nil {
		t.Fatal(err)
	}
	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, extra) {
		t.Fatalf("stderr must name the missing store\n%s", r)
	}
	if string(readStateBytes(t, environment)) != string(stateBefore) {
		t.Fatal("state file changed after a failed sync")
	}
	assertNames(t, agentDir, "alpha", "beta")
}

// A [store] entry naming the default store (directly or through a symlink) is
// the same folder, so it is read once rather than refused.
func TestMultiStore_ExtraSymlinkToDefaultIsUsedOnce(t *testing.T) {
	environment := newEnv(t)
	alias := filepath.Join(environment.root, "alias")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	if err := os.Symlink(environment.storeDir, alias); err != nil {
		t.Fatal(err)
	}
	writeStoreConfig(t, environment, agentDir, alias)

	r := run("sync")
	expectCode(t, r, exitOK)
	if r.stdout != "sync: claude-code +1 -0\n" {
		t.Fatalf("summary mismatch\n%s", r)
	}
	assertNames(t, agentDir, "alpha")
}

func TestMultiStore_ExtraSameAsDefaultIsUsedOnce(t *testing.T) {
	environment := newEnv(t)
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	writeStoreConfig(t, environment, agentDir, environment.storeDir)

	r := run("sync")
	expectCode(t, r, exitOK)
	if strings.Contains(r.stderr, "overlap") || strings.Contains(r.stderr, "more than one store") {
		t.Fatalf("same folder listed twice must not be an error\n%s", r)
	}
	assertNames(t, agentDir, "alpha")

	r = run("status")
	expectCode(t, r, exitOK)
	if count := strings.Count(r.stdout, "store: "); count != 1 {
		t.Fatalf("status lists %d stores, want the one folder once\n%s", count, r)
	}
}

func TestMultiStore_TwoExtrasSameFolderAreUsedOnce(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, extra, "beta")
	writeStoreConfig(t, environment, agentDir, extra, extra+"/")

	r := run("sync")
	expectCode(t, r, exitOK)
	assertNames(t, agentDir, "alpha", "beta")
}

func TestMultiStore_NestedExtraIsOverlapError(t *testing.T) {
	environment := newEnv(t)
	nested := filepath.Join(environment.storeDir, "nested")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, nested, "beta")
	writeStoreConfig(t, environment, agentDir, nested)

	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "overlap") {
		t.Fatalf("expected an overlap error\n%s", r)
	}
}

func TestMultiStore_SkillMovesBetweenStoresIsRepointed(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	mkdir(t, extra)
	writeStoreConfig(t, environment, agentDir, extra)
	mustRun(t, "sync")

	if err := os.Rename(filepath.Join(environment.storeDir, "alpha"), filepath.Join(extra, "alpha")); err != nil {
		t.Fatal(err)
	}
	r := mustRun(t, "sync")
	if !strings.Contains(r.stdout, "~1") {
		t.Fatalf("expected a repoint in the summary\n%s", r)
	}
	assertLink(t, filepath.Join(agentDir, "alpha"), filepath.Join(extra, "alpha"))
}

func TestMultiStore_StatusPrintsEachStore(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkills(t, environment.storeDir, "alpha", "gamma")
	addSkill(t, extra, "beta")
	writeStoreConfig(t, environment, agentDir, extra)
	mustRun(t, "sync")

	r := mustRun(t, "status")
	defaultLine := fmt.Sprintf("store: 2 skills (%s)", environment.storeDir)
	extraLine := fmt.Sprintf("store: 1 skills (%s)", extra)
	defaultAt := strings.Index(r.stdout, defaultLine)
	extraAt := strings.Index(r.stdout, extraLine)
	if defaultAt < 0 || extraAt < 0 || defaultAt > extraAt {
		t.Fatalf("expected the default store line then the extra store line\n%s", r)
	}
	_, perAgent := parseStatus(t, r.stdout)
	if counts := perAgent["claude-code"]; counts.owned != 3 || counts.missing != 0 {
		t.Fatalf("got counts %+v\n%s", counts, r)
	}
}

func TestMultiStore_StatusStoreFlagShowsOnlyThatStore(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	only := filepath.Join(environment.root, "only")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, extra, "beta")
	addSkill(t, only, "delta")
	writeStoreConfig(t, environment, agentDir, extra)

	r := mustRun(t, "status", "--store", only)
	if strings.Count(r.stdout, "store: ") != 1 || !strings.Contains(r.stdout, only) {
		t.Fatalf("expected exactly one store line for %s\n%s", only, r)
	}
}

func TestMultiStore_MapSelectsFromExtra(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	target := filepath.Join(environment.root, "run")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, extra, "beta")
	writeStoreConfig(t, environment, agentDir, extra)

	mustRun(t, "map", target, "alpha", "beta")
	assertLink(t, filepath.Join(target, "alpha"), filepath.Join(environment.storeDir, "alpha"))
	assertLink(t, filepath.Join(target, "beta"), filepath.Join(extra, "beta"))
}

func TestMultiStore_MapWithoutConfigUsesDefault(t *testing.T) {
	environment := newEnv(t)
	target := filepath.Join(environment.root, "run")
	addSkill(t, environment.storeDir, "alpha")

	mustRun(t, "map", target, "alpha")
	assertLink(t, filepath.Join(target, "alpha"), filepath.Join(environment.storeDir, "alpha"))
}

func TestMultiStore_MapStoreFlagIgnoresExtras(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	only := filepath.Join(environment.root, "only")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	target := filepath.Join(environment.root, "run")
	addSkill(t, extra, "beta")
	addSkill(t, only, "delta")
	writeStoreConfig(t, environment, agentDir, extra)

	r := run("map", "--store", only, target, "beta")
	expectCode(t, r, exitError)
	mustRun(t, "map", "--store", only, target, "delta")
	assertNames(t, target, "delta")
}

func TestMultiStore_AgentOverlapsExtraIsError(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.home, ".claude")
	agentDir := filepath.Join(extra, "skills")
	addSkill(t, environment.storeDir, "alpha")
	mkdir(t, extra)
	writeStoreConfig(t, environment, agentDir, extra)

	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "overlaps the store") {
		t.Fatalf("expected an agent/store overlap error\n%s", r)
	}
}

func TestMultiStore_EmptyGuardCountsAllStores(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	mkdir(t, environment.storeDir)
	addSkill(t, extra, "beta")
	writeStoreConfig(t, environment, agentDir, extra)
	mustRun(t, "sync")

	if err := os.RemoveAll(filepath.Join(extra, "beta")); err != nil {
		t.Fatal(err)
	}
	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "stores ") || !strings.Contains(r.stderr, "--allow-empty") {
		t.Fatalf("expected the empty-stores refusal naming every store\n%s", r)
	}
}

func TestMultiStore_StoreFlagHelpSaysOnly(t *testing.T) {
	newEnv(t)
	for _, verb := range []string{"sync", "status", "map"} {
		r := run(verb, "--help")
		if !strings.Contains(r.stdout+r.stderr, "use only this skills store") || !strings.Contains(r.stdout+r.stderr, defaultStoreEnv) {
			t.Fatalf("%s --help must say --store reads only DIR\n%s", verb, r)
		}
	}
}

func TestMultiStore_MapIgnoresBrokenAgentEntry(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	target := filepath.Join(environment.root, "run")
	addSkill(t, extra, "beta")
	mkdir(t, environment.storeDir)
	t.Setenv("SM_TEST_UNSET_WORKSPACE", "")
	writeFile(t, environment.configPath, fmt.Sprintf("[store]\nteam = %q\n[agents]\nfoo = \"$SM_TEST_UNSET_WORKSPACE/skills\"\n", extra))

	mustRun(t, "map", target, "beta")
	assertLink(t, filepath.Join(target, "beta"), filepath.Join(extra, "beta"))
}
