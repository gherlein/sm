#!/usr/bin/env bash
# check-install-skill.sh - language-neutral conformance check for a tool's
# install-skill and print-skill subcommands, as described in
# building-skill-aware-tools.md next to this script: the default store is
# ~/skills, SM_DEFAULT_STORE_DIR moves it, and --dir DIR installs into DIR.
#
# Usage: bash check-install-skill.sh '<tool command>' <skill-name>
#   '<tool command>' is how to run the tool; it is split on whitespace, so
#   'python3 /path/tool.py' works. Paths containing spaces are not supported.
#   <skill-name> is the name the tool's carried skill declares.
#
# Every check runs in a throwaway HOME and XDG_DATA_HOME, so the real store is
# never touched; the default store is therefore <throwaway HOME>/skills. Prints one PASS:/FAIL: line per check and exits 0 only when
# every check passes (1 when any fails, 2 on a usage error).
set -u

readonly skillNamePattern='^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
readonly envName='SM_DEFAULT_STORE_DIR'

usage() {
  echo "usage: bash check-install-skill.sh '<tool command>' <skill-name>" >&2
  exit 2
}

[ $# -eq 2 ] || usage
toolCommand="$1"
skillName="$2"
[[ "$skillName" =~ $skillNamePattern ]] || usage
read -r -a tool <<< "$toolCommand"
[ ${#tool[@]} -gt 0 ] || usage
# Checks run from a scratch directory, so a relative program path such as
# ./bin/mytool is made absolute first; a bare name is still found on PATH.
case "${tool[0]}" in
  /*) ;;
  */*) tool[0]="$PWD/${tool[0]}" ;;
esac

work="$(mktemp -d)"
cleanup() {
  chmod -R u+w "$work" 2>/dev/null
  rm -rf "$work"
}
trap cleanup EXIT

failures=0
pass() { echo "PASS: $1"; }
fail() {
  echo "FAIL: $1"
  failures=$((failures + 1))
}

# runTool <home> <data-home> <env-state: unset|set> <env-value> <cwd> <name> args...
# Runs the tool with a controlled environment; stdout and stderr go to
# $work/<name>.out and $work/<name>.err; the exit status is returned.
runTool() {
  local home="$1" dataHome="$2" envState="$3" envValue="$4" cwd="$5" name="$6"
  shift 6
  mkdir -p "$home" "$cwd"
  if [ "$envState" = set ]; then
    (cd "$cwd" && env -u "$envName" HOME="$home" XDG_DATA_HOME="$dataHome" "$envName=$envValue" \
      "${tool[@]}" "$@" >"$work/$name.out" 2>"$work/$name.err")
  else
    (cd "$cwd" && env -u "$envName" HOME="$home" XDG_DATA_HOME="$dataHome" \
      "${tool[@]}" "$@" >"$work/$name.out" 2>"$work/$name.err")
  fi
}

# snapshot <dir> prints every path and every file checksum under dir, so two
# snapshots differ when anything was added, removed or changed.
snapshot() {
  if [ ! -e "$1" ]; then
    echo "absent"
    return
  fi
  (cd "$1" && find . | LC_ALL=C sort && find . -type f -exec cksum {} + | LC_ALL=C sort)
}

# onlyEntry <dir> <name> succeeds when dir holds exactly one entry, name.
onlyEntry() {
  local entries
  entries="$(cd "$1" && find . -mindepth 1 -maxdepth 1 | LC_ALL=C sort)"
  [ "$entries" = "./$2" ]
}

home="$work/home"
dataHome="$work/data"
store="$home/skills"
installed="$store/$skillName"
cwd="$work/cwd"

# 1. print-skill
printed="$work/printed.md"
if runTool "$home" "$dataHome" unset "" "$cwd" print print-skill; then
  cp "$work/print.out" "$printed"
  if [ -s "$printed" ] && grep -Eq "^name:[[:space:]]*[\"']?$skillName[\"']?[[:space:]]*$" "$printed"; then
    pass "print-skill exits 0 and writes a SKILL.md declaring name: $skillName"
  else
    fail "print-skill output is empty or does not declare name: $skillName"
  fi
  if [ ! -e "$dataHome" ] && [ -z "$(ls -A "$home")" ]; then
    pass "print-skill changes nothing on the filesystem"
  else
    fail "print-skill must not create, modify or remove anything (found entries under HOME or XDG_DATA_HOME)"
  fi
else
  fail "print-skill exited non-zero: $(head -c 300 "$work/print.err")"
  : >"$printed"
fi

# 2. install into a store that does not exist yet
if runTool "$home" "$dataHome" unset "" "$cwd" install install-skill; then
  if [ -f "$installed/SKILL.md" ] && cmp -s "$installed/SKILL.md" "$printed"; then
    pass "install-skill creates the store ~/skills and installs $skillName; SKILL.md matches print-skill byte for byte"
  else
    fail "install-skill exited 0 but ~/skills/$skillName/SKILL.md is missing or differs from print-skill output"
  fi
  if [ ! -e "$dataHome/skills" ]; then
    pass "install-skill does not write to the old default store \$XDG_DATA_HOME/skills"
  else
    fail "install-skill must install into ~/skills, not \$XDG_DATA_HOME/skills"
  fi
else
  fail "install-skill into an empty store exited non-zero: $(head -c 300 "$work/install.err")"
fi

# 3. nothing left behind (staging or set-aside directories)
if [ -d "$store" ] && onlyEntry "$store" "$skillName" && onlyEntry "$home" "skills"; then
  pass "install-skill leaves nothing but the skill in the store and nothing beside the store"
else
  fail "install-skill left extra entries in $store or its parent (staging not cleaned up?)"
fi

# 4. re-running with an identical copy installed is a no-op
before="$(snapshot "$store")"
if runTool "$home" "$dataHome" unset "" "$cwd" reinstall install-skill; then
  if [ "$before" = "$(snapshot "$store")" ]; then
    pass "re-running install-skill over an identical copy exits 0 and changes nothing"
  else
    fail "re-running install-skill over an identical copy changed the store"
  fi
else
  fail "re-running install-skill over an identical copy exited non-zero"
fi

# 5. a modified installed copy must be refused without --force
refusedStatus=0
if [ -f "$installed/SKILL.md" ]; then
  echo "local modification" >>"$installed/SKILL.md"
  before="$(snapshot "$store")"
  runTool "$home" "$dataHome" unset "" "$cwd" refuse install-skill
  refusedStatus=$?
  if [ "$refusedStatus" -ne 0 ] && [ "$before" = "$(snapshot "$store")" ]; then
    pass "install-skill over a modified copy is refused (exit $refusedStatus) and leaves it untouched"
  else
    fail "install-skill over a modified copy must be refused with a non-zero exit and leave the copy untouched (exit $refusedStatus)"
  fi
  if grep -q "$skillName" "$work/refuse.err"; then
    pass "the refusal message on stderr names the skill"
  else
    fail "the refusal must write an error to stderr naming the skill and the store path"
  fi
else
  fail "install-skill over a modified copy could not be tested: nothing was installed"
fi

# 6. --force and -f replace a modified copy
for forceFlag in --force -f; do
  if [ -f "$installed/SKILL.md" ]; then
    echo "local modification" >>"$installed/SKILL.md"
  fi
  if runTool "$home" "$dataHome" unset "" "$cwd" "force$forceFlag" install-skill "$forceFlag" &&
    cmp -s "$installed/SKILL.md" "$printed"; then
    pass "install-skill $forceFlag replaces a modified copy with the carried skill"
  else
    fail "install-skill $forceFlag did not replace a modified copy with the carried skill"
  fi
done

# 7. SM_DEFAULT_STORE_DIR set to an absolute path
envStore="$work/env-store"
envData="$work/env-data"
before="$(snapshot "$store")"
if runTool "$home" "$envData" set "$envStore" "$cwd" envabsolute install-skill &&
  [ -f "$envStore/$skillName/SKILL.md" ] && [ ! -e "$envData/skills" ] && [ "$before" = "$(snapshot "$store")" ]; then
  pass "install-skill honors an absolute $envName and does not write to ~/skills"
else
  fail "install-skill must install into \$$envName when it is set, not into ~/skills"
fi

# 8. SM_DEFAULT_STORE_DIR with a leading ~
tildeData="$work/tilde-data"
if runTool "$home" "$tildeData" set "~/tilde-store" "$cwd" envtilde install-skill &&
  [ -f "$home/tilde-store/$skillName/SKILL.md" ] && [ ! -e "$tildeData/skills" ] && [ "$before" = "$(snapshot "$store")" ]; then
  pass "install-skill expands a leading ~ in $envName to \$HOME"
else
  fail "install-skill must expand a leading ~ in $envName to \$HOME"
fi

# 9. SM_DEFAULT_STORE_DIR set but empty is an error, with no fallback
emptyData="$work/empty-data"
runTool "$home" "$emptyData" set "" "$cwd" envempty install-skill
failureStatus=$?
if [ "$failureStatus" -ne 0 ] && grep -q "$envName" "$work/envempty.err" && [ ! -e "$emptyData/skills" ] &&
  [ "$before" = "$(snapshot "$store")" ]; then
  pass "an empty $envName is an error naming the variable (exit $failureStatus) and writes nothing"
else
  fail "an empty $envName must fail with an error naming the variable and must not fall back to ~/skills"
fi

# 10. SM_DEFAULT_STORE_DIR relative is an error, with no fallback
relativeData="$work/relative-data"
relativeCwd="$work/relative-cwd"
runTool "$home" "$relativeData" set "relative/store" "$relativeCwd" envrelative install-skill
relativeStatus=$?
if [ "$relativeStatus" -ne 0 ] && grep -q "$envName" "$work/envrelative.err" &&
  [ ! -e "$relativeData/skills" ] && [ ! -e "$relativeCwd/relative" ] && [ "$before" = "$(snapshot "$store")" ]; then
  pass "a relative $envName is an error naming the variable and writes nothing"
else
  fail "a relative $envName must fail with an error naming the variable and write nothing"
fi

# 11. refused and failure use different exit statuses
if [ "$refusedStatus" -ne 0 ] && [ "$failureStatus" -ne 0 ] && [ "$refusedStatus" -ne "$failureStatus" ]; then
  pass "refused (exit $refusedStatus) and failure (exit $failureStatus) have distinct exit statuses"
else
  fail "refused (exit $refusedStatus) and failure (exit $failureStatus) must be distinct non-zero exit statuses"
fi

# 12. --dir DIR installs into DIR, beating SM_DEFAULT_STORE_DIR and the default
dirStore="$work/dir-store"
dirEnvStore="$work/dir-env-store"
if runTool "$home" "$dataHome" set "$dirEnvStore" "$cwd" dirabsolute install-skill --dir "$dirStore" &&
  [ -f "$dirStore/$skillName/SKILL.md" ] && cmp -s "$dirStore/$skillName/SKILL.md" "$printed" &&
  [ ! -e "$dirEnvStore" ] && [ "$before" = "$(snapshot "$store")" ]; then
  pass "install-skill --dir DIR installs into DIR, not into \$$envName or ~/skills"
else
  fail "install-skill --dir DIR must install into DIR, ahead of \$$envName and ~/skills: $(head -c 300 "$work/dirabsolute.err")"
fi

# 13. --dir with a leading ~ and with a relative path
if runTool "$home" "$dataHome" unset "" "$cwd" dirtilde install-skill --dir "~/dir-tilde" &&
  [ -f "$home/dir-tilde/$skillName/SKILL.md" ]; then
  pass "install-skill --dir expands a leading ~ to \$HOME"
else
  fail "install-skill --dir must expand a leading ~ to \$HOME"
fi
dirCwd="$work/dir-cwd"
if runTool "$home" "$dataHome" unset "" "$dirCwd" dirrelative install-skill --dir "rel-store" &&
  [ -f "$dirCwd/rel-store/$skillName/SKILL.md" ]; then
  pass "install-skill --dir takes a relative path from the current directory"
else
  fail "install-skill --dir must take a relative path from the current directory"
fi

# 14. an empty --dir is an error that writes nothing (never "the default store")
emptyDirData="$work/empty-dir-data"
runTool "$home" "$emptyDirData" unset "" "$cwd" dirempty install-skill --dir ""
emptyDirStatus=$?
if [ "$emptyDirStatus" -ne 0 ] && [ "$before" = "$(snapshot "$store")" ] && [ ! -e "$emptyDirData" ]; then
  pass "install-skill --dir with an empty value is an error (exit $emptyDirStatus) and writes nothing"
else
  fail "install-skill --dir with an empty value must fail and write nothing, not fall back to the default store"
fi

if [ "$failures" -gt 0 ]; then
  echo "$failures check(s) failed"
  exit 1
fi
echo "all checks passed"
