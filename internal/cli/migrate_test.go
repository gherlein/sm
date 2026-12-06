package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// legacySetup is an earlier release's layout: agents.toml, a profile, the
// old store under XDG_DATA_HOME and the old state.json, with real links in
// the agent directory that the old state records.
type legacySetup struct {
	environment testEnv
	oldStore    string
	team        string
	claudeDir   string
	runDir      string
	boxDir      string
	legacyState string
	agentsToml  string
}

func newLegacySetup(t *testing.T, withStoreTable bool) legacySetup {
	t.Helper()
	environment := newEnv(t)
	setup := legacySetup{
		environment: environment,
		oldStore:    filepath.Join(environment.dataHome, "skills"),
		team:        filepath.Join(environment.root, "team"),
		claudeDir:   filepath.Join(environment.home, ".claude", "skills"),
		runDir:      filepath.Join(environment.root, "run"),
		boxDir:      filepath.Join(environment.home, ".box", "skills"),
		legacyState: filepath.Join(environment.dataHome, "skills-mapper", "state.json"),
		agentsToml:  filepath.Join(environment.configHome, "skills-mapper", "agents.toml"),
	}
	addSkills(t, setup.oldStore, "alpha", "beta")
	addSkill(t, setup.team, "gamma")
	toml := "[agents]\nclaude-code = \"~/.claude/skills\"\nbox = \"~/.box/skills\"\n"
	if withStoreTable {
		toml = fmt.Sprintf("[store]\nteam = %q\n", setup.team) + toml
	}
	writeFile(t, setup.agentsToml, toml)
	writeFile(t, filepath.Join(environment.configHome, "skills-mapper", "profiles", "review.toml"), "skills = [\"alpha\", \"alpha\"]\n")

	links := map[string]string{"alpha": filepath.Join(setup.oldStore, "alpha"), "beta": filepath.Join(setup.oldStore, "beta")}
	for name, target := range links {
		mkdir(t, setup.claudeDir)
		if err := os.Symlink(target, filepath.Join(setup.claudeDir, name)); err != nil {
			t.Fatal(err)
		}
	}
	mkdir(t, setup.runDir)
	if err := os.Symlink(links["alpha"], filepath.Join(setup.runDir, "alpha")); err != nil {
		t.Fatal(err)
	}
	old := map[string]any{
		"version": 1,
		"targets": map[string]any{
			setup.claudeDir: map[string]any{"links": links},
			setup.boxDir:    map[string]any{"links": map[string]string{}, "copies": map[string]string{"alpha": links["alpha"]}},
			setup.runDir:    map[string]any{"links": map[string]string{"alpha": links["alpha"]}, "mapped": true},
		},
		"updated_at": "2026-12-01T00:00:00Z",
	}
	content, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, setup.legacyState, string(content))
	return setup
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(content, &decoded); err != nil {
		t.Fatalf("decode %s: %v\n%s", path, err, content)
	}
	return decoded
}

// Every command that needs the default config points at 'sm migrate' while
// only agents.toml exists, and init and probe refuse rather than starting an
// empty config that would orphan the old links.
func TestMigrate_CommandsPointAtMigrate(t *testing.T) {
	setup := newLegacySetup(t, true)
	before := snapshot(t, setup.environment.root)
	for _, args := range [][]string{{"sync"}, {"status"}, {"clean"}, {"init"}, {"probe", "--yes"}} {
		r := run(args...)
		expectCode(t, r, exitError)
		if !strings.Contains(r.stderr, "run 'sm migrate'") {
			t.Fatalf("%v: expected a pointer to sm migrate\n%s", args, r)
		}
	}
	assertSnapshotsEqual(t, before, snapshot(t, setup.environment.root))
}

func TestMigrate_DryRunWritesNothing(t *testing.T) {
	setup := newLegacySetup(t, true)
	before := snapshot(t, setup.environment.root)
	r := mustRun(t, "migrate", "--dry-run")
	for _, want := range []string{"would write " + setup.environment.configPath, "would create store folder " + setup.environment.storeDir, "dry run: nothing written"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("dry run output lacks %q\n%s", want, r)
		}
	}
	assertSnapshotsEqual(t, before, snapshot(t, setup.environment.root))
}

// A full migration keeps ownership of every existing link and copy, turns an
// sm map folder and a profile into configs of their own, and leaves the old
// files in place.
func TestMigrate_ConvertsConfigProfilesAndLedger(t *testing.T) {
	setup := newLegacySetup(t, true)
	environment := setup.environment
	r := mustRun(t, "migrate")
	if !strings.Contains(r.stdout, "left in place") {
		t.Fatalf("output should say the old files were left\n%s", r)
	}

	cfg := readJSON(t, environment.configPath)
	sources := fmt.Sprint(cfg["sources"])
	if sources != fmt.Sprint([]any{"~/skills", setup.oldStore, setup.team}) {
		t.Fatalf("sources = %s", sources)
	}
	dests := fmt.Sprint(cfg["dests"])
	if dests != fmt.Sprint([]any{
		map[string]any{"name": "box", "dir": "~/.box/skills", "copy": true},
		map[string]any{"name": "claude-code", "dir": "~/.claude/skills"},
	}) {
		t.Fatalf("dests = %s", dests)
	}
	assertRealDir(t, environment.storeDir)

	mapConfig := readJSON(t, filepath.Join(environment.configHome, "skills-mapper", "map-run.json"))
	if fmt.Sprint(mapConfig["skills"]) != "[alpha]" || !strings.Contains(fmt.Sprint(mapConfig["dests"]), setup.runDir) {
		t.Fatalf("map config = %v", mapConfig)
	}
	review := readJSON(t, filepath.Join(environment.configHome, "skills-mapper", "review.json"))
	if fmt.Sprint(review["skills"]) != "[alpha]" || fmt.Sprint(review["dests"]) != "[]" {
		t.Fatalf("profile config = %v", review)
	}

	for _, path := range []string{setup.agentsToml, setup.legacyState} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("old file removed: %v", err)
		}
	}

	status := mustRun(t, "status")
	_, perAgent := parseStatus(t, status.stdout)
	if perAgent["claude-code"] != (statusCounts{owned: 2, missing: 1}) {
		t.Fatalf("claude-code ownership not carried over: %+v\n%s", perAgent["claude-code"], status)
	}
	r = mustRun(t, "sync")
	if !strings.Contains(r.stdout, "claude-code +1 -0") {
		t.Fatalf("sync should only add gamma for claude-code\n%s", r)
	}
	assertLink(t, filepath.Join(setup.claudeDir, "alpha"), filepath.Join(setup.oldStore, "alpha"))

	r = mustRun(t, "sync", "--config", "map-run")
	if r.stdout != "sync: run +0 -0\n" {
		t.Fatalf("map folder should already be in sync\n%s", r)
	}
	mustRun(t, "clean", "--config", "map-run")
	assertAbsent(t, filepath.Join(setup.runDir, "alpha"))

	r = run("migrate")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "already exists") {
		t.Fatalf("a second migrate must refuse\n%s", r)
	}
}

