package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A profile config placing skills under another home keeps its own ledger:
// syncing or cleaning it never touches the default config's dests, and the
// default config never resurrects or removes the profile's entries.
func TestProfileConfigIsTrackedIndependently(t *testing.T) {
	fixture, defaultDir := singleAgentEnv(t)
	addSkills(t, fixture.storeDir, "alpha", "beta")
	altStore := filepath.Join(fixture.root, "alt-store")
	addSkills(t, altStore, "alt-one", "alt-two")
	altDir := filepath.Join(fixture.root, "alt-home", ".claude", "skills")
	profile := filepath.Join(fixture.root, "worker.json")
	writeFile(t, profile, configJSON(map[string]string{"claude-code": altDir}, []string{altStore}, nil))

	mustRun(t, "sync")
	r := mustRun(t, "sync", "--config", profile)
	if r.stdout != "sync: claude-code +2 -0\n" {
		t.Fatalf("summary mismatch\n%s", r)
	}
	assertAgentLinks(t, defaultDir, fixture.storeDir, "alpha", "beta")
	assertAgentLinks(t, altDir, altStore, "alt-one", "alt-two")
	if _, present := readState(t, fixture).Targets[altDir]; present {
		t.Fatal("the default ledger recorded the profile's dest")
	}

	t.Run("dry run writes nothing", func(t *testing.T) {
		freshDir := filepath.Join(fixture.root, "fresh", "skills")
		freshProfile := filepath.Join(fixture.root, "fresh.json")
		writeFile(t, freshProfile, configJSON(map[string]string{"claude-code": freshDir}, []string{altStore}, nil))
		r := mustRun(t, "sync", "--dry-run", "--config", freshProfile)
		if r.stdout != "sync: claude-code +2 -0\n" {
			t.Fatalf("summary mismatch\n%s", r)
		}
		assertAbsent(t, freshDir)
	})

	r = mustRun(t, "clean", "--config", profile)
	if r.stdout != "clean: claude-code -2\n" {
		t.Fatalf("summary mismatch\n%s", r)
	}
	assertNames(t, altDir)
	assertAgentLinks(t, defaultDir, fixture.storeDir, "alpha", "beta")
	assertStateLinks(t, fixture, defaultDir, expectedLinks(fixture.storeDir, "alpha", "beta"))

	mustRun(t, "sync")
	assertNames(t, altDir)
}

