package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/config"
)

func realTempDir(t *testing.T) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve temp dir: %v", err)
	}
	return resolved
}

func TestApplyOverrides_DuplicateAgentDirsCollapsed(t *testing.T) {
	root := realTempDir(t)
	realDir := filepath.Join(root, "shared")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(realDir, alias); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Agents: []agents.Agent{
		{Name: "alpha", Dir: realDir},
		{Name: "beta", Dir: alias},
		{Name: "gamma", Dir: filepath.Join(root, "own")},
		{Name: "delta", Dir: realDir},
	}}
	got, warnings, err := applyOverrides([]string{filepath.Join(root, "store")}, cfg)
	if err != nil {
		t.Fatalf("applyOverrides: %v", err)
	}
	if len(got.Agents) != 2 || got.Agents[0].Name != "alpha" || got.Agents[1].Name != "gamma" {
		t.Fatalf("agents = %+v, want alpha and gamma only", got.Agents)
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %v, want 2", warnings)
	}
	for index, collapsed := range []string{"beta", "delta"} {
		if !strings.Contains(warnings[index], collapsed) || !strings.Contains(warnings[index], "alpha") {
			t.Errorf("warning %q should name %q and %q", warnings[index], collapsed, "alpha")
		}
	}
}

func TestApplyOverrides_RejectsAgentDirOverlappingStore(t *testing.T) {
	root := realTempDir(t)
	store := filepath.Join(root, "store")
	cases := []struct {
		name     string
		agentDir string
	}{
		{"agent dir inside store", filepath.Join(store, "agent")},
		{"store inside agent dir", root},
		{"agent dir equals store", store},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			cfg := config.Config{Agents: []agents.Agent{{Name: "a", Dir: testCase.agentDir}}}
			_, _, err := applyOverrides([]string{store}, cfg)
			if err == nil {
				t.Fatal("expected an overlap error")
			}
			if !strings.Contains(err.Error(), testCase.agentDir) || !strings.Contains(err.Error(), store) {
				t.Errorf("error %q should name both paths", err)
			}
		})
	}
}

func TestApplyOverrides_RejectsOverlapThroughSymlink(t *testing.T) {
	root := realTempDir(t)
	store := filepath.Join(root, "store")
	if err := os.Mkdir(store, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(store, alias); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Agents: []agents.Agent{{Name: "a", Dir: filepath.Join(alias, "agent")}}}
	if _, _, err := applyOverrides([]string{store}, cfg); err == nil {
		t.Fatal("expected an overlap error through a symlink alias")
	}
}

func TestApplyOverrides_RejectsAgentDirThatIsHomeOrRoot(t *testing.T) {
	root := realTempDir(t)
	t.Setenv("HOME", root)
	for _, dir := range []string{"/", root} {
		cfg := config.Config{Agents: []agents.Agent{{Name: "a", Dir: dir}}}
		if _, _, err := applyOverrides([]string{filepath.Join(t.TempDir(), "store")}, cfg); err == nil {
			t.Errorf("dir %q: expected an error", dir)
		}
	}
}

func TestApplyOverrides_SiblingStorePrefixIsNotOverlap(t *testing.T) {
	root := realTempDir(t)
	store := filepath.Join(root, "store")
	sibling := config.Config{Agents: []agents.Agent{{Name: "a", Dir: filepath.Join(root, "store2")}}}
	if _, _, err := applyOverrides([]string{store}, sibling); err != nil {
		t.Errorf("store2 next to store must be allowed: %v", err)
	}
	inside := config.Config{Agents: []agents.Agent{{Name: "a", Dir: filepath.Join(store, "x")}}}
	if _, _, err := applyOverrides([]string{store}, inside); err == nil {
		t.Error("agent dir inside store must be refused")
	}
}

func TestApplyOverrides_RejectsSymlinkAliasOfHome(t *testing.T) {
	root := realTempDir(t)
	home := filepath.Join(root, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "homealias")
	if err := os.Symlink(home, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	store := filepath.Join(root, "store")
	for _, dir := range []string{alias, filepath.Join(home, "sub", ".."), root} {
		cfg := config.Config{Agents: []agents.Agent{{Name: "a", Dir: dir}}}
		if _, _, err := applyOverrides([]string{store}, cfg); err == nil {
			t.Errorf("agent dir %q resolves to or above home: expected an error", dir)
		}
	}
}

func TestApplyOverrides_SymlinkedHomeIsHandled(t *testing.T) {
	root := realTempDir(t)
	realHome := filepath.Join(root, "realhome")
	if err := os.Mkdir(realHome, 0o755); err != nil {
		t.Fatal(err)
	}
	linkedHome := filepath.Join(root, "linkedhome")
	if err := os.Symlink(realHome, linkedHome); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", linkedHome)
	store := filepath.Join(root, "store")
	// The real directory is HOME; the symlinked spelling is what HOME holds.
	if _, _, err := applyOverrides([]string{store}, config.Config{Agents: []agents.Agent{{Name: "a", Dir: realHome}}}); err == nil {
		t.Error("real spelling of a symlinked HOME must be refused")
	}
	ok := config.Config{Agents: []agents.Agent{{Name: "a", Dir: filepath.Join(linkedHome, ".a", "skills")}}}
	if _, _, err := applyOverrides([]string{store}, ok); err != nil {
		t.Errorf("a dir below a symlinked HOME must be allowed: %v", err)
	}
}
