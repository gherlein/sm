package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gherlein/sm/internal/agents"
)

// isolate gives the test its own home and XDG directories and no
// SM_DEFAULT_STORE_DIR.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("SM_DEFAULT_STORE_DIR", "")
	if err := os.Unsetenv("SM_DEFAULT_STORE_DIR"); err != nil {
		t.Fatal(err)
	}
	return home
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolve(t *testing.T) {
	home := isolate(t)
	dir := filepath.Join(home, "cfg", "skills-mapper")
	working, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for value, want := range map[string]string{
		"":                   filepath.Join(dir, "config.json"),
		"work":               filepath.Join(dir, "work.json"),
		"config":             filepath.Join(dir, "config.json"),
		"~/p/x.json":         filepath.Join(home, "p", "x.json"),
		"/abs/profile":       "/abs/profile",
		"local.json":         filepath.Join(working, "local.json"),
		"sub/dir/name":       filepath.Join(working, "sub", "dir", "name"),
		"./relative-profile": filepath.Join(working, "relative-profile"),
	} {
		got, err := Resolve(value)
		if err != nil {
			t.Fatalf("Resolve(%q): %v", value, err)
		}
		if got != want {
			t.Errorf("Resolve(%q) = %q, want %q", value, got, want)
		}
	}
	if _, err := Resolve(".hidden"); err == nil {
		t.Error("a name starting with '.' must be refused")
	}
}

func TestLoad_Valid(t *testing.T) {
	home := isolate(t)
	t.Setenv("SM_TEST_TEAM", filepath.Join(home, "team"))
	path := filepath.Join(home, "c.json")
	write(t, path, `{
  "sources": ["~/skills", "$SM_TEST_TEAM"],
  "dests": [
    {"name": "zeta", "dir": "~/.z/skills", "copy": true},
    {"dir": "~/.a/skills"}
  ],
  "skills": ["b", "a", "b"]
}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Path != path || cfg.DefaultSources {
		t.Errorf("path %q default %v", cfg.Path, cfg.DefaultSources)
	}
	if want := []string{filepath.Join(home, "skills"), filepath.Join(home, "team")}; !reflect.DeepEqual(cfg.Sources, want) {
		t.Errorf("sources = %v, want %v", cfg.Sources, want)
	}
	wantAgents := []agents.Agent{
		{Name: "zeta", Dir: filepath.Join(home, ".z", "skills"), Copy: true},
		{Name: "~/.a/skills", Dir: filepath.Join(home, ".a", "skills")},
	}
	// Sorted by name: "zeta" < "~/.a/skills" since 'z' < '~'.
	if !reflect.DeepEqual(cfg.Agents, wantAgents) {
		t.Errorf("agents = %+v, want %+v", cfg.Agents, wantAgents)
	}
	if !reflect.DeepEqual(cfg.Skills, []string{"b", "a"}) || !reflect.DeepEqual(cfg.DuplicateSkills, []string{"b"}) {
		t.Errorf("skills = %v duplicates = %v", cfg.Skills, cfg.DuplicateSkills)
	}
}

// Without "sources" the config reads ~/skills then the legacy store; without
// "skills" it places every skill.
func TestLoad_Defaults(t *testing.T) {
	home := isolate(t)
	path := filepath.Join(home, "c.json")
	write(t, path, `{"dests": []}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(home, "skills"), filepath.Join(home, "data", "skills")}
	if !cfg.DefaultSources || !reflect.DeepEqual(cfg.Sources, want) {
		t.Errorf("sources = %v default = %v", cfg.Sources, cfg.DefaultSources)
	}
	if cfg.Skills != nil || len(cfg.Agents) != 0 {
		t.Errorf("skills = %v agents = %v", cfg.Skills, cfg.Agents)
	}
}

func TestLoad_Errors(t *testing.T) {
	home := isolate(t)
	cases := map[string]string{
		"unknown key":      `{"dests": [], "agents": {}}`,
		"wrong type":       `{"dests": {}}`,
		"trailing content": `{"dests": []} {"dests": []}`,
		"not json":         `[agents]`,
		"empty sources":    `{"sources": [], "dests": []}`,
		"empty skills":     `{"dests": [], "skills": []}`,
		"missing dir":      `{"dests": [{"name": "a"}]}`,
		"duplicate name":   `{"dests": [{"name": "a", "dir": "~/x"}, {"name": "a", "dir": "~/y"}]}`,
		"duplicate dir":    `{"dests": [{"dir": "~/x"}, {"dir": "~/x"}]}`,
		"relative dir":     `{"dests": [{"dir": "x/skills"}]}`,
		"relative source":  `{"sources": ["x"], "dests": []}`,
		"unset variable":   `{"dests": [{"dir": "$SM_SURELY_UNSET_VAR/x"}]}`,
		"home as dest":     `{"dests": [{"dir": "~"}]}`,
		"root as dest":     `{"dests": [{"dir": "/"}]}`,
	}
	for label, content := range cases {
		path := filepath.Join(home, strings.ReplaceAll(label, " ", "-")+".json")
		write(t, path, content)
		if _, err := Load(path); err == nil {
			t.Errorf("%s: expected an error", label)
		}
	}
	_, err := Load(filepath.Join(home, "absent.json"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: err = %v, want fs.ErrNotExist", err)
	}
}

// Write keeps an existing file's mode, follows a symlinked config, and leaves
// no temp file; Create refuses to overwrite.
func TestWriteAndCreate(t *testing.T) {
	home := isolate(t)
	real := filepath.Join(home, "dotfiles", "config.json")
	write(t, real, `{"dests": []}`)
	if err := os.Chmod(real, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "cfg", "skills-mapper", "config.json")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	file := File{Dests: []FileDest{{Name: "a", Dir: "~/.a/skills", Copy: true}}}
	if err := Write(link, file); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(link); err != nil || target != real {
		t.Fatalf("link replaced: %q %v", target, err)
	}
	info, err := os.Stat(real)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v", info.Mode().Perm(), err)
	}
	content, err := os.ReadFile(real)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"dests\": [\n    {\n      \"name\": \"a\",\n      \"dir\": \"~/.a/skills\",\n      \"copy\": true\n    }\n  ]\n}\n"
	if string(content) != want {
		t.Fatalf("content = %q", content)
	}
	entries, err := os.ReadDir(filepath.Dir(real))
	if err != nil || len(entries) != 1 {
		t.Fatalf("leftover files: %v %v", entries, err)
	}
	if err := Create(link, File{}); err == nil {
		t.Fatal("Create must refuse an existing config")
	}
	fresh := filepath.Join(home, "new", "c.json")
	if err := Create(fresh, File{}); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(fresh); string(content) != "{\n  \"dests\": []\n}\n" {
		t.Fatalf("starter = %q", content)
	}
}
