package skill

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	checkScriptPath = "sm-cli/references/check-install-skill.sh"
	stubSkillName   = "stub-tool"
	executableMode  = 0o755
	directoryMode   = 0o755
	fileMode        = 0o644
)

// stubTemplate is a bash tool that carries stubSkillName and implements
// install-skill and print-skill closely enough to exercise the check script.
// MODE selects one deliberate violation: "norefuse" overwrites a modified copy
// without --force, "ignoreenv" never looks at SM_DEFAULT_STORE_DIR, "nodir"
// ignores --dir, "legacy" still defaults to $XDG_DATA_HOME/skills.
const stubTemplate = `#!/usr/bin/env bash
set -u
SRC="__SRC__"
NAME="__NAME__"
MODE="__MODE__"
command="${1:-}"
[ $# -gt 0 ] && shift
resolve_store() {
  if [ -n "$dir" ] && [ "$MODE" != nodir ]; then
    case "$dir" in "~") dir="$HOME" ;; "~/"*) dir="$HOME/${dir#\~/}" ;; /*) ;; *) dir="$PWD/$dir" ;; esac
    printf '%s' "$dir"
    return 0
  fi
  if [ "$MODE" != ignoreenv ] && [ "${SM_DEFAULT_STORE_DIR+set}" = set ]; then
    value="$SM_DEFAULT_STORE_DIR"
    if [ -z "$value" ]; then echo "SM_DEFAULT_STORE_DIR is set but empty" >&2; return 1; fi
    case "$value" in "~") value="$HOME" ;; "~/"*) value="$HOME/${value#\~/}" ;; esac
    case "$value" in /*) ;; *) echo "SM_DEFAULT_STORE_DIR is not absolute" >&2; return 1 ;; esac
    printf '%s' "$value"
    return 0
  fi
  if [ "$MODE" = legacy ]; then
    data="${XDG_DATA_HOME:-}"
    case "$data" in /*) ;; *) data="$HOME/.local/share" ;; esac
    printf '%s' "$data/skills"
    return 0
  fi
  printf '%s' "$HOME/skills"
}
case "$command" in
  print-skill) cat "$SRC/$NAME/SKILL.md" ;;
  install-skill)
    force=0
    dir=""
    while [ $# -gt 0 ]; do
      case "$1" in
        --force|-f) force=1 ;;
        --dir) [ -n "${2:-}" ] || { echo "--dir must not be empty" >&2; exit 2; }; dir="$2"; shift ;;
        *) exit 2 ;;
      esac
      shift
    done
    store="$(resolve_store)" || exit 1
    mkdir -p "$store"
    target="$store/$NAME"
    if [ -e "$target" ] && [ "$MODE" != norefuse ] && [ "$force" = 0 ]; then
      if diff -r "$SRC/$NAME" "$target" >/dev/null; then exit 0; fi
      echo "refused: $target differs" >&2
      exit 3
    fi
    rm -rf "$target"
    cp -r "$SRC/$NAME" "$target"
    ;;
  *) exit 2 ;;
esac
`

func runCheckScript(t *testing.T, toolCommand, skillName string) (int, string) {
	t.Helper()
	command := exec.Command("bash", checkScriptPath, toolCommand, skillName)
	output, err := command.CombinedOutput()
	if err == nil {
		return 0, string(output)
	}
	exitError, isExitError := err.(*exec.ExitError)
	if !isExitError {
		t.Fatalf("run check script: %v\n%s", err, output)
	}
	return exitError.ExitCode(), string(output)
}

func writeStub(t *testing.T, mode string) string {
	t.Helper()
	root := t.TempDir()
	skillDir := filepath.Join(root, "src", stubSkillName)
	if err := os.MkdirAll(skillDir, directoryMode); err != nil {
		t.Fatal(err)
	}
	manifest := "---\nname: " + stubSkillName + "\ndescription: stub\n---\n# stub\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(manifest), fileMode); err != nil {
		t.Fatal(err)
	}
	script := strings.NewReplacer("__SRC__", filepath.Join(root, "src"), "__NAME__", stubSkillName, "__MODE__", mode).Replace(stubTemplate)
	stubPath := filepath.Join(root, "stub.sh")
	if err := os.WriteFile(stubPath, []byte(script), executableMode); err != nil {
		t.Fatal(err)
	}
	return stubPath
}

