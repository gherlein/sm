package cli_test

import (
	"strings"
	"testing"

	"github.com/gherlein/sm/version"
)

func TestVersionFlag(t *testing.T) {
	newEnv(t)
	for _, argument := range []string{"--version", "version"} {
		r := run(argument)
		expectCode(t, r, exitOK)
		if r.stdout != "sm "+version.Version+"\n" || r.stderr != "" {
			t.Fatalf("%s: got %q / %q", argument, r.stdout, r.stderr)
		}
	}
	if r := run("-h"); !strings.Contains(r.stdout, "sm "+version.Version) {
		t.Fatalf("help must show the version\n%s", r.stdout)
	}
}
