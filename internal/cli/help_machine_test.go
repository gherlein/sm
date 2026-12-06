package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func assertContainsAll(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("help lacks %q\n%s", want, text)
		}
	}
}

func TestHelp_NoArgsShowsFullHelp(t *testing.T) {
	environment := newEnv(t)
	r := run()
	expectCode(t, r, exitUsage)
	assertContainsAll(t, r.stderr,
		"place skills from source folders into every AI agent's skills folder",
		"everyday", "setup", "cleanup", "configs",
		"quick start", "sm sync --dry-run", "sm migrate",
		"on this machine", environment.storeDir, environment.configPath, filepath.Dir(environment.statePath),
		"exit status: 0 ok, 1 error, 2 usage, 3 install-skill refused")
}

func TestHelp_LiveSectionShowsSourcesAndDests(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	addSkills(t, environment.storeDir, "alpha", "beta")
	addSkill(t, extra, "gamma")
	writeFile(t, environment.configPath, configJSON(map[string]string{
		"claude-code": filepath.Join(environment.home, ".claude", "skills"),
		"copilot":     filepath.Join(environment.home, ".copilot", "skills"),
	}, []string{environment.storeDir, extra}, nil))

	r := run("-h")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout,
		environment.storeDir+"  (2 skills; where ms and install-skill write; set SM_DEFAULT_STORE_DIR to move it)",
		extra+"  (1 skills)",
		"(2 dests: claude-code, copilot)")
}

func TestHelp_EnvStoreShown(t *testing.T) {
	environment := newEnv(t)
	envStore := filepath.Join(environment.root, "envstore")
	addSkill(t, envStore, "alpha")
	t.Setenv(defaultStoreEnv, envStore)

	r := run("--help")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout, envStore+"  (1 skills; where ms and install-skill write; set by SM_DEFAULT_STORE_DIR)")
}

func TestHelp_BrokenEnvDoesNotFailHelp(t *testing.T) {
	newEnv(t)
	t.Setenv(defaultStoreEnv, "")
	r := run("help")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout, "default store   error: SM_DEFAULT_STORE_DIR is set but empty")
}

func TestHelp_MissingConfigAndStore(t *testing.T) {
	environment := newEnv(t)
	r := run("-h")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout,
		"(does not exist yet; where ms and install-skill write; set SM_DEFAULT_STORE_DIR to move it)",
		"(not found; run 'sm probe' or 'sm init')",
		environment.storeDir+"  (does not exist yet; default)",
		filepath.Join(environment.dataHome, "skills")+"  (does not exist yet; default)")
}

func TestHelp_MissingConfigWithLegacyPointsAtMigrate(t *testing.T) {
	environment := newEnv(t)
	writeFile(t, filepath.Join(environment.configHome, "skills-mapper", "agents.toml"), "[agents]\n")
	r := run("-h")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout, "(not found; run 'sm migrate' to convert agents.toml)")
}

func TestHelp_BrokenConfigDoesNotFailHelp(t *testing.T) {
	environment := newEnv(t)
	writeFile(t, environment.configPath, `{"dest": []}`)
	r := run("-h")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout, "error: load ", `unknown field "dest"`)
}

func TestHelp_ChangesNothing(t *testing.T) {
	environment := newEnv(t)
	addSkill(t, environment.storeDir, "alpha")
	before := snapshot(t, environment.root)
	run()
	run("-h")
	assertSnapshotsEqual(t, before, snapshot(t, environment.root))
}
