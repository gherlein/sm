# Multiple stores and `SM_DEFAULT_STORE_DIR` — design

## Intent

Users keep their master skills in more than one place (a personal folder, a
team checkout, a mounted share). `sm` should read all of them as one logical
store, configured once in `agents.toml`, and the default store's location
should be settable from the environment without passing `--store` on every
command.

## Behavior

### Default store

The **default store** is the one store every tool writes to (`ms` ingest,
`sm install-skill`, `ms install-skill`) and `sm` always reads. Resolved by
precedence:

1. `--store DIR`, when given (on tools that take it)
2. else `$SM_DEFAULT_STORE_DIR`, when set
3. else `$XDG_DATA_HOME/skills` (`~/.local/share/skills`)

`SM_DEFAULT_STORE_DIR` set but empty, or relative, is an error (not treated as
unset). A leading `~` is expanded. `sm`, `ms`, and the carried-skill installer
all resolve the default store through the same function, so they always agree.

### Extra stores — `[store]` in `agents.toml`

```toml
[store]
store1 = "~/skills"
store2 = "/mnt/team/skills"

[agents]
claude-code = "~/.claude/skills"
```

- Any number of entries; **keys are ignored** (labels only, e.g. `store1`,
  `store2`). Values expand like agent paths (`~`, `$VAR`; undefined or empty
  variable is an error; must be absolute).
- Extra stores are **read-only sources** for `sm sync`, `sm status`, and
  `sm map`. Nothing writes to them.
- They are read **in addition to** the default store.
- `ms` does not read `[store]`; it writes only to the default store.

### `--store DIR` means "only this store"

When `--store DIR` is given, `DIR` is the **only** store read for that run;
`[store]` entries are ignored. (`SM_DEFAULT_STORE_DIR` is also ignored, per the
precedence above.) This preserves the existing "try another library"
workflow (`sm sync --store ~/alt-skills --agent-home ~/trial-home`).

### Merging and errors (strict)

- The effective store set = default store + every `[store]` value (or just
  `DIR` under `--store`), each symlink-resolved.
- **Duplicate skill name across stores is an error.** `sync`, `status`, and
  `map` refuse and name both store paths. Nothing is changed.
- A configured `[store]` folder that does not exist or cannot be read is an
  error (an unmounted share must not silently prune links).
- An entry resolving to a directory already in the set (the default store or
  another entry) is the same store and is read once. One store nested inside
  another is an error. (Revised 2026-12-04: the same folder listed twice was
  first an error; the user ruled it should simply be read once.)
- Existing per-store rules apply to each store: world-writable refusal,
  enumeration/conformance warnings, and the "agent directory must not overlap
  a store" check.
- The empty-store guard (`--allow-empty`) applies to the **union**: sync
  refuses only if no store yields any skill and entries are recorded.

### State

Unchanged. Each link/copy record already maps skill name to the absolute store
skill path, so links into different stores coexist; a skill that moves from
one store to another is repointed by the existing reconcile.

### Output

`sm status` prints one `store:` line per store (count and path), default store
first, then extras sorted by path; warnings follow each line as today.

### `sm init`

The starter `agents.toml` gains a commented-out `[store]` example.

## Approaches considered

- **Default + `[store]` extras, env var picks the default (chosen).** Keeps a
  single write target, zero change for existing setups.
- `[store]` replaces the default: would force `--store` on every `ms` run once
  more than one store is configured. Rejected.
- Ordered precedence (first store wins on duplicates): needs an array since
  TOML tables are unordered; silently shadows skills. Rejected in favor of a
  hard error on duplicates.

## Docs and specs to update

- `README.md`: new section on `[store]` and `SM_DEFAULT_STORE_DIR`, the
  precedence list, and an explicit statement that `--store DIR` ignores
  `[store]` and the env var; update the `--store` section and diagram.
- `docs/DESIGN.md`: Scope ("Global store"), Configuration (`[store]` table,
  unknown-key rule), Commands table, `sync`/`map`/`status` steps, Store
  enumeration (multi-store merge, duplicate error), `ms` section (default
  store resolution).
- `skill/` carried `using-skills-mapper` SKILL.md: same rules.
- Flag help text: `--store` description ("use only DIR; ignores [store] and
  SM_DEFAULT_STORE_DIR").

## Left to the builder

Exact error message wording; package placement of the shared default-store
resolver (likely `internal/store`); test layout following existing patterns.
