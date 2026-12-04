# Skill-aware tools guide Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship, inside the carried `using-skills-mapper` skill, a language-neutral guide for building tools that carry and install their own skill, plus a bash conformance script that verifies any such tool.

**Architecture:** Two new files under `skill/using-skills-mapper/references/`, embedded automatically by the existing `//go:embed all:using-skills-mapper`. Go tests in package `skill` build the real `sm`, run the script against it (must pass) and against two broken bash stub tools (must fail).

**Tech Stack:** bash (script), Go tests via `make run-tests`.

**Spec:** `docs/superpowers/specs/2026-12-04-skill-aware-tools-guide-design.md`

## Global Constraints

- Script invocation: `bash <path>/check-install-skill.sh <tool-command> <skill-name>`; exit 0 only when every check passes; one `PASS:`/`FAIL:` line per check.
- Script is hermetic: temp `HOME`, `XDG_DATA_HOME`; `SM_DEFAULT_STORE_DIR` unset unless a check sets it; temp dir removed on exit.
- Store resolution rules verbatim from `SKILLS-DIRECTORY-SPEC.md` v0.3 §3.
- `SKILL.md` description must stay at most 1024 characters.
- No change to `internal/carried` or any install/print code.
- Build and test only through `make`.

## Review Focus

1. A tool command containing spaces/args (e.g. `python3 tool.py`): script must word-split the command deliberately. Covered by the bash stub tests (invoked as `bash <stub>`).
2. A tool that returns the same non-zero code for refused and failure: must FAIL the distinct-status check. Covered by stub 1 indirectly; add an explicit assertion in Task 1.
3. Skill name containing regex metacharacters: names are `[a-z0-9-]` only; script validates the argument against that pattern and exits 2 on misuse.
4. `print-skill` output with trailing newline differences: byte-exact compare via files, not `$(...)` (which strips newlines).
5. Leftover staging dirs: checked by listing store and store parent after each install.

---

### Task 1: Conformance script with tests

**Files:**
- Create: `skill/using-skills-mapper/references/check-install-skill.sh`
- Test: `skill/conformance_test.go`

- [ ] **Step 1: Write failing tests** (`package skill`):
  - `TestCheckScript_PassesForSm`: build `./cmd/sm` via `go build` into a temp dir (go binary from `runtime.GOROOT()`), run `bash references/check-install-skill.sh <sm> using-skills-mapper`; expect exit 0, no `FAIL:` line.
  - `TestCheckScript_FailsWhenNoRefusal`: bash stub whose `install-skill` always overwrites; expect non-zero and a `FAIL:` line mentioning refus.
  - `TestCheckScript_FailsWhenEnvIgnored`: bash stub that refuses correctly but always installs under XDG; expect non-zero and a `FAIL:` line mentioning `SM_DEFAULT_STORE_DIR`.
  - `TestCheckScript_UsageErrors`: no args or a bad skill name exits 2.
- [ ] **Step 2:** `make run-tests` → FAIL (script missing).
- [ ] **Step 3:** Write the script implementing the checks listed in the design doc.
- [ ] **Step 4:** `make run-tests` → PASS.

### Task 2: Guide and SKILL.md wiring

**Files:**
- Create: `skill/using-skills-mapper/references/building-skill-aware-tools.md`
- Modify: `skill/using-skills-mapper/SKILL.md` (description + new section)
- Test: `skill/conformance_test.go`

- [ ] **Step 1: Failing tests**
  - `TestSkillDescriptionWithinLimit`: frontmatter description ≤ 1024 chars and contains `install-skill`.
  - `TestSkillLinksReferences`: `SKILL.md` mentions `references/building-skill-aware-tools.md` and `references/check-install-skill.sh`; both exist in `FS`; guide links the two spec URLs and mentions `SM_DEFAULT_STORE_DIR`.
- [ ] **Step 2:** `make run-tests` → FAIL.
- [ ] **Step 3:** Write guide and SKILL.md changes per design.
- [ ] **Step 4:** `make run-tests`, `make lint`, `make build` → PASS. Also `sm install-skill` into a temp store and confirm the references are installed.