func TestStatus(t *testing.T) {
	t.Run("empty everything", func(t *testing.T) {
		fixture, _ := singleAgentEnv(t)
		mkdir(t, fixture.storeDir)
		r := mustRun(t, "status")
		storeCount, perAgent := parseStatus(t, r.stdout)
		if storeCount != 0 {
			t.Fatalf("store count: %d\n%s", storeCount, r)
		}
		if perAgent["claude-code"] != (statusCounts{}) {
			t.Fatalf("counts: %+v\n%s", perAgent["claude-code"], r)
		}
	})

	t.Run("one of each category and read-only", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkills(t, fixture.storeDir, "owned-a", "owned-b", "unmanaged-d", "dangling-e")
		writeFile(t, filepath.Join(agentDir, "unmanaged-d", "SKILL.md"), "hand placed")
		mustRun(t, "sync")
		// dangling-e stays an owned link whose store skill is gone.
		if err := os.RemoveAll(filepath.Join(fixture.storeDir, "dangling-e")); err != nil {
			t.Fatal(err)
		}
		addSkill(t, fixture.storeDir, "missing-c")

		before := snapshot(t, fixture.root)
		stateBefore := readStateBytes(t, fixture)
		r := mustRun(t, "status")
		storeCount, perAgent := parseStatus(t, r.stdout)
		if storeCount != 4 {
			t.Fatalf("store count: %d\n%s", storeCount, r)
		}
		want := statusCounts{owned: 2, missing: 1, unmanaged: 1, dangling: 1}
		if perAgent["claude-code"] != want {
			t.Fatalf("counts: got %+v want %+v\n%s", perAgent["claude-code"], want, r)
		}
		if !strings.Contains(r.stdout, agentDir) {
			t.Fatalf("status should show the agent dir %s\n%s", agentDir, r)
		}
		assertSnapshotsEqual(t, before, snapshot(t, fixture.root))
		if string(readStateBytes(t, fixture)) != string(stateBefore) {
			t.Fatal("status modified state")
		}
	})

	t.Run("before any sync no state file is created", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkills(t, fixture.storeDir, "alpha", "beta")
		r := mustRun(t, "status")
		storeCount, perAgent := parseStatus(t, r.stdout)
		if storeCount != 2 {
			t.Fatalf("store count: %d\n%s", storeCount, r)
		}
		if perAgent["claude-code"] != (statusCounts{missing: 2}) {
			t.Fatalf("counts: %+v\n%s", perAgent["claude-code"], r)
		}
		assertAbsent(t, fixture.statePath)
		assertAbsent(t, agentDir)
	})

	t.Run("dangling owned link after store skill removed", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkills(t, fixture.storeDir, "alpha", "beta")
		mustRun(t, "sync")
		if err := os.RemoveAll(filepath.Join(fixture.storeDir, "beta")); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, fixture.root)
		r := mustRun(t, "status")
		_, perAgent := parseStatus(t, r.stdout)
		counts := perAgent["claude-code"]
		if counts.dangling != 1 || counts.missing != 0 || counts.unmanaged != 0 {
			t.Fatalf("counts: %+v\n%s", counts, r)
		}
		assertSnapshotsEqual(t, before, snapshot(t, fixture.root))
		assertLink(t, filepath.Join(agentDir, "beta"), filepath.Join(fixture.storeDir, "beta"))
	})

	t.Run("multiple agents reported separately", func(t *testing.T) {
		fixture := newEnv(t)
		writeAgents(t, fixture, map[string]string{"claude-code": "~/.claude/skills", "hax": "~/.config/hax/skills"})
		addSkills(t, fixture.storeDir, "alpha")
		mustRun(t, "sync")
		if err := os.Remove(filepath.Join(fixture.home, ".config", "hax", "skills", "alpha")); err != nil {
			t.Fatal(err)
		}
		_, perAgent := parseStatus(t, mustRun(t, "status").stdout)
		if perAgent["claude-code"] != (statusCounts{owned: 1}) {
			t.Fatalf("claude-code: %+v", perAgent["claude-code"])
		}
		if perAgent["hax"].missing != 1 || perAgent["hax"].dangling != 0 {
			t.Fatalf("hax: %+v", perAgent["hax"])
		}
	})

	t.Run("--config with other sources", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkills(t, fixture.storeDir, "one")
		altStore := filepath.Join(fixture.root, "alt-store")
		addSkills(t, altStore, "x", "y", "z")
		profile := filepath.Join(fixture.root, "alt.json")
		writeFile(t, profile, configJSON(map[string]string{"claude-code": agentDir}, []string{altStore}, nil))
		r := mustRun(t, "status", "--config", profile)
		storeCount, perAgent := parseStatus(t, r.stdout)
		if storeCount != 3 {
			t.Fatalf("store count %d\n%s", storeCount, r)
		}
		if perAgent["claude-code"].missing != 3 {
			t.Fatalf("counts %+v\n%s", perAgent["claude-code"], r)
		}
		if !strings.Contains(r.stdout, altStore) {
			t.Fatalf("status should mention alt store path\n%s", r)
		}
	})

}

func parseCounts(t *testing.T, r result) statusCounts {
	t.Helper()
	_, perAgent := parseStatus(t, r.stdout)
	return perAgent["claude-code"]
}

