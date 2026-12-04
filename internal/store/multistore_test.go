package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// unsetDefaultStoreEnv removes SM_DEFAULT_STORE_DIR for the test and restores
// it afterwards, so a developer's shell cannot change which store is default.
func unsetDefaultStoreEnv(t *testing.T) {
	t.Helper()
	t.Setenv(DefaultStoreEnv, "")
	if err := os.Unsetenv(DefaultStoreEnv); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultPath_EnvOverridesXDG(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/data")
	t.Setenv(DefaultStoreEnv, "/x/store")
	path, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if path != "/x/store" {
		t.Fatalf("got %q", path)
	}
}

func TestDefaultPath_EnvTildeExpanded(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(DefaultStoreEnv, "~/s")
	path, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(home, "s") {
		t.Fatalf("got %q", path)
	}
}

func TestDefaultPath_EnvEmptyIsError(t *testing.T) {
	t.Setenv(DefaultStoreEnv, "")
	_, err := DefaultPath()
	if err == nil || !strings.Contains(err.Error(), DefaultStoreEnv) {
		t.Fatalf("expected error naming %s, got %v", DefaultStoreEnv, err)
	}
}

func TestDefaultPath_EnvRelativeIsError(t *testing.T) {
	t.Setenv(DefaultStoreEnv, "relative/store")
	_, err := DefaultPath()
	if err == nil || !strings.Contains(err.Error(), DefaultStoreEnv) {
		t.Fatalf("expected error naming %s, got %v", DefaultStoreEnv, err)
	}
}

func TestEnumerateStores_Merges(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	writeSkill(t, first, "beta", "beta")
	writeSkill(t, second, "alpha", "alpha")
	merged, perStore, err := EnumerateStores([]string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, skill := range merged.Skills {
		names = append(names, skill.Name)
	}
	if !reflect.DeepEqual(names, []string{"alpha", "beta"}) {
		t.Fatalf("got names %v", names)
	}
	if len(perStore) != 2 || perStore[0].Dir != first || perStore[1].Dir != second {
		t.Fatalf("got per-store %+v", perStore)
	}
	if len(perStore[0].Listing.Skills) != 1 || len(perStore[1].Listing.Skills) != 1 {
		t.Fatalf("got per-store counts %+v", perStore)
	}
	if merged.Skills[0].Dir != filepath.Join(second, "alpha") {
		t.Fatalf("alpha must come from the second store, got %q", merged.Skills[0].Dir)
	}
}

func TestEnumerateStores_DuplicateIsError(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	writeSkill(t, first, "alpha", "alpha")
	writeSkill(t, second, "alpha", "alpha")
	_, _, err := EnumerateStores([]string{first, second})
	if err == nil {
		t.Fatal("expected duplicate error")
	}
	for _, want := range []string{filepath.Join(first, "alpha"), filepath.Join(second, "alpha")} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q must name %q", err, want)
		}
	}
}

func TestEnumerateStores_SkillVersusUnusableIsError(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	writeSkill(t, first, "alpha", "alpha")
	writeSkill(t, second, "alpha", "mismatch")
	_, _, err := EnumerateStores([]string{first, second})
	if err == nil {
		t.Fatal("expected error for a name usable in one store and unusable in another")
	}
	_, _, err = EnumerateStores([]string{second, first})
	if err == nil {
		t.Fatal("expected error regardless of store order")
	}
}

func TestEnumerateStores_SharedUnusableIsNotError(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	writeSkill(t, first, "broken", "other")
	writeSkill(t, second, "broken", "other")
	merged, _, err := EnumerateStores([]string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(merged.Unusable, []string{"broken"}) {
		t.Fatalf("got unusable %v", merged.Unusable)
	}
}

func TestEnumerateStores_MissingStoreIsError(t *testing.T) {
	first := t.TempDir()
	_, _, err := EnumerateStores([]string{first, filepath.Join(first, "absent")})
	if err == nil {
		t.Fatal("expected error for a missing store")
	}
}

func TestRequireDistinct(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	nested := filepath.Join(first, "nested")
	sibling := filepath.Join(root, "sibling")
	if err := RequireDistinct([]string{first, sibling}); err != nil {
		t.Fatalf("siblings must be accepted: %v", err)
	}
	if err := RequireDistinct([]string{first, first}); err == nil {
		t.Fatal("equal stores must be refused")
	}
	if err := RequireDistinct([]string{first, nested}); err == nil {
		t.Fatal("nested stores must be refused")
	}
	if err := RequireDistinct([]string{nested, sibling, first}); err == nil {
		t.Fatal("nested stores must be refused in any order")
	}
}
