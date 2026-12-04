package skill

import (
	"io/fs"
	"strings"
	"testing"
)

const (
	descriptionLimit   = 1024
	guidePath          = "using-skills-mapper/references/building-skill-aware-tools.md"
	carriedCheckPath   = "using-skills-mapper/references/check-install-skill.sh"
	installSpecURL     = "https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md"
	directorySpecURL   = "https://github.com/gherlein/skill-embedding-standard/blob/main/SKILLS-DIRECTORY-SPEC.md"
	skillManifestPath  = "using-skills-mapper/SKILL.md"
	frontmatterDivider = "---"
)

func readCarried(t *testing.T, path string) string {
	t.Helper()
	content, err := fs.ReadFile(FS, path)
	if err != nil {
		t.Fatalf("carried file %s: %v", path, err)
	}
	return string(content)
}

func TestSkillDescriptionWithinLimit(t *testing.T) {
	manifest := readCarried(t, skillManifestPath)
	parts := strings.SplitN(manifest, frontmatterDivider+"\n", 3)
	if len(parts) != 3 {
		t.Fatalf("SKILL.md has no frontmatter")
	}
	var description string
	for _, line := range strings.Split(parts[1], "\n") {
		if value, found := strings.CutPrefix(line, "description: "); found {
			description = value
		}
	}
	if description == "" {
		t.Fatal("no description in frontmatter")
	}
	if len(description) > descriptionLimit {
		t.Fatalf("description is %d characters, limit %d", len(description), descriptionLimit)
	}
	for _, want := range []string{"install-skill", "building a tool"} {
		if !strings.Contains(description, want) {
			t.Fatalf("description must mention %q so agents building tools load it:\n%s", want, description)
		}
	}
}

func TestSkillLinksReferences(t *testing.T) {
	manifest := readCarried(t, skillManifestPath)
	for _, want := range []string{"references/building-skill-aware-tools.md", "references/check-install-skill.sh", installSpecURL} {
		if !strings.Contains(manifest, want) {
			t.Fatalf("SKILL.md must mention %q", want)
		}
	}
	readCarried(t, carriedCheckPath)
	guide := readCarried(t, guidePath)
	for _, want := range []string{installSpecURL, directorySpecURL, "SM_DEFAULT_STORE_DIR", "check-install-skill.sh", "print-skill", "--force"} {
		if !strings.Contains(guide, want) {
			t.Fatalf("guide must mention %q", want)
		}
	}
}