func TestClean(t *testing.T) {
	t.Run("removes all owned links and clears state", func(t *testing.T) {
		fixture := newEnv(t)
		claudeDir := filepath.Join(fixture.home, ".claude", "skills")
		haxDir := filepath.Join(fixture.home, ".config", "hax", "skills")
		writeAgents(t, fixture, map[string]string{"claude-code": "~/.claude/skills", "hax": "~/.config/hax/skills"})
		addSkills(t, fixture.storeDir, "alpha", "beta")
		mustRun(t, "sync")
		writeFile(t, filepath.Join(claudeDir, "mine", "SKILL.md"), "mine")

		r := mustRun(t, "clean")
		if r.stdout != "clean: claude-code -2   hax -2\n" {
			t.Fatalf("summary mismatch\n%s", r)
		}
		assertNames(t, claudeDir, "mine")
		assertNames(t, haxDir)
		assertStateLinks(t, fixture, claudeDir, nil)
		assertStateLinks(t, fixture, haxDir, nil)
		assertNames(t, fixture.storeDir, "alpha", "beta")
		assertAbsent(t, filepath.Join(fixture.storeDir, "alpha", "gone"))
		content, err := os.ReadFile(filepath.Join(fixture.storeDir, "alpha", "SKILL.md"))
		if err != nil || string(content) != skillContent("alpha") {
			t.Fatalf("store content damaged: %q %v", content, err)
		}
	})

	t.Run("--dest scopes to one dest", func(t *testing.T) {
		fixture := newEnv(t)
		claudeDir := filepath.Join(fixture.home, ".claude", "skills")
		haxDir := filepath.Join(fixture.home, ".config", "hax", "skills")
		writeAgents(t, fixture, map[string]string{"claude-code": "~/.claude/skills", "hax": "~/.config/hax/skills"})
		addSkills(t, fixture.storeDir, "alpha", "beta")
		mustRun(t, "sync")

		r := mustRun(t, "clean", "--dest", "hax")
		if r.stdout != "clean: hax -2\n" {
			t.Fatalf("summary mismatch\n%s", r)
		}
		assertNames(t, haxDir)
		assertAgentLinks(t, claudeDir, fixture.storeDir, "alpha", "beta")
		assertStateLinks(t, fixture, haxDir, nil)
		assertStateLinks(t, fixture, claudeDir, expectedLinks(fixture.storeDir, "alpha", "beta"))
	})

	t.Run("real dir at recorded name is left intact and record dropped", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkills(t, fixture.storeDir, "alpha", "beta")
		mustRun(t, "sync")
		replaced := filepath.Join(agentDir, "alpha")
		if err := os.Remove(replaced); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(replaced, "SKILL.md"), "replaced by hand")

		r := mustRun(t, "clean")
		if r.code != exitOK {
			t.Fatalf("clean must not abort\n%s", r)
		}
		assertRealDir(t, replaced)
		content, err := os.ReadFile(filepath.Join(replaced, "SKILL.md"))
		if err != nil || string(content) != "replaced by hand" {
			t.Fatalf("real dir content changed: %q %v", content, err)
		}
		assertAbsent(t, filepath.Join(agentDir, "beta"))
		assertStateLinks(t, fixture, agentDir, nil)
	})

	t.Run("is idempotent", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkills(t, fixture.storeDir, "alpha")
		mustRun(t, "sync")
		mustRun(t, "clean")
		r := mustRun(t, "clean")
		if r.code != exitOK {
			t.Fatalf("second clean failed\n%s", r)
		}
		assertNames(t, agentDir)
	})

	t.Run("without prior sync is harmless", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkills(t, fixture.storeDir, "alpha")
		writeFile(t, filepath.Join(agentDir, "mine", "SKILL.md"), "mine")
		expectCode(t, run("clean"), exitOK)
		assertNames(t, agentDir, "mine")
	})

	t.Run("does not remove a foreign symlink with the same name", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkills(t, fixture.storeDir, "alpha")
		mkdir(t, agentDir)
		foreignTarget := filepath.Join(fixture.root, "elsewhere")
		mkdir(t, foreignTarget)
		if err := os.Symlink(foreignTarget, filepath.Join(agentDir, "alpha")); err != nil {
			t.Fatal(err)
		}
		mustRun(t, "sync")
		mustRun(t, "clean")
		assertLink(t, filepath.Join(agentDir, "alpha"), foreignTarget)
	})
}

