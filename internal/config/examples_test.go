package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The sample configs in examples/configs must stay loadable as the format
// changes: every one parses strictly, names at least one dest, and a profile
// (any sample other than the everyday ones) lists its skills.
func TestExampleConfigsLoad(t *testing.T) {
	isolate(t)
	paths, err := filepath.Glob(filepath.Join("..", "..", "examples", "configs", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no sample configs found in examples/configs")
	}
	everyday := map[string]bool{"everyday.json": true, "multiple-sources.json": true}
	readme, err := os.ReadFile(filepath.Join("..", "..", "examples", "configs", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		name := filepath.Base(path)
		cfg, err := Load(path)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(cfg.Agents) == 0 {
			t.Errorf("%s: no dests", name)
		}
		if !everyday[name] && cfg.Skills == nil {
			t.Errorf("%s: a profile sample should list its skills", name)
		}
		if !strings.Contains(string(readme), "("+name+")") {
			t.Errorf("%s is not described in examples/configs/README.md", name)
		}
	}
}
