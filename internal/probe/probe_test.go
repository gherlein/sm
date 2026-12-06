package probe

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gherlein/sm/internal/agents"
	"github.com/gherlein/sm/internal/config"
)

func neverOnPath(string) bool { return false }

func foundNames(found []Found) []string {
	names := make([]string, 0, len(found))
	for _, entry := range found {
		names = append(names, entry.Name)
	}
	return names
}

func TestDetect_ByConfigDir(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := Detect(agents.Registry(), home, neverOnPath)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(found) != 1 || found[0].Name != "claude-code" {
		t.Fatalf("found = %v, want only claude-code", foundNames(found))
	}
	wantDir, err := agents.Expand("~/.claude/skills")
	if err != nil {
		t.Fatal(err)
	}
	if found[0].Dir != wantDir {
		t.Fatalf("Dir = %q, want %q", found[0].Dir, wantDir)
	}
	if found[0].Written != "~/.claude/skills" {
		t.Fatalf("Written = %q, want the ~ form", found[0].Written)
	}
}

func TestDetect_ByBinary(t *testing.T) {
	onPath := func(binary string) bool { return binary == "copilot" }
	found, err := Detect(agents.Registry(), t.TempDir(), onPath)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(found) != 1 || found[0].Name != "copilot" {
		t.Fatalf("found = %v, want only copilot", foundNames(found))
	}
}

func TestDetect_NoneWhenAbsent(t *testing.T) {
	found, err := Detect(agents.Registry(), t.TempDir(), neverOnPath)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(found) != 0 {
		t.Fatalf("found = %v, want none", foundNames(found))
	}
}

func always(Found) bool { return true }

var claude = Found{Name: "claude-code", Dir: "/h/.claude/skills", Written: "~/.claude/skills"}
var copilot = Found{Name: "copilot", Dir: "/h/.copilot/skills", Written: "~/.copilot/skills"}

// Confirmed agents are appended after the existing dests, written in the "~"
// form, and the rest of the file is kept.
func TestAddMissing_AppendsConfirmed(t *testing.T) {
	skills := []string{"alpha"}
	file := config.File{Dests: []config.FileDest{{Name: "mine", Dir: "~/.mine/skills"}}, Skills: &skills}
	updated, added := AddMissing(file, []agents.Agent{{Name: "mine", Dir: "/h/.mine/skills"}}, []Found{claude, copilot}, always)
	if !reflect.DeepEqual(added, []string{"claude-code", "copilot"}) {
		t.Fatalf("added = %v", added)
	}
	want := []config.FileDest{
		{Name: "mine", Dir: "~/.mine/skills"},
		{Name: "claude-code", Dir: "~/.claude/skills"},
		{Name: "copilot", Dir: "~/.copilot/skills"},
	}
	if !reflect.DeepEqual(updated.Dests, want) {
		t.Fatalf("dests = %+v", updated.Dests)
	}
	if updated.Skills == nil || (*updated.Skills)[0] != "alpha" {
		t.Fatal("skills list lost")
	}
}

func TestAddMissing_SkipsDeclined(t *testing.T) {
	declineCopilot := func(found Found) bool { return found.Name != "copilot" }
	updated, added := AddMissing(config.File{}, nil, []Found{claude, copilot}, declineCopilot)
	if !reflect.DeepEqual(added, []string{"claude-code"}) || len(updated.Dests) != 1 {
		t.Fatalf("added = %v dests = %+v", added, updated.Dests)
	}
}

// An agent already configured, by name or by directory, is never added again
// and never asked about.
func TestAddMissing_SkipsConfiguredByNameOrDir(t *testing.T) {
	configured := []agents.Agent{
		{Name: "claude-code", Dir: "/elsewhere"},
		{Name: "my-copilot", Dir: "/h/.copilot/skills"},
	}
	asked := 0
	confirm := func(Found) bool { asked++; return true }
	updated, added := AddMissing(config.File{}, configured, []Found{claude, copilot}, confirm)
	if len(added) != 0 || len(updated.Dests) != 0 || asked != 0 {
		t.Fatalf("added = %v dests = %+v asked = %d", added, updated.Dests, asked)
	}
	if missing := Missing(configured, []Found{claude, copilot}); len(missing) != 0 {
		t.Fatalf("Missing = %v", missing)
	}
}

func TestMissing_ListsUnconfigured(t *testing.T) {
	missing := Missing([]agents.Agent{{Name: "claude-code", Dir: claude.Dir}}, []Found{claude, copilot})
	if len(missing) != 1 || missing[0].Name != "copilot" {
		t.Fatalf("Missing = %v", missing)
	}
}
