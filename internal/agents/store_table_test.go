package agents

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoad_StoreTable(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home: %v", err)
	}
	path := writeConfig(t, "[store]\nstore1 = \"~/a\"\nstore2 = \"/b\"\n\n[agents]\nkit = \"/abs/kit\"\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []string{"/b", filepath.Join(home, "a")}
	if !reflect.DeepEqual(cfg.Stores, want) {
		t.Fatalf("got stores %v want %v", cfg.Stores, want)
	}
	if len(cfg.Agents) != 1 {
		t.Fatalf("got agents %v", cfg.Agents)
	}
}

func TestLoad_NoStoreTable(t *testing.T) {
	path := writeConfig(t, "[agents]\nkit = \"/abs/kit\"\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Stores) != 0 {
		t.Fatalf("got stores %v", cfg.Stores)
	}
}

func TestLoad_StoreWrongShape(t *testing.T) {
	path := writeConfig(t, "store = 5\n[agents]\n")
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), `"store" must be a table`) {
		t.Fatalf("expected shape error, got %v", err)
	}
}

func TestLoad_StoreRelativeIsError(t *testing.T) {
	path := writeConfig(t, "[store]\nteam = \"rel/skills\"\n")
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "team") {
		t.Fatalf("expected error naming the entry, got %v", err)
	}
}

func TestLoad_StoreUndefinedVarIsError(t *testing.T) {
	t.Setenv("SM_TEST_UNDEFINED_STORE_VAR", "")
	path := writeConfig(t, "[store]\nteam = \"$SM_TEST_UNDEFINED_STORE_VAR/skills\"\n")
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for an empty variable")
	}
}

func TestLoad_UnknownKeyMentionsStore(t *testing.T) {
	path := writeConfig(t, "[stores]\nteam = \"/abs\"\n")
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "[store]") {
		t.Fatalf("expected unknown-key error mentioning [store], got %v", err)
	}
}

func TestWriteStarter_IncludesStoreExample(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agents.toml")
	if err := WriteStarter(path); err != nil {
		t.Fatalf("WriteStarter: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	for _, want := range []string{"# [store]", "SM_DEFAULT_STORE_DIR", "--store"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("starter missing %q:\n%s", want, data)
		}
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("starter must load: %v", err)
	}
	if len(cfg.Stores) != 0 || len(cfg.Agents) != 0 {
		t.Fatalf("starter must enable nothing: %+v", cfg)
	}
}

func TestLoadStores_IgnoresAgentValues(t *testing.T) {
	t.Setenv("SM_TEST_UNSET_AGENT_VAR", "")
	path := writeConfig(t, "[store]\nteam = \"/abs/team\"\n[agents]\nfoo = \"$SM_TEST_UNSET_AGENT_VAR/skills\"\n")
	stores, err := LoadStores(path)
	if err != nil {
		t.Fatalf("LoadStores must not expand [agents]: %v", err)
	}
	if !reflect.DeepEqual(stores, []string{"/abs/team"}) {
		t.Fatalf("got %v", stores)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load must still reject the agent entry")
	}
}

func TestLoadStores_StillRejectsUnknownKeys(t *testing.T) {
	path := writeConfig(t, "[stores]\nteam = \"/abs\"\n")
	if _, err := LoadStores(path); err == nil {
		t.Fatal("expected unknown-key error")
	}
}
