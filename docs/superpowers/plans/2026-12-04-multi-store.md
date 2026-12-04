# Multiple stores and `SM_DEFAULT_STORE_DIR` Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let `sm` read skills from the default store plus any number of extra stores declared in `agents.toml` `[store]`, and let `SM_DEFAULT_STORE_DIR` relocate the default store for `sm`, `ms`, and `install-skill`.

**Architecture:** `store.DefaultPath()` gains the env-var rule so every caller agrees. `agents.Load` parses `[store]` into `Config.Stores`. The CLI resolves an ordered store list (`--store` alone, else default + extras), validates it, and passes `[]string` where it passed one `storeDir`; a new `store.EnumerateStores` merges listings and refuses duplicate skill names. State is unchanged.

**Tech Stack:** Go stdlib, `github.com/BurntSushi/toml`. Build/test only through `make` (`make build`, `make run-tests`, `make lint`).

**Spec:** `docs/superpowers/specs/2026-12-04-multi-store-design.md`

## Global Constraints

- Env var name: `SM_DEFAULT_STORE_DIR`. Precedence: `--store DIR` > `SM_DEFAULT_STORE_DIR` > `$XDG_DATA_HOME/skills`.
- `SM_DEFAULT_STORE_DIR` set but empty, or relative after `~` expansion, is an error.
- `--store DIR` means only `DIR` is read; `[store]` and `SM_DEFAULT_STORE_DIR` are ignored.
- `[store]` keys are ignored; values expand via `agents.Expand` (same rules as agent dirs).
- Duplicate conforming skill name across stores is an error naming both paths; nothing is changed.
- Missing/unreadable extra store is an error; two stores that overlap (equal or nested, after symlink resolution) is an error.
- Store order: default (or `--store`) first, then extras sorted by resolved path.
- Never run `go` directly; use `make`. No skipped tests. No emoji. Comments explain why.
- Every test helper that sets `XDG_DATA_HOME` must also unset `SM_DEFAULT_STORE_DIR` (`t.Setenv(name, "")` then `os.Unsetenv(name)`) so a developer's shell cannot leak in.

## Review Focus

1. A skill conforming in store A and unusable (broken `SKILL.md`) under the same name in store B: must be an error (ambiguous which is meant), not a silent link to A. Test in Task 1.
2. An extra store that is a symlink to the default store: overlap error, not a duplicate-name error per skill. Test in Task 3.
3. `SM_DEFAULT_STORE_DIR` with `~/x`: expands to home. Test in Task 1.
4. `sm sync` when an extra store is missing (unmounted share): no agent change, state file byte-identical. Test in Task 3.
5. A skill moving from the default store to an extra store between syncs: link repointed (`~1`), not removed and recreated. Test in Task 3.

---

### Task 1: store package — env-aware default, multi-store enumeration, overlap check

**Files:**
- Modify: `internal/store/store.go`
- Test: `internal/store/store_test.go`

**Interfaces:**
- Produces:
  - `const DefaultStoreEnv = "SM_DEFAULT_STORE_DIR"`
  - `func DefaultPath() (string, error)` — env rule then XDG rule.
  - `type StoreListing struct { Dir string; Listing Listing }`
  - `func EnumerateStores(storeDirs []string) (merged Listing, perStore []StoreListing, err error)` — enumerates each in order; first enumerate error returned as-is; merged `Skills` sorted by name, `Warnings` concatenated in store order, `Unusable` sorted union (deduped). Duplicate-name error: `skill %q is in more than one store: %s and %s`. A name that is a Skill in one store and Unusable in another is also that error. Two Unusable entries sharing a name are not an error.
  - `func RequireDistinct(storeDirs []string) error` — inputs already resolved; error `stores %s and %s overlap` via `pathutil.Overlaps`.

- [ ] **Step 1: Write failing tests**
  - `TestDefaultPath_EnvOverridesXDG`: env `/x/store` → `/x/store`.
  - `TestDefaultPath_EnvTildeExpanded`: HOME=/h, env `~/s` → `/h/s`.
  - `TestDefaultPath_EnvEmptyIsError`, `TestDefaultPath_EnvRelativeIsError`: error mentions `SM_DEFAULT_STORE_DIR`.
  - Existing `TestDefaultPath_*` unset the env first.
  - `TestEnumerateStores_Merges`: A{alpha}, B{beta} → names [alpha beta], perStore counts 1/1, Dirs in input order.
  - `TestEnumerateStores_DuplicateIsError`: A{alpha}, B{alpha} → error contains both store skill paths.
  - `TestEnumerateStores_SkillVersusUnusableIsError`: A{alpha valid}, B{alpha bad manifest} → error.
  - `TestEnumerateStores_MissingStoreIsError`.
  - `TestRequireDistinct`: equal → error; nested → error; siblings → nil.