func TestProbe(t *testing.T) {
	t.Run("yes adds detected agent and round-trips through sync", func(t *testing.T) {
		fixture := newEnv(t)
		mkdir(t, filepath.Join(fixture.home, ".claude"))
		addSkill(t, fixture.storeDir, "alpha")

		r := mustRun(t, "probe", "--yes")
		if !strings.Contains(r.stdout, "claude-code") {
			t.Fatalf("stdout should mention the added agent\n%s", r)
		}
		content, err := os.ReadFile(fixture.configPath)
		if err != nil {
			t.Fatal(err)
		}
		destPattern := regexp.MustCompile(`"name": "claude-code",\s*"dir": "~/\.claude/skills"`)
		if !destPattern.Match(content) {
			t.Fatalf("config.json lacks the claude-code dest:\n%s", content)
		}
		for _, absent := range []string{"copilot", "hax", "pi", "oh-my-pi", "kit"} {
			if strings.Contains(string(content), absent) {
				t.Errorf("undetected agent %q must not be added:\n%s", absent, content)
			}
		}

		syncResult := mustRun(t, "sync")
		if syncResult.stdout != "sync: claude-code +1 -0\n" {
			t.Fatalf("summary mismatch\n%s", syncResult)
		}
		assertAgentLinks(t, filepath.Join(fixture.home, ".claude", "skills"), fixture.storeDir, "alpha")
	})

	t.Run("dry-run detects but writes nothing", func(t *testing.T) {
		fixture := newEnv(t)
		mkdir(t, filepath.Join(fixture.home, ".claude"))
		r := mustRun(t, "probe", "--dry-run")
		if !strings.Contains(r.stdout, "claude-code") {
			t.Fatalf("dry-run should name claude-code\n%s", r)
		}
		assertAbsent(t, fixture.configPath)
	})

	t.Run("dry-run does not modify an existing config", func(t *testing.T) {
		fixture := newEnv(t)
		mkdir(t, filepath.Join(fixture.home, ".claude"))
		original := configJSON(map[string]string{"mine": "~/.mine/skills"}, nil, nil)
		writeFile(t, fixture.configPath, original)
		mustRun(t, "probe", "--dry-run")
		content, _ := os.ReadFile(fixture.configPath)
		if string(content) != original {
			t.Fatalf("config changed: %q", content)
		}
	})

	t.Run("adds only, never removes or rewrites existing entries", func(t *testing.T) {
		fixture := newEnv(t)
		mkdir(t, filepath.Join(fixture.home, ".claude"))
		writeFile(t, fixture.configPath, configJSON(map[string]string{"mine": "~/.mine/skills"}, nil, nil))
		mustRun(t, "probe", "--yes")
		content, _ := os.ReadFile(fixture.configPath)
		if !strings.Contains(string(content), "mine") || !strings.Contains(string(content), "claude-code") {
			t.Fatalf("unexpected config:\n%s", content)
		}
		addSkill(t, fixture.storeDir, "alpha")
		r := mustRun(t, "sync")
		if r.stdout != "sync: claude-code +1 -0   mine +1 -0\n" {
			t.Fatalf("summary mismatch\n%s", r)
		}
	})

	t.Run("already-listed agent is not added twice", func(t *testing.T) {
		fixture := newEnv(t)
		mkdir(t, filepath.Join(fixture.home, ".claude"))
		mustRun(t, "probe", "--yes")
		first, _ := os.ReadFile(fixture.configPath)
		r := mustRun(t, "probe", "--yes")
		second, _ := os.ReadFile(fixture.configPath)
		if string(first) != string(second) {
			t.Fatalf("second probe changed config:\n%s\n---\n%s\n%s", first, second, r)
		}
	})

	t.Run("nothing detected writes no agents", func(t *testing.T) {
		fixture := newEnv(t)
		expectCode(t, run("probe", "--yes"), exitOK)
		if content, err := os.ReadFile(fixture.configPath); err == nil && strings.Contains(string(content), `"name"`) {
			t.Fatalf("no agent should be added:\n%s", content)
		}
	})

	t.Run("probe never touches store or agent skills", func(t *testing.T) {
		fixture := newEnv(t)
		mkdir(t, filepath.Join(fixture.home, ".claude"))
		addSkill(t, fixture.storeDir, "alpha")
		storeBefore := snapshot(t, fixture.storeDir)
		mustRun(t, "probe", "--yes")
		assertSnapshotsEqual(t, storeBefore, snapshot(t, fixture.storeDir))
		assertAbsent(t, filepath.Join(fixture.home, ".claude", "skills"))
	})

	t.Run("detects multiple known agents by config dir", func(t *testing.T) {
		fixture := newEnv(t)
		mkdir(t, filepath.Join(fixture.home, ".claude"))
		mkdir(t, filepath.Join(fixture.home, ".copilot"))
		mkdir(t, filepath.Join(fixture.home, ".pi", "agent"))
		mustRun(t, "probe", "--yes")
		content, _ := os.ReadFile(fixture.configPath)
		for _, want := range []string{"claude-code", "copilot", "pi"} {
			if !strings.Contains(string(content), `"name": "`+want+`"`) {
				t.Errorf("missing %q in:\n%s", want, content)
			}
		}
	})
}