// With no [store] table and no SM_DEFAULT_STORE_DIR the new defaults already
// read the old store, so "sources" is left out and no folder is created.
func TestMigrate_PlainSetupKeepsDefaultSources(t *testing.T) {
	setup := newLegacySetup(t, false)
	mustRun(t, "migrate")
	cfg := readJSON(t, setup.environment.configPath)
	if _, present := cfg["sources"]; present {
		t.Fatalf("sources should be left to the defaults: %v", cfg)
	}
	assertAbsent(t, setup.environment.storeDir)
	_, perAgent := parseStatus(t, mustRun(t, "status").stdout)
	if perAgent["claude-code"] != (statusCounts{owned: 2}) {
		t.Fatalf("counts = %+v", perAgent["claude-code"])
	}
}

func TestMigrate_NothingToMigrate(t *testing.T) {
	newEnv(t)
	r := run("migrate")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "no ") || !strings.Contains(r.stderr, "agents.toml to migrate") {
		t.Fatalf("expected 'nothing to migrate'\n%s", r)
	}
}

// Cases found in a real 0.3 state file: an agent directory that was also
// marked mapped (someone ran sm map into it), and a mapped folder deleted
// long ago. The agent's records stay with config.json so its links remain
// owned; the dead folder's record is dropped instead of becoming a config.
func TestMigrate_MappedAgentDirAndDeletedMapFolder(t *testing.T) {
	environment := newEnv(t)
	oldStore := filepath.Join(environment.dataHome, "skills")
	claudeDir := filepath.Join(environment.home, ".claude", "skills")
	gone := filepath.Join(environment.root, "gone", "claude", "skills")
	addSkills(t, oldStore, "alpha", "beta")
	writeFile(t, filepath.Join(environment.configHome, "skills-mapper", "agents.toml"), "[agents]\nclaude-code = \"~/.claude/skills\"\n")
	mkdir(t, claudeDir)
	links := map[string]string{}
	for _, name := range []string{"alpha", "beta"} {
		links[name] = filepath.Join(oldStore, name)
		if err := os.Symlink(links[name], filepath.Join(claudeDir, name)); err != nil {
			t.Fatal(err)
		}
	}
	old := map[string]any{
		"version": 1,
		"targets": map[string]any{
			claudeDir: map[string]any{"links": links, "mapped": true},
			gone:      map[string]any{"links": map[string]string{"alpha": links["alpha"]}, "mapped": true},
		},
	}
	content, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(environment.dataHome, "skills-mapper", "state.json"), string(content))

	r := mustRun(t, "migrate")
	if !strings.Contains(r.stdout, "dropped the record of sm map folder "+gone+": the folder no longer exists") {
		t.Fatalf("the deleted map folder should be dropped with a note\n%s", r)
	}
	entries, err := filepath.Glob(filepath.Join(environment.configHome, "skills-mapper", "map-*.json"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("no map config should be written, got %v (%v)", entries, err)
	}
	_, perAgent := parseStatus(t, mustRun(t, "status").stdout)
	if perAgent["claude-code"] != (statusCounts{owned: 2}) {
		t.Fatalf("the agent's links must stay owned: %+v", perAgent["claude-code"])
	}
	if r := mustRun(t, "sync"); r.stdout != "sync: claude-code +0 -0\n" {
		t.Fatalf("first sync after migrating must change nothing\n%s", r)
	}
}

// With SM_DEFAULT_STORE_DIR set, 0.3 read that store plus every [store]
// entry and nothing else; a [store] entry naming the same folder is listed
// once.
func TestMigrate_EnvStoreAndSameStoreEntryListedOnce(t *testing.T) {
	environment := newEnv(t)
	envStore := filepath.Join(environment.root, "bare-skills")
	addSkill(t, envStore, "alpha")
	t.Setenv(defaultStoreEnv, envStore)
	writeFile(t, filepath.Join(environment.configHome, "skills-mapper", "agents.toml"),
		fmt.Sprintf("[store]\npersonal = %q\n[agents]\nclaude-code = \"~/.claude/skills\"\n", envStore))
	mustRun(t, "migrate")
	cfg := readJSON(t, environment.configPath)
	if got := fmt.Sprint(cfg["sources"]); got != fmt.Sprint([]any{envStore}) {
		t.Fatalf("sources = %s, want only %s", got, envStore)
	}
	assertAbsent(t, environment.storeDir)
}
