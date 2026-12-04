package carried_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gherlein/sm/internal/store"
)

func TestInstall_HonorsDefaultStoreEnv(t *testing.T) {
	storeRoot(t)
	envStore := filepath.Join(t.TempDir(), "envstore")
	t.Setenv(store.DefaultStoreEnv, envStore)
	code, _, stderr := run(t, installAdapter, demoSkill())
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	assertFile(t, filepath.Join(envStore, demoName, "SKILL.md"), demoManifest)
}

func TestInstall_EmptyDefaultStoreEnvIsError(t *testing.T) {
	storeRoot(t)
	t.Setenv(store.DefaultStoreEnv, "")
	code, _, stderr := run(t, installAdapter, demoSkill())
	if code != 1 || !strings.Contains(stderr, store.DefaultStoreEnv) {
		t.Fatalf("exit = %d stderr=%q, want 1 naming %s", code, stderr, store.DefaultStoreEnv)
	}
}

func TestInstall_HelpMentionsDefaultStoreEnv(t *testing.T) {
	storeRoot(t)
	_, stdout, stderr := run(t, installAdapter, demoSkill(), "--help")
	if !strings.Contains(stdout+stderr, store.DefaultStoreEnv) {
		t.Fatalf("install-skill help must mention %s: %q %q", store.DefaultStoreEnv, stdout, stderr)
	}
}
