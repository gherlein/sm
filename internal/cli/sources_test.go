package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSourcesConfig writes config.json with one claude-code dest and
// "sources" listing the default store followed by the given folders.
func writeSourcesConfig(t *testing.T, environment testEnv, agentDir string, extraSources ...string) {
	t.Helper()
	sources := append([]string{environment.storeDir}, extraSources...)
	writeFile(t, environment.configPath, configJSON(map[string]string{"claude-code": agentDir}, sources, nil))
}

func TestSources_SyncLinksFromAllSources(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, extra, "beta")
	writeSourcesConfig(t, environment, agentDir, extra)

	mustRun(t, "sync")
	assertLink(t, filepath.Join(agentDir, "alpha"), filepath.Join(environment.storeDir, "alpha"))
	assertLink(t, filepath.Join(agentDir, "beta"), filepath.Join(extra, "beta"))
}

func TestSources_DuplicateRefusesAndChangesNothing(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkills(t, environment.storeDir, "alpha", "gamma")
	addSkill(t, extra, "alpha")
	writeSourcesConfig(t, environment, agentDir, extra)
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

// Listed sources replace the defaults entirely.
func TestSources_ListedSourcesReplaceDefaults(t *testing.T) {
	environment := newEnv(t)
	only := filepath.Join(environment.root, "only")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, filepath.Join(environment.dataHome, "skills"), "beta")
	addSkill(t, only, "delta")
	writeFile(t, environment.configPath, configJSON(map[string]string{"claude-code": agentDir}, []string{only}, nil))

	mustRun(t, "sync")
	assertNames(t, agentDir, "delta")
}

// Without "sources" a config reads ~/skills and the old
// $XDG_DATA_HOME/skills, so skills installed by older tools are still found.
func TestSources_DefaultsReadNewAndLegacyStore(t *testing.T) {
	environment := newEnv(t)
	legacy := filepath.Join(environment.dataHome, "skills")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, legacy, "beta")
	writeAgents(t, environment, map[string]string{"claude-code": agentDir})

	mustRun(t, "sync")
	assertLink(t, filepath.Join(agentDir, "alpha"), filepath.Join(environment.storeDir, "alpha"))
	assertLink(t, filepath.Join(agentDir, "beta"), filepath.Join(legacy, "beta"))
}

// A default source that does not exist is skipped; when none exists sync
// refuses and changes nothing, and status says so.
func TestSources_MissingDefaultsAreSkipped(t *testing.T) {
	environment := newEnv(t)
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, filepath.Join(environment.dataHome, "skills"), "beta")
	writeAgents(t, environment, map[string]string{"claude-code": agentDir})
	mustRun(t, "sync")
	assertNames(t, agentDir, "beta")

	other := newEnv(t)
	otherDir := filepath.Join(other.home, ".claude", "skills")
	writeAgents(t, other, map[string]string{"claude-code": otherDir})
	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "no source folder exists") || !strings.Contains(r.stderr, other.storeDir) {
		t.Fatalf("expected an error that no source folder exists\n%s", r)
	}
	assertAbsent(t, otherDir)
	assertAbsent(t, other.statePath)
	r = mustRun(t, "status")
	if !strings.Contains(r.stderr, "no source folder exists") || !strings.Contains(r.stdout, "source: none") {
		t.Fatalf("status should report that no source folder exists\n%s", r)
	}
}

func TestSources_EnvSelectsDefault(t *testing.T) {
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

func TestSources_EnvTildeExpands(t *testing.T) {
	environment := newEnv(t)
	envStore := filepath.Join(environment.home, "my-skills")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, envStore, "epsilon")
	writeAgents(t, environment, map[string]string{"claude-code": agentDir})
	t.Setenv(defaultStoreEnv, "~/my-skills")

	mustRun(t, "sync")
	assertLink(t, filepath.Join(agentDir, "epsilon"), filepath.Join(envStore, "epsilon"))
}

func TestSources_EmptyEnvIsError(t *testing.T) {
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

func TestSources_MissingListedSourceIsErrorNoChange(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, extra, "beta")
	writeSourcesConfig(t, environment, agentDir, extra)
	mustRun(t, "sync")
	stateBefore := readStateBytes(t, environment)

	if err := os.RemoveAll(extra); err != nil {
		t.Fatal(err)
	}
	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, extra) {
		t.Fatalf("stderr must name the missing source\n%s", r)
	}
	if string(readStateBytes(t, environment)) != string(stateBefore) {
		t.Fatal("state file changed after a failed sync")
	}
	assertNames(t, agentDir, "alpha", "beta")
}

// A source listed twice (directly or through a symlink) is read once.
func TestSources_SymlinkToSameFolderIsUsedOnce(t *testing.T) {
	environment := newEnv(t)
	alias := filepath.Join(environment.root, "alias")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	if err := os.Symlink(environment.storeDir, alias); err != nil {
		t.Fatal(err)
	}
	writeSourcesConfig(t, environment, agentDir, alias, environment.storeDir+"/")

	r := run("sync")
	expectCode(t, r, exitOK)
	if r.stdout != "sync: claude-code +1 -0\n" {
		t.Fatalf("summary mismatch\n%s", r)
	}
	r = run("status")
	expectCode(t, r, exitOK)
	if count := strings.Count(r.stdout, "source: "); count != 1 {
		t.Fatalf("status lists %d sources, want the one folder once\n%s", count, r)
	}
}

func TestSources_NestedSourceIsOverlapError(t *testing.T) {
	environment := newEnv(t)
	nested := filepath.Join(environment.storeDir, "nested")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	addSkill(t, nested, "beta")
	writeSourcesConfig(t, environment, agentDir, nested)

	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "overlap") {
		t.Fatalf("expected an overlap error\n%s", r)
	}
}