func TestUsageAndErrors(t *testing.T) {
	t.Run("no args", func(t *testing.T) {
		newEnv(t)
		r := run()
		expectCode(t, r, exitUsage)
		if !strings.Contains(r.stderr, "usage") || r.stdout != "" {
			t.Fatalf("expected usage on stderr only\n%s", r)
		}
	})

	t.Run("only -v is still no command", func(t *testing.T) {
		newEnv(t)
		r := run("-v")
		expectCode(t, r, exitUsage)
		if !strings.Contains(r.stderr, "usage") {
			t.Fatalf("expected usage\n%s", r)
		}
	})

	t.Run("unknown command", func(t *testing.T) {
		newEnv(t)
		r := run("frobnicate")
		expectCode(t, r, exitUsage)
		if !strings.Contains(r.stderr, "usage") || !strings.Contains(r.stderr, "frobnicate") {
			t.Fatalf("expected usage naming the command\n%s", r)
		}
	})

	t.Run("-h", func(t *testing.T) {
		newEnv(t)
		r := run("-h")
		expectCode(t, r, exitOK)
		if !strings.Contains(r.stdout, "usage") || r.stderr != "" {
			t.Fatalf("expected usage on stdout only\n%s", r)
		}
	})

	t.Run("usage lists every command", func(t *testing.T) {
		newEnv(t)
		r := run()
		for _, command := range []string{"sync", "init", "status", "clean", "probe", "migrate"} {
			if !strings.Contains(r.stderr, command) {
				t.Errorf("usage lacks %q\n%s", command, r.stderr)
			}
		}
	})

	malformedConfigs := map[string]string{
		"garbage":          "this is [[ not json ===",
		"old toml":         "[agents]\nfoo = \"~/x\"\n",
		"dests not a list": `{"dests": 5}`,
		"dir not string":   `{"dests": [{"dir": 7}]}`,
		"unterminated":     `{"dests": [{"dir": "~/x`,
		"relative dir":     `{"dests": [{"dir": "rel/skills"}]}`,
		"empty dir":        `{"dests": [{"dir": ""}]}`,
		"unknown key":      `{"dests": [], "agents": {}}`,
		"duplicate name":   `{"dests": [{"name": "a", "dir": "~/x"}, {"name": "a", "dir": "~/y"}]}`,
		"trailing content": `{"dests": []} {}`,
		"relative source":  `{"sources": ["rel"], "dests": []}`,
		"dest is home":     `{"dests": [{"dir": "~"}]}`,
	}
	for label, content := range malformedConfigs {
		for _, command := range []string{"sync", "status", "clean"} {
			t.Run(command+" with "+label, func(t *testing.T) {
				fixture := newEnv(t)
				addSkill(t, fixture.storeDir, "alpha")
				writeFile(t, fixture.configPath, content)
				before := snapshot(t, fixture.root)
				r := run(command)
				expectCode(t, r, exitError)
				if r.stderr == "" {
					t.Fatalf("expected explanation on stderr\n%s", r)
				}
				assertSnapshotsEqual(t, before, snapshot(t, fixture.root))
			})
		}
	}

	for _, command := range []string{"status", "clean"} {
		t.Run(command+" without config", func(t *testing.T) {
			fixture := newEnv(t)
			addSkill(t, fixture.storeDir, "alpha")
			expectCode(t, run(command), exitError)
		})
	}

	t.Run("-v accepted before and after the subcommand", func(t *testing.T) {
		fixture, _ := singleAgentEnv(t)
		addSkill(t, fixture.storeDir, "alpha")
		for _, args := range [][]string{
			{"-v", "status"}, {"status", "-v"}, {"--verbose", "status"}, {"status", "--verbose"},
			{"-v", "clean"}, {"clean", "-v"},
		} {
			if r := run(args...); r.code != exitOK {
				t.Errorf("%v: %s", args, r)
			}
		}
		expectCode(t, run("-v", "init"), exitError)
	})

	t.Run("-v accepted between flags", func(t *testing.T) {
		fixture, agentDir := singleAgentEnv(t)
		addSkill(t, fixture.storeDir, "alpha")
		mustRun(t, "sync", "--dry-run", "-v")
		assertAbsent(t, agentDir)
		mustRun(t, "sync", "-v", "--dry-run")
		assertAbsent(t, agentDir)
	})
}

