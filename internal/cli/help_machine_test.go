package cli_test

import (
	"fmt"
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
		"mirror one skills store into every AI agent's skills folder",
		"everyday", "setup", "subsets", "cleanup",
		"quick start", "sm sync --dry-run",
		"on this machine", environment.storeDir, environment.configPath, environment.statePath,
		"exit status: 0 ok, 1 error, 2 usage, 3 install-skill refused")
}

func TestHelp_LiveSectionShowsStoresAndAgents(t *testing.T) {
	environment := newEnv(t)
	extra := filepath.Join(environment.root, "team")
	addSkills(t, environment.storeDir, "alpha", "beta")
	addSkill(t, extra, "gamma")
	writeFile(t, environment.configPath, fmt.Sprintf("[store]\nteam = %q\n[agents]\nclaude-code = %q\ncopilot = %q\n",
		extra, filepath.Join(environment.home, ".claude", "skills"), filepath.Join(environment.home, ".copilot", "skills")))

	r := run("-h")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout,
		environment.storeDir+"  (2 skills; set SM_DEFAULT_STORE_DIR to move it)",
		extra+"  (1 skills)",
		"(2 agents: claude-code, copilot)")
}

func TestHelp_EnvStoreShown(t *testing.T) {
	environment := newEnv(t)
	envStore := filepath.Join(environment.root, "envstore")
	addSkill(t, envStore, "alpha")
	t.Setenv(defaultStoreEnv, envStore)

	r := run("--help")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout, envStore+"  (1 skills; set by SM_DEFAULT_STORE_DIR)")
}

func TestHelp_BrokenEnvDoesNotFailHelp(t *testing.T) {
	newEnv(t)
	t.Setenv(defaultStoreEnv, "")
	r := run("help")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout, "default store   error: SM_DEFAULT_STORE_DIR is set but empty")
}

func TestHelp_MissingConfigAndStore(t *testing.T) {
	newEnv(t)
	r := run("-h")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout,
		"(does not exist yet; set SM_DEFAULT_STORE_DIR to move it)",
		"(not found; run 'sm probe' or 'sm init')",
		"extra stores    none (add a [store] table to agents.toml)")
}

func TestHelp_BrokenConfigDoesNotFailHelp(t *testing.T) {
	environment := newEnv(t)
	writeFile(t, environment.configPath, "[agent]\nx = \"/abs\"\n")
	r := run("-h")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout, "error: load ", "unknown key(s) agent")
}

func TestHelp_ChangesNothing(t *testing.T) {
	environment := newEnv(t)
	addSkill(t, environment.storeDir, "alpha")
	before := snapshot(t, environment.root)
	run()
	run("-h")
	assertSnapshotsEqual(t, before, snapshot(t, environment.root))
}

// An extra store that is the default store's folder is labeled as such, so the
// help screen matches what sync reads: that folder once.
func TestHelp_ExtraStoreSameAsDefaultIsLabeled(t *testing.T) {
	environment := newEnv(t)
	addSkill(t, environment.storeDir, "alpha")
	writeStoreConfig(t, environment, filepath.Join(environment.home, ".claude", "skills"), environment.storeDir)
	r := run("-h")
	expectCode(t, r, exitOK)
	assertContainsAll(t, r.stdout, "(same folder as the default store; read once)")
}
