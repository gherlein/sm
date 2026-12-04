package cli

import "testing"

func TestHelpGroupsListEveryCommandOnce(t *testing.T) {
	seen := map[string]int{}
	for _, group := range helpGroups {
		for _, name := range group.commands {
			if _, registered := commands[name]; !registered {
				t.Errorf("help group %q lists unknown command %q", group.title, name)
			}
			seen[name]++
		}
	}
	for name := range commands {
		if seen[name] != 1 {
			t.Errorf("command %q appears %d times in the help groups, want 1", name, seen[name])
		}
	}
}
