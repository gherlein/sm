package mscli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_HelpShowsPurposeExamplesAndLiveStore(t *testing.T) {
	dataHome := t.TempDir()
	isolateHome(t, dataHome)
	code, stdout, stderr := run("-h")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d stderr %q", code, stderr)
	}
	store := filepath.Join(dataHome, "skills")
	for _, want := range []string{
		"copy skills out of an agent's folder into the skills store",
		"never moves or deletes",
		"examples",
		"ms --dry-run -v ~/.claude",
		"writes to      " + store + "  (does not exist yet; where ms and install-skill write; set SM_DEFAULT_STORE_DIR to move it)",
		"then run 'sm sync'",
		"exit status: 0 ok, 1 error, 2 usage, 3 install-skill refused",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help lacks %q\n%s", want, stdout)
		}
	}
}

func TestRun_HelpWithBrokenEnvStillWorks(t *testing.T) {
	isolateHome(t, t.TempDir())
	t.Setenv("SM_DEFAULT_STORE_DIR", "relative")
	code, stdout, _ := run("--help")
	if code != 0 {
		t.Fatalf("help must not fail on a bad SM_DEFAULT_STORE_DIR: exit %d", code)
	}
	if !strings.Contains(stdout, "writes to      error: SM_DEFAULT_STORE_DIR=") {
		t.Fatalf("expected the error on the writes-to line:\n%s", stdout)
	}
}

func TestRun_NoArgsShowsFullHelpOnStderr(t *testing.T) {
	isolateHome(t, t.TempDir())
	code, _, stderr := run()
	if code != exitUsage {
		t.Fatalf("exit %d, want %d", code, exitUsage)
	}
	for _, want := range []string{"copy skills out", "examples", "writes to"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("no-args help lacks %q\n%s", want, stderr)
		}
	}
}