- [ ] **Step 2:** `make run-tests` → new tests FAIL (undefined).
- [ ] **Step 3:** Implement. `DefaultPath` uses `os.LookupEnv`, `pathutil.ExpandTilde`, `filepath.IsAbs`, `filepath.Clean`.
- [ ] **Step 4:** `make run-tests` → PASS.
- [ ] **Step 5:** Commit `feat(store): SM_DEFAULT_STORE_DIR and multi-store enumeration`.

### Task 2: agents.toml `[store]` table

**Files:**
- Modify: `internal/agents/agents.go`
- Test: `internal/agents/agents_test.go`

**Interfaces:**
- Produces: `Config.Stores []string` (expanded, absolute, cleaned, sorted, as written — not symlink-resolved). `WriteStarter` output gains a commented `[store]` block before `[agents]`.

- [ ] **Step 1: Write failing tests**
  - `TestLoad_StoreTable`: `[store]\nstore1="~/a"\nstore2="/b"` → Stores `[/b, <home>/a]` sorted.
  - `TestLoad_StoreWrongShape`: `store = 5` → error contains `"store" must be a table`.
  - `TestLoad_StoreRelativeIsError`, `TestLoad_StoreUndefinedVarIsError`.
  - `TestLoad_UnknownKeyMentionsStore`: `[stores]` → error mentions `[store]`.
  - `TestWriteStarter_IncludesStoreExample`: file contains `# [store]` and `SM_DEFAULT_STORE_DIR`.
- [ ] **Step 2:** `make run-tests` → FAIL.
- [ ] **Step 3:** Add `Store map[string]string \`toml:"store"\`` to `fileFormat`; shape check mirrors the `agents` one; unknown-key message: `(agents are declared under [agents], extra stores under [store])`. Starter text:
  ```
  # Extra folders sm reads skills from, in addition to the default store
  # ($SM_DEFAULT_STORE_DIR, else $XDG_DATA_HOME/skills). Keys are labels only.
  # Ignored when --store is given.
  # [store]
  # store1 = "~/team-skills"
  ```
- [ ] **Step 4:** `make run-tests` → PASS.
- [ ] **Step 5:** Commit `feat(agents): parse [store] table`.

### Task 3: sm CLI uses the store list

**Files:**
- Modify: `internal/cli/cli.go`, `internal/cli/options.go`, `internal/cli/sync.go`, `internal/cli/status.go`, `internal/cli/map.go`, `internal/cli/clean.go`
- Test: `internal/cli/e2e_helpers_test.go` (unset env in `newEnv`), new `internal/cli/multistore_test.go`

**Interfaces:**
- Consumes: Task 1, Task 2.
- Produces:
  - `func resolveStores(cfg agents.Config, storeFlag string) ([]string, error)` in `options.go` — flag set: `[ResolveExisting(Abs(flag))]`; else `[ResolveExisting(DefaultPath())] + ResolveExisting(each cfg.Stores)` with extras sorted by resolved path; then `store.RequireDistinct`. Replaces `resolveStore` in `map.go`.
  - `overrideAgents(storeDirs []string, cfg, agentHomeFlag)` / `applyOverrides(...)` — no longer take `storeFlag`; overlap check runs against every store.
  - `resolvedPaths.storeDirs []string`; `doSync(cfg, storeDirs []string, ...)`; `doStatus(cfg, storeDirs []string, ...)`; `refuseEmptyStore(..., storeDirs []string, ...)` message prints stores joined by `, ` and says `stores ... have no skills` when more than one.
  - `doSync` / `runMap`: `store.EnumerateStores`, then `RequireNotWorldWritable` for each dir.
  - Status output: one `store: N skills (DIR)` line per store followed by that store's warnings.
  - All `--store` flag help strings: `use only this skills store; ignores [store] in agents.toml and $SM_DEFAULT_STORE_DIR`.
- `clean` reads no stores' skills; it only needs `storeDirs` for the overlap check (keep behavior: pass resolved list).

