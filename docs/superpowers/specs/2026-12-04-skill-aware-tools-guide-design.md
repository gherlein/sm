# Guide for building skill-aware tools — design

## Intent

Every tool, in any language, should carry its own skill and install it the
way the specs define (including `SM_DEFAULT_STORE_DIR`). A per-language library
helps only one ecosystem; instructions an agent can follow work for all of
them. The `using-skills-mapper` skill that `sm`/`ms` carry gains a bundled
guide that teaches an agent building a tool how to make it conform, plus a
language-neutral check script that proves it did.

## Approaches considered

- **Bundled reference inside `using-skills-mapper` (chosen).** Shipped by
  `sm install-skill` with no new mechanism; the main `SKILL.md` stays small.
  Cost: the skill's scope widens, so its description must say so.
- Separate skill in the `skill-embedding-standard` repo: cleaner scope, but
  users must fetch it separately and `sm` does not carry it (one binary
  carries exactly one skill).
- Per-language library (Go package): rejected, helps only one language.

## What gets built

1. **`skill/using-skills-mapper/references/building-skill-aware-tools.md`** —
   language-neutral, ordered checklist an agent follows. The specs
   (`SKILL-INSTALL-SPEC.md` v0.6, `SKILLS-DIRECTORY-SPEC.md` v0.3, linked by
   URL) stay normative; the guide condenses them:
   - Skill source layout in the tool's repo (`skill/<name>/SKILL.md`, name
     equals frontmatter `name`, self-contained).
   - Carrying it in the artifact, with a short per-language table (Go
     `//go:embed all:<name>` from one level up; Rust `include_dir!`; Python
     package data via `importlib.resources`; Node files listed in the package
     plus `__dirname`; anything else: package the files beside the binary).
   - Store resolution exactly per spec: `$SM_DEFAULT_STORE_DIR` (expand
     leading `~`, must be absolute, empty/relative is an error with no
     fallback), else `$XDG_DATA_HOME/skills` (unset/empty/relative ignored),
     else `$HOME/.local/share/skills`.
   - `install-skill`: create store if missing; stage in the parent of the
     resolved store under a dot-prefixed unpredictable name, rename into
     place; equivalence check (same file set and bytes) gives no-op / refused /
     `--force` replace; write only its own directory; no config, network or
     credentials.
   - `print-skill`: exact `SKILL.md` bytes to stdout, nothing else.
   - Exit statuses: success 0, refused and failure distinct non-zero values,
     documented in `--help`; errors on stderr.
   - "Done" means the check script passes.
2. **`skill/using-skills-mapper/references/check-install-skill.sh`** — bash,
   run as `bash <path> <tool-command> <skill-name>` (install writes bundled
   files `0644`, so it is never executed directly). Hermetic: temp `HOME`,
   `XDG_DATA_HOME`, unset `SM_DEFAULT_STORE_DIR`. Checks, each printing
   PASS/FAIL, exit 0 only if all pass:
   - `print-skill` exits 0, stdout non-empty with frontmatter `name: <skill>`.
   - `install-skill` into a missing store exits 0; `<store>/<skill>/SKILL.md`
     equals `print-skill` output byte for byte.
   - Re-run exits 0 and changes nothing.
   - After editing the installed copy: exits non-zero (refused), copy
     untouched; refused status differs from the failure status observed below.
   - `install-skill --force` exits 0 and restores the original.
   - No leftover entries in the store or its parent other than the skill and
     the store itself.
   - `SM_DEFAULT_STORE_DIR=<abs dir>` installs there and not under XDG.
   - `SM_DEFAULT_STORE_DIR=~/<dir>` installs under `$HOME/<dir>`.
   - `SM_DEFAULT_STORE_DIR=""` and `=relative` each exit non-zero with
     stderr naming the variable, and write nothing.
3. **`SKILL.md` changes** — description extended (stays under the 1024-char
   limit) with "or building a tool that carries and installs its own skill
   (install-skill/print-skill, sm-aware tools)"; a short "Building a
   skill-aware tool" section pointing to both reference files, noting they
   exist only after `install-skill` (not via `print-skill`) and linking the
   spec for agents that only have the printed `SKILL.md`.

## Tests (in sm, run by `make run-tests`)

- The script passes against the real `sm` binary (built in the test into a
  temp dir), proving the script and `sm` agree.
- The script fails against two deliberately broken fake tools (small shell
  stubs): one that overwrites without refusing, one that ignores
  `SM_DEFAULT_STORE_DIR`. Proves the script catches violations.
- Existing carried-skill tests keep passing with the new bundled files
  (install/equivalence cover the whole tree).

## Non-goals

- No library in any language. No change to install/print code in `sm`.
- The guide does not restate the whole spec; the spec remains authoritative.

## Left to the builder

Exact prose; per-language snippet details; script internals and message
wording.
