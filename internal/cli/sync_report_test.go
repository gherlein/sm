package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A plain sync (no -v) names every link it creates and removes, with the link
// path and its target, so the user sees what changed in each agent folder.
func TestDoSync_ReportsEachChangeWithoutVerbose(t *testing.T) {
	fixture := newSyncFixture(t, "alpha", "beta")
	var log bytes.Buffer
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, syncOptions{}, &log); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"alpha", "beta"} {
		want := "fake: linked " + filepath.Join(fixture.storeDir, name) + " -> " + filepath.Join(fixture.agentDir, name) + "\n"
		if !strings.Contains(log.String(), want) {
			t.Errorf("log missing %q:\n%s", want, log.String())
		}
	}

	emptyStore(t, fixture, "beta")
	log.Reset()
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, syncOptions{}, &log); err != nil {
		t.Fatal(err)
	}
	if want := "fake: unlinked " + filepath.Join(fixture.agentDir, "beta") + "\n"; log.String() != want {
		t.Errorf("log = %q, want %q", log.String(), want)
	}
}

// A sync with nothing to do prints no per-link lines.
func TestDoSync_NoChangeReportsNothing(t *testing.T) {
	fixture := newSyncFixture(t, "alpha")
	var log bytes.Buffer
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, syncOptions{}, &log); err != nil {
		t.Fatal(err)
	}
	log.Reset()
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, syncOptions{}, &log); err != nil {
		t.Fatal(err)
	}
	if log.Len() != 0 {
		t.Errorf("an up-to-date sync logged %q, want nothing", log.String())
	}
}

// A dry run names what a real run would create and remove, and changes nothing.
func TestDoSync_DryRunReportsWhatItWouldDo(t *testing.T) {
	fixture := newSyncFixture(t, "alpha", "beta")
	var log bytes.Buffer
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, syncOptions{}, &log); err != nil {
		t.Fatal(err)
	}
	emptyStore(t, fixture, "beta")
	writeSkill(t, fixture.storeDir, "gamma")

	log.Reset()
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, syncOptions{DryRun: true}, &log); err != nil {
		t.Fatal(err)
	}
	want := "fake: would link " + filepath.Join(fixture.storeDir, "gamma") + " -> " + filepath.Join(fixture.agentDir, "gamma") + "\n" +
		"fake: would unlink " + filepath.Join(fixture.agentDir, "beta") + "\n"
	if log.String() != want {
		t.Errorf("log = %q, want %q", log.String(), want)
	}
	if _, err := os.Lstat(filepath.Join(fixture.agentDir, "gamma")); !os.IsNotExist(err) {
		t.Errorf("dry run created gamma (err %v)", err)
	}
}

// Copy mode names each copy it creates and removes without -v; the refresh of
// every kept copy happens on every run, so it stays a -v line.
func TestDoSync_CopyModeReportsCopiesNotRefreshes(t *testing.T) {
	fixture := newSyncFixture(t, "alpha")
	var log bytes.Buffer
	options := syncOptions{CopyMode: true}
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, options, &log); err != nil {
		t.Fatal(err)
	}
	want := "fake: copied " + filepath.Join(fixture.storeDir, "alpha") + " to " + filepath.Join(fixture.agentDir, "alpha") + "\n"
	if log.String() != want {
		t.Errorf("log = %q, want %q", log.String(), want)
	}

	log.Reset()
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, options, &log); err != nil {
		t.Fatal(err)
	}
	if log.Len() != 0 {
		t.Errorf("a refresh-only copy sync logged %q without -v, want nothing", log.String())
	}

	log.Reset()
	emptyStore(t, fixture, "alpha")
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, syncOptions{CopyMode: true, DryRun: true, AllowEmpty: true}, &log); err != nil {
		t.Fatal(err)
	}
	if want := "fake: would remove copy " + filepath.Join(fixture.agentDir, "alpha") + "\n"; log.String() != want {
		t.Errorf("dry-run log = %q, want %q", log.String(), want)
	}
}

// A skill whose store path moved is reported as relinked, store skill first.
func TestDoSync_ReportsRelinkSourceFirst(t *testing.T) {
	fixture := newSyncFixture(t, "alpha")
	var log bytes.Buffer
	if _, err := doSync(fixture.cfg, []string{fixture.storeDir}, fixture.statePath, syncOptions{}, &log); err != nil {
		t.Fatal(err)
	}
	movedStore := filepath.Join(filepath.Dir(fixture.storeDir), "moved-store")
	writeSkill(t, movedStore, "alpha")

	log.Reset()
	if _, err := doSync(fixture.cfg, []string{movedStore}, fixture.statePath, syncOptions{}, &log); err != nil {
		t.Fatal(err)
	}
	want := "fake: relinked " + filepath.Join(movedStore, "alpha") + " -> " + filepath.Join(fixture.agentDir, "alpha") + "\n"
	if log.String() != want {
		t.Errorf("log = %q, want %q", log.String(), want)
	}
}