- [ ] **Step 1: Write failing e2e tests** in `multistore_test.go` (helpers from `e2e_helpers_test.go`):
  - `TestMultiStore_SyncLinksFromAllStores`: default{alpha}, extra{beta} in `[store]` → both linked into claude dir, links point into respective stores.
  - `TestMultiStore_DuplicateRefusesAndChangesNothing`: same name in both → exit 1, stderr names both paths, state file absent/unchanged.
  - `TestMultiStore_StoreFlagIgnoresExtras`: `--store X` → only X's skills linked; extra's skill not linked.
  - `TestMultiStore_EnvSelectsDefault`: `SM_DEFAULT_STORE_DIR=D` → D's skills linked; XDG store's not.
  - `TestMultiStore_StoreFlagBeatsEnv`.
  - `TestMultiStore_MissingExtraIsErrorNoChange` (Review Focus 4).
  - `TestMultiStore_ExtraSymlinkToDefaultIsOverlapError` (Review Focus 2).
  - `TestMultiStore_SkillMovesBetweenStoresIsRepointed` (Review Focus 5): summary contains `~1`.
  - `TestMultiStore_StatusPrintsEachStore`: two `store:` lines, default first.
  - `TestMultiStore_MapSelectsFromExtra`: `sm map <dir> beta` with beta only in extra → linked.
  - `TestMultiStore_AgentOverlapsExtraIsError`.
  - `TestMultiStore_EmptyEnvIsError`: `SM_DEFAULT_STORE_DIR=""` → exit 1, stderr mentions the var.
- [ ] **Step 2:** `make run-tests` → new tests FAIL; existing pass.
- [ ] **Step 3:** Implement the interface changes above; update existing call sites/tests that call internal signatures (`source_identity_internal_test.go` etc.) only as needed to compile.
- [ ] **Step 4:** `make run-tests` and `make lint` → PASS.
- [ ] **Step 5:** Commit `feat(sm): read [store] extras and SM_DEFAULT_STORE_DIR`.

### Task 4: ms and install-skill honor the env var

**Files:**
- Modify: `internal/mscli/mscli.go` (help text), test helpers in `internal/mscli/*_test.go` and `internal/carried/carried_test.go` (unset env)
- Test: `internal/mscli/mscli_test.go`, `internal/carried/carried_test.go`

**Interfaces:** Consumes `store.DefaultPath` (already called by both; no code change beyond help).

- [ ] **Step 1: Failing tests**
  - `TestMs_DefaultDestinationHonorsEnv`: ms ingest with no dest and env D → skill lands in D.
  - `TestInstall_HonorsEnv` (carried): install writes to `D/using-skills-mapper`.
  - `TestMs_HelpMentionsEnv`: help output contains `SM_DEFAULT_STORE_DIR`.
- [ ] **Step 2:** `make run-tests` → help test FAILs (others may pass already via Task 1; keep them as guards).
- [ ] **Step 3:** ms help `dest` line: `destination store (default: $SM_DEFAULT_STORE_DIR, else $XDG_DATA_HOME/skills)`; sm usage/install-skill line likewise.
- [ ] **Step 4:** `make run-tests` → PASS.
- [ ] **Step 5:** Commit `feat(ms): default store honors SM_DEFAULT_STORE_DIR`.

### Task 5: Docs and specs

**Files:**
- Modify: `README.md`, `docs/DESIGN.md`, `skill/using-skills-mapper/SKILL.md` (and any reference files under it that describe `--store`)

- [ ] **Step 1:** README: new section "Multiple stores and the default store location" (precedence list, `[store]` example, duplicate/missing/overlap errors, mermaid diagram showing several stores feeding sync), add to TOC, update the overview diagram, and in the `--store DIR` section state explicitly: **`--store DIR` reads only DIR; `[store]` entries and `SM_DEFAULT_STORE_DIR` are ignored for that run.** Update the `status` sample output note.
- [ ] **Step 2:** DESIGN.md: Scope, Configuration (`[store]`, unknown keys), Commands table `--store` wording, sync/map/status steps, Store enumeration (merge + duplicate rule), `ms` default destination; same explicit `--store` statement.
- [ ] **Step 3:** Carried SKILL.md: same rules, concise.
- [ ] **Step 4:** `make run-tests` (carried skill tests may check content) and `make build` → PASS.
- [ ] **Step 5:** Commit `docs: document [store] extras and SM_DEFAULT_STORE_DIR`.
