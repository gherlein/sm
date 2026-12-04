package mscli

import (
	"strings"
	"testing"

	"github.com/gherlein/sm/version"
)

func TestRun_VersionFlag(t *testing.T) {
	code, stdout, stderr := run("--version")
	if code != 0 || stdout != "ms "+version.Version+"\n" || stderr != "" {
		t.Fatalf("got exit %d %q / %q", code, stdout, stderr)
	}
	_, help, _ := run("-h")
	if !strings.Contains(help, "ms "+version.Version) {
		t.Fatalf("help must show the version\n%s", help)
	}
}