func buildSm(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "sm")
	goTool := filepath.Join(runtime.GOROOT(), "bin", "go")
	command := exec.Command(goTool, "build", "-o", binary, "github.com/gherlein/sm/cmd/sm")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build sm: %v\n%s", err, output)
	}
	return binary
}

func TestCheckScript_PassesForSm(t *testing.T) {
	code, output := runCheckScript(t, buildSm(t), Name)
	if code != 0 || strings.Contains(output, "FAIL:") {
		t.Fatalf("sm must pass the check script, exit %d:\n%s", code, output)
	}
	if !strings.Contains(output, "PASS:") {
		t.Fatalf("expected PASS lines:\n%s", output)
	}
}

func TestCheckScript_PassesForConformingStubWithArguments(t *testing.T) {
	code, output := runCheckScript(t, "bash "+writeStub(t, "conforming"), stubSkillName)
	if code != 0 || strings.Contains(output, "FAIL:") {
		t.Fatalf("a conforming stub invoked as 'bash <stub>' must pass, exit %d:\n%s", code, output)
	}
}

func TestCheckScript_FailsWhenNoRefusal(t *testing.T) {
	code, output := runCheckScript(t, "bash "+writeStub(t, "norefuse"), stubSkillName)
	t.Log(output)
	if code == 0 {
		t.Fatalf("a tool that overwrites without --force must fail:\n%s", output)
	}
	if !strings.Contains(output, "FAIL:") || !strings.Contains(output, "refus") {
		t.Fatalf("expected a FAIL line about refusing:\n%s", output)
	}
}

func TestCheckScript_FailsWhenEnvIgnored(t *testing.T) {
	code, output := runCheckScript(t, "bash "+writeStub(t, "ignoreenv"), stubSkillName)
	t.Log(output)
	if code == 0 {
		t.Fatalf("a tool that ignores SM_DEFAULT_STORE_DIR must fail:\n%s", output)
	}
	failLines := 0
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "FAIL:") && strings.Contains(line, "SM_DEFAULT_STORE_DIR") {
			failLines++
		}
	}
	if failLines == 0 {
		t.Fatalf("expected FAIL lines naming SM_DEFAULT_STORE_DIR:\n%s", output)
	}
}

func TestCheckScript_FailsWhenDirIgnored(t *testing.T) {
	code, output := runCheckScript(t, "bash "+writeStub(t, "nodir"), stubSkillName)
	if code == 0 || !strings.Contains(output, "FAIL: install-skill --dir") {
		t.Fatalf("a tool that ignores --dir must fail with a FAIL line about --dir:\n%s", output)
	}
}

func TestCheckScript_FailsForOldDefaultStore(t *testing.T) {
	code, output := runCheckScript(t, "bash "+writeStub(t, "legacy"), stubSkillName)
	if code == 0 || !strings.Contains(output, "FAIL:") || !strings.Contains(output, "~/skills") {
		t.Fatalf("a tool that still defaults to $XDG_DATA_HOME/skills must fail:\n%s", output)
	}
}

func TestCheckScript_UsageErrors(t *testing.T) {
	if code, output := runCheckScript(t, "", ""); code != 2 {
		t.Fatalf("empty arguments: exit %d, want 2\n%s", code, output)
	}
	if code, output := runCheckScript(t, "true", "Bad.Name"); code != 2 {
		t.Fatalf("bad skill name: exit %d, want 2\n%s", code, output)
	}
}

func TestCheckScript_RelativeToolPath(t *testing.T) {
	binary := buildSm(t)
	command := exec.Command("bash", mustAbs(t, checkScriptPath), "./"+filepath.Base(binary), Name)
	command.Dir = filepath.Dir(binary)
	output, err := command.CombinedOutput()
	if err != nil || strings.Contains(string(output), "FAIL:") {
		t.Fatalf("a relative tool path must work: %v\n%s", err, output)
	}
}

func mustAbs(t *testing.T, path string) string {
	t.Helper()
	absolute, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return absolute
}