// R14: --orphans acts on targets no configured agent maps, which is
// meaningless once --agent or --agent-home narrows or re-roots the agents.
func TestDoClean_OrphansRejectsAgentFlags(t *testing.T) {
	fixture, agentDir := singleAgentEnv(t)
	addSkills(t, fixture.storeDir, "alpha")
	mustRun(t, "sync")
	for _, args := range [][]string{
		{"clean", "--orphans", "--dest", "claude-code"},
	} {
		r := run(args...)
		expectCode(t, r, exitUsage)
		if !strings.Contains(r.stderr, "--orphans") {
			t.Fatalf("usage error should name --orphans\n%s", r)
		}
	}
	assertAgentLinks(t, agentDir, fixture.storeDir, "alpha")
}

func TestCleanOrphansEndToEnd(t *testing.T) {
	fixture := newEnv(t)
	claudeDir := filepath.Join(fixture.home, ".claude", "skills")
	haxDir := filepath.Join(fixture.home, ".config", "hax", "skills")
	writeAgents(t, fixture, map[string]string{"claude-code": "~/.claude/skills", "hax": "~/.config/hax/skills"})
	addSkills(t, fixture.storeDir, "alpha")
	mustRun(t, "sync")
	writeAgents(t, fixture, map[string]string{"claude-code": "~/.claude/skills"})

	status := mustRun(t, "status")
	if !strings.Contains(status.stdout, "orphaned target: "+haxDir+" (1 entries; remove with: sm clean --orphans)\n") {
		t.Fatalf("status should list the orphaned target\n%s", status)
	}
	r := mustRun(t, "clean", "--orphans")
	if r.stdout != "clean: "+haxDir+" -1\n" {
		t.Fatalf("summary mismatch\n%s", r)
	}
	assertNames(t, haxDir)
	assertAgentLinks(t, claudeDir, fixture.storeDir, "alpha")
	if _, present := readState(t, fixture).Targets[haxDir]; present {
		t.Fatal("orphaned target still recorded")
	}
	if strings.Contains(mustRun(t, "status").stdout, "orphaned target") {
		t.Fatal("orphan still listed after clean --orphans")
	}
}

// A dest collapsed into another because both name one directory has no
// records of its own; clean --dest must point the user at the owner.
func TestCleanCollapsedAgentNamesOwner(t *testing.T) {
	fixture := newEnv(t)
	mkdir(t, filepath.Join(fixture.home, ".claude", "skills"))
	if err := os.Symlink(filepath.Join(fixture.home, ".claude"), filepath.Join(fixture.home, ".alias")); err != nil {
		t.Fatal(err)
	}
	writeAgents(t, fixture, map[string]string{"claude-code": "~/.claude/skills", "copycat": "~/.alias/skills"})
	addSkills(t, fixture.storeDir, "alpha")
	mustRun(t, "sync")

	r := run("clean", "--dest", "copycat")
	expectCode(t, r, exitError)
	if !strings.Contains(r.stderr, "dest copycat shares a directory with dest claude-code; use --dest claude-code") {
		t.Fatalf("message should name the owning dest\n%s", r)
	}
	if strings.Contains(r.stderr, "unknown dest") {
		t.Fatalf("collapsed agent reported as unknown\n%s", r)
	}
	assertAgentLinks(t, filepath.Join(fixture.home, ".claude", "skills"), fixture.storeDir, "alpha")
}
