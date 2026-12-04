package mscli

import (
	"path/filepath"
	"strings"
	"testing"
)

const defaultStoreEnv = "SM_DEFAULT_STORE_DIR"

func TestRun_DefaultDestinationHonorsEnv(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	envStore := filepath.Join(t.TempDir(), "envstore")
	t.Setenv(defaultStoreEnv, envStore)
	source := sourceFixture(t)

	code, _, stderr := run(source)
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	readFile(t, filepath.Join(envStore, "alpha", "SKILL.md"))
}

func TestRun_ExplicitDestinationBeatsEnv(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	envStore := filepath.Join(t.TempDir(), "envstore")
	destination := filepath.Join(t.TempDir(), "dest")
	t.Setenv(defaultStoreEnv, envStore)
	source := sourceFixture(t)

	code, _, stderr := run(source, destination)
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	readFile(t, filepath.Join(destination, "alpha", "SKILL.md"))
}

func TestRun_EmptyEnvIsError(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv(defaultStoreEnv, "")
	source := sourceFixture(t)

	code, _, stderr := run(source)
	if code == 0 || !strings.Contains(stderr, defaultStoreEnv) {
		t.Fatalf("exit %d stderr %q, want failure naming %s", code, stderr, defaultStoreEnv)
	}
}

func TestRun_HelpMentionsDefaultStoreEnv(t *testing.T) {
	_, stdout, stderr := run("--help")
	if !strings.Contains(stdout+stderr, defaultStoreEnv) {
		t.Fatalf("help must mention %s: %q %q", defaultStoreEnv, stdout, stderr)
	}
}