func TestSources_SkillMovesBetweenSourcesIsRepointed(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkill(t, environment.storeDir, "alpha")
	mkdir(t, extra)
	writeSourcesConfig(t, environment, agentDir, extra)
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

func TestSources_StatusPrintsEachSourceInOrder(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	addSkills(t, environment.storeDir, "alpha", "gamma")
	addSkill(t, extra, "beta")
	writeSourcesConfig(t, environment, agentDir, extra)
	mustRun(t, "sync")

	r := mustRun(t, "status")
	firstLine := fmt.Sprintf("source: 2 skills (%s)", environment.storeDir)
	secondLine := fmt.Sprintf("source: 1 skills (%s)", extra)
	firstAt := strings.Index(r.stdout, firstLine)
	secondAt := strings.Index(r.stdout, secondLine)
	if firstAt < 0 || secondAt < 0 || firstAt > secondAt {
		t.Fatalf("expected the sources in config order\n%s", r)
	}
	_, perAgent := parseStatus(t, r.stdout)
	if counts := perAgent["claude-code"]; counts.owned != 3 || counts.missing != 0 {
		t.Fatalf("got counts %+v\n%s", counts, r)
	}
}

func TestSources_DestOverlapsSourceIsError(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.home, ".claude")
	agentDir := filepath.Join(extra, "skills")
	addSkill(t, environment.storeDir, "alpha")
	mkdir(t, extra)
	writeSourcesConfig(t, environment, agentDir, extra)

	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "overlaps the source") {
		t.Fatalf("expected a dest/source overlap error\n%s", r)
	}
}

func TestSources_EmptyGuardCountsAllSources(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	agentDir := filepath.Join(environment.home, ".claude", "skills")
	mkdir(t, environment.storeDir)
	addSkill(t, extra, "beta")
	writeSourcesConfig(t, environment, agentDir, extra)
	mustRun(t, "sync")

	if err := os.RemoveAll(filepath.Join(extra, "beta")); err != nil {
		t.Fatal(err)
	}
	r := run("sync")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "sources ") || !strings.Contains(r.stderr, "--allow-empty") {
		t.Fatalf("expected the empty-sources refusal naming every source\n%s", r)
	}
}

// "skills" places only the listed skills; shrinking the list removes the
// others, and a listed skill that is not in the sources changes nothing.
func TestSources_SkillsListSelectsSubset(t *testing.T) {
	environment := newEnv(t)
	target := filepath.Join(environment.root, "run")
	addSkills(t, environment.storeDir, "alpha", "beta", "gamma")
	profile := filepath.Join(environment.configHome, "skills-mapper", "review.json")
	writeFile(t, profile, configJSON(map[string]string{"run": target}, nil, []string{"alpha", "beta"}))

	mustRun(t, "sync", "--config", "review")
	assertAgentLinks(t, target, environment.storeDir, "alpha", "beta")

	writeFile(t, profile, configJSON(map[string]string{"run": target}, nil, []string{"alpha"}))
	r := mustRun(t, "sync", "--config", "review")
	if !strings.Contains(r.stdout, "run +0 -1") {
		t.Fatalf("summary mismatch\n%s", r)
	}
	assertAgentLinks(t, target, environment.storeDir, "alpha")

	writeFile(t, profile, configJSON(map[string]string{"run": target}, nil, []string{"alpha", "nope"}))
	before := snapshot(t, environment.root)
	r = run("sync", "--config", "review")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "unknown skills: nope") {
		t.Fatalf("expected the unknown skill named\n%s", r)
	}
	assertSnapshotsEqual(t, before, snapshot(t, environment.root))
}

// --config takes a name (a file in the config dir) or a path.
func TestSources_ConfigFlagNameAndPath(t *testing.T) {
	environment := newEnv(t)
	addSkill(t, environment.storeDir, "alpha")
	byName := filepath.Join(environment.root, "by-name")
	byPath := filepath.Join(environment.root, "by-path")
	writeFile(t, filepath.Join(environment.configHome, "skills-mapper", "named.json"), configJSON(map[string]string{"a": byName}, nil, nil))
	elsewhere := filepath.Join(environment.root, "elsewhere", "profile.json")
	writeFile(t, elsewhere, configJSON(map[string]string{"b": byPath}, nil, nil))

	mustRun(t, "sync", "--config", "named")
	mustRun(t, "sync", "--config", elsewhere)
	assertAgentLinks(t, byName, environment.storeDir, "alpha")
	assertAgentLinks(t, byPath, environment.storeDir, "alpha")
	assertAbsent(t, environment.configPath)

	r := run("sync", "--config", ".hidden")
	expectCode(t, r, exitError)
}

// An empty "sources" or "skills" list is a mistake, not a no-op.
func TestSources_EmptyListsAreErrors(t *testing.T) {
	environment := newEnv(t)
	addSkill(t, environment.storeDir, "alpha")
	for label, content := range map[string]string{
		"sources": `{"sources": [], "dests": [{"dir": "~/run"}]}`,
		"skills":  `{"dests": [{"dir": "~/run"}], "skills": []}`,
	} {
		writeFile(t, environment.configPath, content)
		r := run("sync")
		expectCode(t, r, exitError)
		if !strings.Contains(r.stderr, `"`+label+`" is empty`) {
			t.Fatalf("%s: expected an empty-list error\n%s", label, r)
		}
		assertAbsent(t, filepath.Join(environment.home, "run"))
	}
}
