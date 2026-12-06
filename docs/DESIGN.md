# skills-mapper (`sm` and `ms`) — DESIGN

- **Status:** implemented (0.4).
- **Date:** 2026-10-20; multiple stores and `SM_DEFAULT_STORE_DIR` added
  2026-12-04 (design:
  [`superpowers/specs/2026-12-04-multi-store-design.md`](superpowers/specs/2026-12-04-multi-store-design.md));
  **0.4 redesign 2026-12-06**: JSON config files chosen with `--config` (each
  one a profile with its own ledger), `sources` / `dests` / `skills`, the
  default store moved to `~/skills`, state moved to
  `~/.local/state/skills-mapper/`, `install-skill --dir`, and `sm migrate`.
  `sm map`, `sm unmap`, `agents.toml`, `profiles/*.toml`, `--store`,
  `--agent-home` and `--copy` were removed (see
  [Migration from 0.3](#migration-from-03-agentstoml)).

See [`../VISION.md`](../VISION.md) for the problem and solution,
[`SKILLS-DIRECTORY-SPEC.md`](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILLS-DIRECTORY-SPEC.md) for the
agent-neutral store this design consumes, and [`../README.md`](../README.md)
for the user-facing reference (the flags and the user-visible messages quoted
here are listed there, in the command reference and Troubleshooting sections).

## Purpose

`sm` places skills from one or more **source folders** into each **dest** (an
agent's proprietary skills directory, or any folder), as symlinks or as real
copies, and keeps those placements reconciled. It is the transition tool that
serves one library of skills to every agent until agents read a store
directly.

`sm` does **not** populate the sources and does **not** fetch anything. Skills
arrive in a source folder by a producer's means (a `git clone`, a `.deb`, a
binary writing its embedded `SKILL.md` with `install-skill`, or `ms`); `sm`'s
only job is **sources → dests**.

What to place where is described by a **config**: a JSON file naming the
`sources`, the `dests`, and optionally the only `skills` to place. The default
config, `~/.config/skills-mapper/config.json`, normally fans every skill out
into every agent. Any other config, chosen with `--config`, is a **profile**: a
named set of skills placed into its own dests (a one-shot sub-agent's working
directory, a container's home, a team folder). Every config has its **own
ledger**, so a run with one config never acts on what another config placed.

`ms` is the companion binary for the opposite direction: a one-off ingest of the
skills an agent already has into the store (see [`ms`](#ms--ingest-into-the-store)).

## Scope

- **Sources.** A config reads the folders in its `sources` list. Without
  `sources` it reads the **default store** (`$SM_DEFAULT_STORE_DIR` when set,
  else `~/skills`) and the **legacy store** `$XDG_DATA_HOME/skills` (the default
  of releases before 0.4, where tools built then still install), skipping
  either when it does not exist. See [Sources](#sources-and-the-default-store).
- **Dests.** User-global directories named in the config; a dest is any
  absolute directory that is not `$HOME` or an ancestor of it.
- **Linux and macOS.** Linux is tested; macOS builds but is untested. Symlink
  placement by default, and **copy mode** per dest (`"copy": true`) that
  materializes real directories for sandbox and container homes a symlink
  cannot reach into.
- **Windows is untested and unsupported.** The packages compile there (the
  Unix-only ownership check, lock and state-directory tightening have no-op
  stubs), but symlink mode needs extra privileges and nothing is tested.

## Non-goals (deliberate)

- **No store population by `sm`.** `sm` never writes a skill into the store.
- **No fetching.** No clone cache, no `git pull`, no source manifest (see
  [Removed from the earlier design](#removed-from-the-earlier-design)).
- **No transformation.** Placement only; the files are already standard.
- **No plugin *format* support.** No agent's plugin or registry format is read
  or bridged. `ms` does extract the standard skill folders it finds inside
  plugin trees (for example `~/.claude/plugins/...`), and flags them as
  third-party.
- **No project scope** in v1.

## Core model

`sm sync [--config C]` runs these steps for one config:

1. **enumerate** — list the conforming skill directories in every source and
   merge them by name (a name in two sources is an error); with a `skills`
   list, select exactly those names (an unknown or unusable name is an error).
2. **adopt** — move identity-verified records from other spellings of a
   dest's directory to the spelling the config uses now.
3. **guard** — refuse sources with no skills that would prune everything
   recorded.
4. **plan and apply** — per dest, create the missing entries, repoint or
   refresh the owned ones, remove owned entries no longer wanted; never touch
   anything `sm` cannot identify as its own.
5. **save the ledger** — this config's own, atomically.

```mermaid
flowchart TD
    C["config<br/>--config NAME|PATH, default config.json<br/>validated, aliases collapsed"] --> SR
    SR["sources<br/>listed, or default store + legacy store"] --> EN["enumerate and merge<br/>skills + unusable entries"]
    EN --> SEL["select the skills list<br/>(when given)"]
    SEL --> LK["take the shared lock<br/>(not in dry run)"]
    LK --> LD["load this config's ledger<br/>version 1 only"]
    LD --> AD["adopt alias records<br/>(identity-verified)"]
    AD --> GU{"sources have no skills<br/>and entries recorded?"}
    GU -- "yes, no --allow-empty" --> RF["refuse, exit 1"]
    GU -- "no" --> PL["plan per dest<br/>identity-based"]
    PL --> AP["apply: link or copy,<br/>repoint/refresh, remove owned"]
    AP --> SV["save the ledger atomically"]
```

There is no collision/resolve step: each flat source (one directory per skill)
makes a skill name unique within it, and a name found in more than one source is
refused outright rather than resolved by precedence.

## Sources and the default store

```mermaid
flowchart LR
    F{"config lists sources?"} -- "yes" --> O["sources = the list<br/>(each must exist)"]
    F -- "no" --> E{"SM_DEFAULT_STORE_DIR set?"}
    E -- "yes" --> D1["default = $SM_DEFAULT_STORE_DIR"]
    E -- "no" --> D2["default = ~/skills"]
    D1 --> M["sources = [default, $XDG_DATA_HOME/skills]<br/>(missing ones skipped)"]
    D2 --> M
```

- **Default store.** The one folder every tool agrees to write to: `ms`,
  `sm install-skill`, `ms install-skill` and every skill-aware tool's
  `install-skill`. Resolved by `store.DefaultPath`: `$SM_DEFAULT_STORE_DIR` when
  set (a leading `~` is expanded), else `~/skills`. A set but empty or relative
  `SM_DEFAULT_STORE_DIR` is an error (`SM_DEFAULT_STORE_DIR is set but empty`,
  `SM_DEFAULT_STORE_DIR="<x>" is not an absolute path`), because the user named
  it on purpose and silently falling back would write or read the wrong store.
  `install-skill --dir DIR` and `ms <source> DIR` write elsewhere for one run.
- **Legacy store.** `$XDG_DATA_HOME/skills` (`~/.local/share/skills`), the
  default store before 0.4 (`store.LegacyPath`). Tools built against the old
  contract still install there, so a config without `sources` reads it too.
- **Default sources.** A config without a `sources` key reads the default store
  then the legacy store (`store.DefaultSources`). A default source that does not
  exist is skipped; when **none** exists, `sync` refuses (`no source folder
  exists (looked in <a>, <b>); create <a>, or add "sources" to <config>; no
  changes made`, exit `1`) and `status` warns and prints `source: none`.
- **Listed sources.** A `sources` list replaces the defaults entirely: only the
  listed folders are read, in list order. Each must exist; a missing or
  unreadable one fails the run before any dest is touched (an unmounted share
  must not look like a store whose skills were deleted). An empty list is an
  error. A folder `install-skill --dir` or `ms` wrote to is read only once it is
  listed here; that is the whole contract between writers and `sm`.
- **Order.** List order (defaults: default store first). Order affects only
  `status` output and which path an error names first; it never decides which
  skill wins.
- **Validation.** Every source is symlink-resolved. A source that resolves to a
  folder already in the list is read once. Two sources where one is nested in
  the other are refused (`stores <a> and <b> overlap; each store must be a
  separate directory`). A name that is a skill in two sources, or a skill in one
  and an unusable entry in another, is refused (`skill "<name>" is in more than
  one store: <path> and <path>; keep it in one store only`); the same unusable
  name in two sources is not, since nothing would be placed for it. Each source
  is checked for being world-writable, and no dest may overlap any source.
- **Ledgers are unchanged by sources.** Records map each name to an absolute
  source skill path, so links into different sources coexist, and a skill moved
  from one source to another is repointed by ordinary reconcile.

## Configuration — config files and `--config`

A config is a JSON file:

```json
{
  "sources": ["~/skills", "~/team-skills"],
  "dests": [
    { "name": "claude-code", "dir": "~/.claude/skills" },
    { "name": "worker", "dir": "~/agent-homes/worker/.claude/skills", "copy": true }
  ],
  "skills": ["rebuild", "test-runner"]
}
```

| Key | Required | Meaning |
| --- | --- | --- |
| `sources` | no | Folders to read skills from, in order. Absent: the default sources (see above). Present but empty: error. |
| `dests` | yes (may be `[]`) | Where to place skills. `dir` is required; `name` defaults to `dir` as written and must be unique; `copy: true` places real copies instead of symlinks. |
| `skills` | no | The only skills to place. Absent: every skill in the sources. Present but empty: error. A name listed twice is warned about and used once. |

**Which config.** Every command that reads a config takes `--config VALUE`:

- no flag: the default config, `$XDG_CONFIG_HOME/skills-mapper/config.json`
  (`~/.config/skills-mapper/config.json`; a relative `XDG_CONFIG_HOME` is
  ignored);
- a value containing `/` or `\`, or ending in `.json`: a path (`~` expanded,
  a relative path taken from the current directory);
- anything else: a name, `$XDG_CONFIG_HOME/skills-mapper/<name>.json`. A name
  may not start with `.`.

So `sm sync --config review` reads `~/.config/skills-mapper/review.json`, and
`sm sync --config ./ci/skills.json` reads that file. A config that lists a few
`skills` and one dest is what earlier releases called a profile plus `sm map`.

**Values.** Directories expand a leading `~` and `$VAR` / `${VAR}`. The `~` is
recognised on the value as written, and variables are expanded on the
remainder, so a `~` that comes out of a variable's value stays literal (and the
result is then rejected as not absolute). A variable that is unset **or set to
the empty string** is an error (`undefined or empty environment variable $X in
"..."`), and the result must be absolute. An unknown dest name is valid: the
value is the directory, and there is no registry lookup at sync time.

The file is validated strictly so a mistake fails loudly instead of placing the
wrong thing:

- **Strict JSON.** An unknown key (`json: unknown field "dest"`), a value of the
  wrong type, or anything after the top-level object is an error. The
  `(run 'sm init' or 'sm probe' to create it)` hint is printed only when the
  file does not exist.
- **No over-broad dests.** `/`, `$HOME`, and any ancestor of `$HOME` are
  refused. The check runs on the expanded value at load time and again on the
  symlink-resolved directory against the resolved home, so a symlink alias of
  home cannot slip through.
- **No overlap with any source.** A dest directory that equals, lies inside, or
  contains any (resolved) source is refused (`dest <name>: directory "<dir>"
  overlaps the source "<src>"`).
- **Aliases collapse.** Dests are processed in name order; a later dest whose
  directory resolves to the same real directory as an earlier one is dropped
  with `sm: warning: dest <b> maps to the same directory as dest <a> (...);
  syncing it once under <a>`. `sm clean --dest <b>` then fails with `dest <b>
  shares a directory with dest <a>; use --dest <a>`.
- **Files are written atomically.** `sm init`, `sm probe` and `sm migrate`
  write a config through a temp file in the same directory and a rename, keep
  an existing file's mode, and follow a symlinked config (a dotfiles setup) so
  the link survives and its target is replaced. Hand edits are expected; the
  file has no comments because JSON has none.

## Built-in agent registry

`sm` ships a table of well-known agents and their default skills directories.
This registry is used only to *suggest* dests during `sm probe` — the
authoritative set is always the config's `dests`.

| Agent | Default skills directory | Presence signal |
| --- | --- | --- |
| `claude-code` | `~/.claude/skills` | `~/.claude` exists or `claude` on `PATH` |
| `copilot` | `~/.copilot/skills` | `~/.copilot` exists or `copilot` on `PATH` |
| `hax` | `~/.config/hax/skills` | `~/.config/hax` exists or `hax` on `PATH` |
| `pi` | `~/.pi/agent/skills` | `~/.pi/agent` exists or `pi` on `PATH` |
| `oh-my-pi` | `~/.config/agents/skills` | `~/.config/agents` exists or `omp` on `PATH` |
| `kit` | `~/.config/kit/skills` | `~/.config/kit` exists or `kit` on `PATH` |

Adding a known agent is one registry entry. The registry is suggestions only; it
never gates sync.

## Commands

| Command | Flags | Does |
| --- | --- | --- |
| `sm sync` | `--config NAME\|PATH`, `--dry-run`, `--allow-empty` | Enumerate the config's sources, select its `skills`, adopt alias records, link (or copy, per dest) into each dest, reconcile. The everyday verb. |
| `sm status` | `--config NAME\|PATH` | Read-only report: `config:`, one `source: <n> skills (<dir>)` line per source with its warnings, `skills: <n> listed in the config` when there is a list; per dest `owned`, `missing`, `unmanaged`, `dangling`; then the ledger targets that are no longer dests. |
| `sm clean` | `--config NAME\|PATH`, `--dest NAME`, `--orphans` | Remove the entries the config's ledger records and `sm` can still identify, for every dest, one dest, or only the targets that are no longer dests. |
| `sm probe` | `--config NAME\|PATH`, `--yes`, `--dry-run` | Detect installed agents and offer to add each unlisted one to the config's `dests`. |
| `sm init` | `--config NAME\|PATH` | Write a starter config (`{"dests": []}`); never overwrites. |
| `sm migrate` | `--dry-run` | Convert an earlier release's `agents.toml`, `profiles/*.toml` and `state.json` into configs and ledgers (see [Migration from 0.3](#migration-from-03-agentstoml)). |
| `sm install-skill` | `--dir DIR`, `-f`/`--force` | Install `sm`'s own carried skill into the default store, or into `DIR`. |
| `sm print-skill` | none | Print the carried `SKILL.md`. |

CLI conventions:

- `sync` prints one line per link or copy created, repointed or removed
  (`linked <source skill> -> <link>`, `unlinked <link>`, `copied <source> to
  <dest>`, ...; a dry run prints `would ...` for each) on stderr, so the user
  sees what changed without `-v`. `-v` / `--verbose` may appear anywhere and
  adds the remaining actions (copy refreshes, which repeat every run, and swept
  stage dirs). Summaries go to stdout, warnings and errors to stderr; stdout
  stays the summary alone so scripts can parse it.
- **Usage errors are exit `2` and happen before anything is read or written.**
  A flag explicitly given an empty value (`--config ""`, `--dest ""`,
  `install-skill --dir ""`; detected with `flag.Visit`, so an unset shell
  variable cannot widen scope to the default config or every dest) is
  `sm <cmd>: --<flag> must not be empty`. No `sm` verb takes positional
  arguments (`sm <cmd>: unexpected argument "<x>"`), because flag parsing stops
  at the first positional and `sm clean a` or `sm sync now --dry-run` would
  otherwise silently ignore the rest. `ms` refuses an empty source or
  destination (`ms: source must not be empty`).
- `sm -h`, `sm --help`, `sm help` and `sm <command> -h` print usage to stdout
  and exit `0`; `sm` with no arguments prints usage to stderr and exits `2`.
  `sm init -h` never writes.
- Exit codes (both binaries): `0` success, `1` operational error, `2` usage
  error, `3` `install-skill` refused.
- `sync` or `clean` with no dests prints `no dests in <config> (run 'sm probe'
  or edit it)` and exits `0`.
- While the default config is missing and an earlier release's `agents.toml`
  exists, every verb that needs the default config (`sync`, `status`, `clean`)
  fails with `<config.json> does not exist, but <agents.toml> from an earlier
  release does; run 'sm migrate' to convert it`, and `init` and `probe` refuse
  the same way, since a fresh config would start an empty ledger and leave every
  existing link unmanaged.

### `sm probe`

For each registry entry whose presence signal fires and that is not already a
dest of the config (by name, or by expanded directory), prompt on stdout:

```
add <name> (<absolute skills dir>)? [y/N]
```

Only `y`/`yes` accepts. `sm probe` only ever **adds** dests; it never removes
one, and never touches a source or any dest directory. `--yes` accepts all;
`--dry-run` prints `would add <name> (<dir>)` per candidate and
`dry run: <n> agent(s) would be added; nothing written`.

- The existing config must load cleanly under the rules above; an invalid file
  is refused and left unchanged. A missing config is created, but only when
  something is added.
- New dests are appended after the existing ones as `{"name": "<agent>",
  "dir": "~/..."}` (the registry's `~` form, not the expanded path); every other
  key of the file is kept as it was.
- The file is rewritten as indented JSON through the atomic write above.

### `sm sync`

Load the config; enumerate and merge its sources; select its `skills` when it
lists them; for each dest (creating its directory if missing), realize the
desired entries and reconcile. Summary per dest:

- **Symlink dest:** `sync: <dest> +N -M`, plus ` ~R` only when `R` links were
  repointed (the source path behind a recorded link changed, for example after
  editing `sources`).
- **Copy dest** (`"copy": true`): always `sync: <dest> +N ~R -M`, where `~R`
  counts copies refreshed from the source (every owned copy is re-copied on
  every sync).

```
sync: claude-code +3 -0   copilot +3 -1
sync: claude-code +0 -2 ~1
sync: worker +3 ~2 -0
```

`--dry-run` reports the same counts and warnings a real run would produce
(except that it does not check target-directory safety: with a world-writable
dest directory it reports counts and exits `0` where a real run refuses),
writes nothing (including the ledger) and takes no lock. `-v` lines:
`<dest>: linked|relinked|unlinked|copied|refreshed|removed copy <name>`,
`<dest>: dropped record for <name> (link already gone)`,
`<dest>: swept <n> orphaned stage dir(s)`.

**The `skills` list.** With a list, only those skills are desired: a recorded
skill not on the list is removed like a skill that left the sources, so
shrinking the list shrinks the dests. A listed name that is absent from the
sources, or present but non-conforming, fails the whole run before anything is
placed: `sm: sync failed: <config>: unknown skills: <names>; unusable skills:
<names>; no changes made` (sorted; `internal/mapsel`).

**Placing into another home.** A container or sandbox home is just a dest:
`{"dir": "~/agent-homes/worker/.claude/skills", "copy": true}` in a profile
config, synced with `sm sync --config worker`. Its ledger is separate, so the
default config never sees, prunes or orphans it.

A copy-mode `--dry-run` never reads file contents, so it reports the same
counts but cannot predict warnings about skipped entries inside a skill or
read errors; those appear only in a real run.

**Failure isolation.** In copy mode a per-skill create or refresh error
(an unreadable file, say) is recorded and the run continues: the other skills
and dests are processed, the ledger is saved, the summary is printed, and the
command prints `sm: sync failed:` with one `agent <a>: <skill>: <error>` line
per failure (joined errors keep their line breaks) and exits `1`. Failures
that undermine the run itself (a probe or identity error, an unusable dest
directory, a lock or ledger error) still stop it, with the progress made so far
saved. `ms` isolates per skill the same way (see below).

**Alias-record adoption.** A ledger is keyed by the dest directory as spelled.
When the spelling in the config changes but resolves to the same real
directory (for example `~/.claude/skills` becomes `~/claude/claude/skills`
because `~/.claude` is a symlink), `sync` moves each record from the old key to
the new one when the entry still verifies by identity at the dest directory,
and prints one line per old key (always, not only with `-v`):

```
adopted <n> record(s) from <old dir> into <dir>
```

`--dry-run` prints `would adopt ...` and saves nothing. Only the ledger of the
dest's mode moves; a name the new key already records keeps its own record if
that record still verifies (otherwise the verified record from the old key
replaces it); a record whose entry no longer verifies stays under the old key.
An old key left empty is dropped. Adoption runs before the empty-sources guard,
so adopted records count toward it.

### Profiles (replacing `sm map` and `sm unmap`)

A profile is any config other than the default one. What `sm map --profile
review ./run` did is now a file `~/.config/skills-mapper/review.json`:

```json
{ "dests": [{ "name": "run", "dir": "~/work/run-42" }], "skills": ["rebuild", "test-runner"] }
```

```
sm sync --config review      # place exactly those skills; reconcile on re-run
sm clean --config review     # what sm unmap did: remove them, keep the folder
```

The profile's dest is taken literally (nothing is appended), created on first
placement, and recorded in the profile's own ledger, so the default config's
`clean --orphans` never sees it and nothing needs a `mapped` marker. Placing
the same skill into the same folder from two configs is not coordinated: the
second config finds an entry it did not record and skips it as unmanaged.

### `sm status`

Never changes anything and takes no lock. It prints `config: <path>`, one
`source: <n> skills (<dir>)` line per source (each followed by its warnings, or
`source: none (no source folder exists)` plus a warning on stderr), `skills:
<n> listed in the config` when there is a list (and a `warning: <config>:
unknown skills: ...; sync will refuse to run` line when a listed skill is
missing), then one line per dest:

| Column | Meaning |
| --- | --- |
| `owned` | Wanted skills present as `sm`'s own link or copy (by identity). |
| `missing` | Wanted skills not present yet. |
| `unmanaged` | Wanted skills whose name is held by an entry `sm` did not create or no longer recognizes. |
| `dangling` | `sm` links that no longer resolve, or records for skills that are no longer wanted (left the sources, or dropped from the `skills` list): the next `sync` removes them. |

"Wanted" is every skill in the sources, or only the listed ones. Then the
targets in this config's ledger that are no longer dests are classified:

| Line | Classification |
| --- | --- |
| `orphaned target: <dir> (<n> entries; remove with: sm clean --orphans)` | Not related to any dest: a dest removed from the config. |
| `aliased target: <dir> (same directory as dest <name>)` | Resolves to the real directory of a dest: an older spelling. |
| `unclassifiable target: <dir> (<reason>)` | The key cannot be resolved (for example a symlink loop or an unreadable parent). |

Other configs' ledgers are never read, so another config's dests are never
reported here.

### `sm clean`

Takes the lock, first adopts records kept under another spelling of each
in-scope dest's directory (the same identity-verified step `sync` runs), then
removes every entry the config's ledger records that still verifies by
identity; anything else is left on disk and its record dropped. With no dest
configured it prints `no dests in <config> (run 'sm probe' or edit it)`.
Removal checks the dest directory without creating it (a missing directory is
fine); a world-writable or foreign-owned one is refused with a hint (`to clean
the other dests meanwhile, run: sm clean --dest <other>` when the run is
unscoped and other dests exist). Per-entry lines (`<dest>: unlinked <name>`,
`<dest>: removed copy <name>`) go to stderr, the summary (`clean: <dest> -N
...`) to stdout. Dest directories are left in place.

- `--dest NAME` limits it to one dest (`unknown dest "<name>"` otherwise).
- `--orphans` acts only on the ledger targets that are no longer dests:
  **orphans** have their entries removed (identity-checked) and their key
  dropped; **alias** keys have their identity-verified records merged into the
  live dest's key (`merged <n> record(s) from <old> into <dir>`) and the
  duplicate key dropped (`<old>: same directory as dest <a>; dropped its
  duplicate record, removed nothing`), removing nothing on disk;
  **unclassifiable** targets are reported and left alone. With nothing to do it
  prints `clean: no orphaned targets`. `--orphans` cannot be combined with
  `--dest` (usage error, exit `2`).
- `--config` chooses whose ledger is cleaned; `sm clean --config review`
  removes only what the `review` profile placed.

## Store enumeration

A source's skills are its **immediate** subdirectories that conform to the
spec: a directory (a symlinked directory counts) whose name matches
`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$` (`skillmeta.NamePattern`), containing a
`SKILL.md` whose frontmatter `name` equals the directory name.

- Entries whose name begins with `.` (such as `.git`, or a leftover
  `.sm-stage-*`) are ignored silently, so a git checkout works as a source.
  Regular files in the root are ignored silently.
- `SKILL.md` must be a regular file (a symlink to one is fine) of at most
  1 MiB; it is opened non-blocking and re-checked on the open handle, so a FIFO
  or device cannot hang or exhaust `sm`. A UTF-8 BOM and trailing spaces, tabs
  or CR on the `---` lines are accepted. The frontmatter must be valid YAML.
- Any other non-conforming or unreadable entry is **warned** about and recorded
  as **unusable** — not absent. A recorded entry whose store entry is unusable
  is kept (`warning: <agent>: keeping <path>: its store entry is unusable (see
  the store warning)`), so a temporarily broken skill never loses its links.
- Every source is enumerated this way and the results merged (see
  [Sources](#sources-and-the-default-store)).
- If any source directory does not exist or cannot be read, `sm` exits `1`
  before touching any dest: `sync` prints `warning: read skills store: ...; no
  changes made` and then `sm: sync failed: read skills store: ...`; `status`
  prints only `sm: status failed: ...`.
- **World-writable source.** `sync` (every mode, dry run included) refuses a
  world-writable source: `store <dir> is world-writable; refusing`. Group-writable
  stores and read-only stores owned by someone else stay legal (a shared
  library). `status` is read-only and does not check.
- A regular file at a store entry name is ignored silently (it is not a skill),
  so recorded entries under that name are pruned like any removed skill.
- **Source identity.** Enumeration records, for each skill, the identity of its
  real directory (`os.Stat`) and of the `SKILL.md` it parsed (the open handle's
  `FileInfo`). Copy mode passes them to `internal/link`, which re-checks them
  when it opens the source (see Write safety).
- **Empty-sources guard.** If the sources together have zero skills while the
  ledger records entries (in the ledger of the dest's mode) for a dest, `sync`
  refuses: `source <dir> has no skills, but sm recorded entries for <dest>
  (<n>); refusing to remove them (pass --allow-empty if the sources are meant
  to be empty)` (with several sources: `sources <a>, <b> have no skills, ...`).
  A dest is exempt only when **every** recorded name of its ledger is among the
  unusable entries, which shows the real store with a temporary problem; a
  mistyped source full of unrelated directories (even one that happens to hold
  a directory named like one recorded skill) therefore cannot defeat the guard.
  `--allow-empty` lets empty sources prune everything.

## Placement, state, and reconciliation

### Placement

- **Link (default).** For each dest and each wanted skill, create a
  whole-directory symlink `<dest dir>/<name> -> <source>/<name>` (the source
  path, symlink-resolved at the source root). `<name>` must be a single clean
  path segment. Before creating or repointing any link, the dest directory must
  pass the target-directory check below.
- **Copy (a dest with `"copy": true`).** Materialize a real copy of the skill at
  `<dest dir>/<name>`, carrying a hidden `.sm-copy` marker whose content is the
  source path. A symlinked store skill is resolved first and copied as its real
  tree. A root `SKILL.md` that is itself a symlink is **dereferenced**: the
  copy holds a regular `SKILL.md` with the manifest's content, so a copy is
  never a skill without its manifest (the store is the user's own data; `ms`,
  which ingests possibly untrusted trees, takes the opposite policy). The
  manifest must be a regular file of at most 1 MiB and must still be the file
  that was validated (same identity, size and modification time), otherwise
  `SKILL.md changed since it was validated: <path>`. A link chain is limited to
  8 links, the limit of `os.Root`, and a manifest reached through a directory
  symlink that is absolute or leaves the skill fails with `path escapes from
  parent` (a known, documented limit; a relative directory link that stays
  inside the skill works). Every sync refreshes each owned copy (re-copies
  it), discarding any local edit made inside a copy. Copies are
  recorded in a separate `copies` ledger so the two modes reconcile
  independently; after a dest's `copy` setting is flipped, each entry recorded
  in the other mode is skipped with `managed by sm in <mode> mode; run 'sm
  clean' to switch this directory to <mode> mode`.
- **Symlink mode and absolute links.** A link is made to the whole store
  directory, so an absolute symlink inside a store skill is not filtered in
  symlink mode: the agent follows it wherever it points.

### Write safety (copy mode and `ms`)

Every copy — a sync into a copy dest and every skill `ms` writes — goes
through one routine in `internal/link`:

- **Target-directory check.** The directory written into (a dest directory,
  or the resolved `ms` destination) is created `0755` if missing and must be a
  directory owned by the current user and not world-writable (group-writable is
  allowed); otherwise `refusing target dir <dir>: not owned by the current
  user` / `world-writable` / `not a directory`. Only that directory is checked,
  not its ancestors. The refusal carries a hint
  (`world-writable (fix with: chmod o-w '<dir>')`, `not owned by the current
  user (the directory must be owned by you)`); `sync` adds that it stops at that
  dest, `clean` the `sm clean --dest <other>` hint for the other dests (only
  when unscoped and others exist). Removal paths (`RemoveIfTarget`,
  `RemoveCopy`, the sweep) run the same rules without creating the directory
  (a missing directory is fine), so `clean` and link-mode removals also refuse
  in an unsafe directory. Link-mode `sync` checks the directory only when it
  has something to create, repoint or remove.
- **Pinned source.** Each copy function takes the identity captured when the
  skill was validated (`link.StorePin{Dir, Manifest}` for `sm`, the identity from
  `Discover` for `ms`). After resolving the source and opening it as an
  `os.Root`, it requires `os.SameFile` against that identity
  (`source changed since it was validated: <path>`; a nil identity is an error)
  and reads only through that handle, so a directory swapped for a symlink to
  somewhere private between validation and copy is refused. For a dereferenced
  `SKILL.md` the opened manifest must additionally match the pinned identity,
  size and modification time. The residual is an edit that keeps all three, or
  a recycled inode with the same size and time (low risk).
- **Overlap guard.** The resolved source must not equal, lie inside, or contain
  the resolved destination directory (`refusing to copy <src> to <dst>: the
  destination overlaps the source`); otherwise a store skill that is a symlink
  to the dest directory (or a parent) would stage a copy of itself without end.
- **Random stage beside the target.** The copy is built in a fresh
  `.sm-stage-*` directory created with `os.MkdirTemp` in the target directory
  (same filesystem, so the final move is a rename). The stage is verified to be
  a real directory owned by the user, a sentinel file is written first, and
  every write goes through an `os.Root` opened on the stage, so a planted
  symlink cannot redirect a write. Directories are created with `Mkdir` and
  files with `O_EXCL`.
- **Filtered content.** Source entries are read through an `os.Root` on the
  resolved source. Named pipes, sockets and devices are skipped with a warning;
  a symlink inside the skill is copied only when it is relative and stays
  inside the skill, otherwise skipped with a warning; a root-level `.sm-copy`
  or stage sentinel in the source is never copied. Copied files and
  directories lose group/other write bits, and setuid, setgid and sticky bits
  are never carried. Messages that print untrusted names or symlink targets
  escape control characters, bidi controls and invalid UTF-8 (`pathutil.Printable`;
  `PrintableLines` keeps the line breaks of joined errors), so a crafted name
  cannot rewrite the terminal or forge a `note:` line.
- **Identity check before rename.** The sentinel is removed, the stage is
  re-checked to still be the directory that was created, and only then renamed
  into place. A stage is removed on every failure path.
- **Replacement is a swap.** To refresh a copy (or `ms --force`), the new tree
  is built completely first; the old entry is then moved into a private
  `.sm-old-*` directory (`0700`), re-verified there (a refresh re-checks the
  marker), and the new tree renamed in. If placing the new tree fails, the old
  entry is restored. The old entry is deleted only after the new one is in
  place; if that delete fails, it is a warning
  (`previous version kept at <path>; remove it manually (...)`), never an
  error. `.sm-old-*` directories are never deleted automatically.
- **Deletion through handles.** A stage or set-aside directory is removed by
  opening it as an `os.Root` after checking (`Lstat`, `SameFile` against the
  recorded identity) that it is the directory that was created, deleting its
  children through that handle with `Root.RemoveAll`, and then removing the
  empty directory through a handle on its parent (`Root.Remove`, an rmdir that
  can never take content). A path swapped in after the check is never
  recursed into, so a group writer of the target directory cannot cause `sm` to
  delete one of the owner's other directories by renaming it into a `.sm-stage-*`
  or `.sm-old-*` name. The only residual is that, between the check and the
  rmdir, an empty directory could be swapped in and removed (Linux has no
  rmdir by handle).
- **Ownership of copies.** `IsOwnedCopy` requires the copy directory and its
  marker to be owned by the current user (unix; a no-op elsewhere) in addition
  to the marker content naming the recorded store path. The forgeable part is
  the marker text, so a same-owner process can still imitate a copy
  (residual below).
- **Sweep.** Before working, a copy-mode sync removes orphaned `.sm-stage-*`
  directories in the dest directory, but only real directories owned by the
  user that still carry the sentinel; ones it cannot inspect or remove are
  warnings. `ms` does not sweep (a leftover stage in the store is a dot entry
  that consumers ignore).

```mermaid
sequenceDiagram
    participant S as sm / ms
    participant T as target dir
    S->>T: check owner and mode
    S->>T: MkdirTemp .sm-stage-XXXX
    S->>T: write sentinel, copy tree via os.Root, remove sentinel
    S->>T: verify stage identity
    alt entry exists (refresh or --force)
        S->>T: move old entry into .sm-old-XXXX (0700)
        S->>T: rename stage to name
        S->>T: delete .sm-old-XXXX (warn on failure)
    else new entry
        S->>T: rename stage to name
    end
    Note over S,T: on failure: stage removed, old entry restored
```

### State

Everything `sm` and `ms` write for themselves lives in **one private
directory**, `$XDG_STATE_HOME/skills-mapper/` (default
**`~/.local/state/skills-mapper/`**; a relative `XDG_STATE_HOME` is ignored).
It is state, not configuration: it is written by the tools, is specific to this
machine, and must not be synced or committed with dotfiles. The sources stay
neutral; nothing of `sm`'s lives in a source.

| File | What |
| --- | --- |
| `<config stem>-<hash>.state.json` | One **ledger per config** (`state.PathFor`): `config-1a2b3c4d.state.json` for `config.json`, `review-9f8e7d6c.state.json` for `review.json`. `<hash>` is the first 4 bytes (8 hex digits) of the SHA-256 of the config's absolute, symlink-resolved path, so two configs with the same file name in different folders never share a ledger, and a symlinked config shares its target's ledger. |
| `sm.lock` | The one lock every `sm` run that changes anything, and every `ms` run, takes. |
| `ingest-log.json`, `ingest-log.json.lock` | `ms`'s ingest ledger and its lock (see `ms`). |

A ledger:

```json
{
  "version": 1,
  "config": "/home/u/.config/skills-mapper/config.json",
  "targets": {
    "/home/u/.claude/skills": {
      "links": { "emoji": "/home/u/skills/emoji" },
      "copies": { "pdf-tools": "/home/u/skills/pdf-tools" }
    }
  },
  "updated_at": "2026-12-06T17:27:27Z"
}
```

- **Why one ledger per config.** The ledger is what lets `sm` remove only what
  it created: prune a skill that left the sources, refuse an empty source,
  find dests removed from the config (`clean --orphans`), and never delete a
  link the user made by hand into a source. A special run with another config
  (a container home, a sub-agent's folder) would otherwise re-point or prune
  the default config's links; with separate ledgers it cannot see them.
- **Moving a config.** The ledger follows the config's path. A config moved or
  renamed starts an empty ledger, and its old entries become `unmanaged`; run
  `sm clean --config <old path>` before moving it, or move it back.
- **Keys** are absolute dest directories as spelled in the config (symlinks not
  resolved). `links` and `copies` map a skill name to the source path recorded
  when the entry was made; `copies` is omitted when empty. `config` records the
  config file the ledger belongs to, for a person reading the directory.
- **Version.** `version` must be `1`. Any other value, a missing version, or a
  `null` document is refused (`unsupported state version ...; refusing to use or
  overwrite it`), as are relative keys, keys that are not clean paths
  (`filepath.Clean(key) != key`: a `..` segment, a doubled or trailing
  separator: `target directory "<dir>" is not a clean path`), names that are not a
  single path segment, and empty recorded values. A version-1 document whose
  `targets` is absent or `null` is corruption (`version 1 document has no
  targets object`) because accepting it would silently drop all provenance;
  `"targets": {}` loads. A missing file is an empty ledger.
- **Modes.** The state directory is created `0700`, and `sync`/`clean` tighten
  an existing one the user owns to `0700`. Ledgers are written `0600` via a temp
  file and rename, so a crash never leaves a truncated file; there is no
  `fsync` before the rename, so a power loss can still lose the latest save.
- **Lock.** `sync` (not in dry run), `clean`, `migrate` and `ms` (not in dry
  run) take an exclusive, non-blocking `flock` on `sm.lock` (`0600`, opened with
  `O_NOFOLLOW`) for the whole load-modify-save (for `ms`, the whole write), so
  they never overlap, **whatever config each uses**: two configs may share a
  dest or a source. The lock is labelled with the tools that take it; a second
  run fails at once: `another sm or ms process is running (lock <path>)`. `ms`
  additionally takes the ingest ledger lock, always after `sm.lock` (`sm` never
  takes the ledger lock, so there is no deadlock); a concurrent `ms` blocked
  there sees `another ms process is running (lock <path>)`, and a running `ms`
  does not block `sm` on the ledger lock. `status`, `probe`, `init` and dry
  runs do not lock.
- **Partial progress is saved.** When a dest fails mid-run, the ledger made so
  far (earlier dests included) is saved before the error is returned, so it
  keeps matching the filesystem. Isolated per-skill copy failures are saved the
  same way and do not stop the other skills or dests (see `sm sync`).

### Reconcile (identity-based provenance)

The planner (`state.PlanTarget`) is pure: it takes the desired set, the
recorded ledger and an inspect callback, and returns create / repoint / keep /
remove / unmanaged / lost. Ownership is **identity**, never type:

- a recorded **link** is `sm`'s only while its raw `readlink` equals the
  recorded target string;
- a recorded **copy** is `sm`'s only while it is a real directory whose
  `.sm-copy` marker is a regular file (at most 4 KiB) whose trimmed content
  equals the recorded store path. Records and markers written by the previous
  release match.

Outcomes:

| Situation | Action |
| --- | --- |
| Desired, absent | Create (also self-heals a recorded entry the user deleted). |
| Desired, owned, same store path | Keep (copy mode: refresh). |
| Desired, owned, store path changed | Repoint (link mode: remove then create, `~R`); copy mode: refresh. |
| Desired, present, not recorded | Unmanaged: warn `exists and is not managed by sm; skipping`, never overwrite. |
| Recorded, present, no longer owned | Lost: drop the record, leave the entry, warn `is no longer an sm link` / `sm copy`. |
| Recorded, not desired, owned or gone | Remove (a gone link counts as removed; `-v` says `dropped record`). |
| Recorded, store entry unusable | Withheld from the planner; entry and record kept. |

Removal is itself identity-safe: the entry is moved into a private `.sm-old-*`
directory, re-verified there, and only then deleted; if it changed in between
it is restored.

## Architecture (packages)

```
cmd/sm/                 sm entrypoint
cmd/ms/                 ms entrypoint
internal/cli/           sm commands: sync, status, clean, probe, init, migrate; source resolution, dest validation, alias adoption, orphan classification
internal/config/        config files: --config resolution, strict JSON load and validation, default sources, atomic write
internal/legacy/        read-only access to 0.3 files (agents.toml, profiles/*.toml, the old state.json) for sm migrate
internal/mapsel/        select a config's skills list against a source listing, failing on unknown or unusable names
internal/agents/        built-in registry; dest path expansion and the too-broad-directory check
internal/store/         default store, legacy store, default sources; enumerate a source: skills, warnings, unusable entries
internal/skillmeta/     SKILL.md frontmatter reading and the skill name pattern (shared by sm and ms)
internal/probe/         agent presence detection; adding detected agents to a config's dests
internal/link/          symlink create/probe/identity-checked remove; staged copy, swap, sweep; target-dir ownership check
internal/state/         ledgers (version, validation, atomic save, per-config path), pure reconcile planner, the shared lock
internal/pathutil/      ~ expansion, XDG base directories, symlink resolution of existing ancestors, containment and overlap checks
internal/carried/       install-skill (--dir, -f) and print-skill for the carried skill
internal/ingest/        ms: recursive discovery and precedence, skill writing, ingest ledger
internal/mscli/         ms command line
```

The pure core is the `state` reconcile planner, unit-tested in isolation with a
fake inspect function. Everything else does real filesystem I/O and is covered
by hermetic tests over temporary directories.

## `ms` — ingest into the store

`ms` is a second binary (`cmd/ms`, wiring in `internal/mscli`, logic in
`internal/ingest`). It is the inverse of `sm`: proprietary source tree to store.
It never touches dests or configs; its only contact with `sm`'s state is
taking `sm.lock` (a real run), so it cannot overlap a `sync` or `clean`.

```mermaid
flowchart LR
  A["Discover(source)<br/>resolve root, walk"] --> B["validate + normalize name"]
  B --> C["precedence:<br/>personal > plugin > newest > path"]
  C --> D["WriteSkill(dest, force, dry-run)<br/>overlap + target-dir checks"]
  D --> E["link.CopyDir / ReplaceDir<br/>(staged, swap)"]
  E --> F["append to ingest ledger"]
```

CLI: `ms [flags] [--] <source> [dest]`; `dest` defaults to the default store
(`$SM_DEFAULT_STORE_DIR` when set, else `~/skills`; see
[Sources](#sources-and-the-default-store)). `ms` never reads a config: it
writes only to the default store or the explicit `dest`, and a `dest` other
than a config's sources is read by `sm` only once it is added to `sources`.
Flags: `--format` (default `claude-code`, the only implemented format; others
are `unsupported source format`), `--force`, `--dry-run`, `-v`/`--verbose`,
`--follow-symlinks`. Flags may come before or after the paths; `--` ends flag
parsing (even directly after `--format`). `-h`/`--help` prints usage to stdout
and exits `0`; a bad flag or wrong argument count prints usage to stderr and
exits `2`; an empty source or destination is a usage error too. Paths expand
only `~`; a `$VAR` stays literal.

- **Discovery.** The source root is symlink-resolved (a symlinked `~/.claude`
  works). A recursive walk finds every directory containing `SKILL.md`, stops
  descending at a found skill, and prunes `.git`, `node_modules`, `vendor`,
  `dist` and `build`. Unreadable subdirectories are warned about and skipped;
  an unreadable root is an error.
- **Symlinks.** Symlinked directories inside the tree are skipped with
  `skipping symlink <path> (use --follow-symlinks)`. With `--follow-symlinks`
  they are followed, also outside the source; a link to an ancestor of the
  source is refused; a real directory reached twice is ingested once
  (`<path> is the same directory as <path>; ingesting it once`).
- **Source pinning.** `Discover` takes each skill directory's identity first,
  before any validation; the copy requires the opened source to be that
  directory (`source changed since it was validated: <path>`).
- **`SKILL.md` policy.** `ms` ingests untrusted trees, so a skill whose
  `SKILL.md` is a symlink that is absolute or that leaves the skill is **refused**
  (`skipping <path>: SKILL.md is a symlink that leaves the skill; not
  ingested`, counted as skipped, identically in dry run). The check resolves
  `SKILL.md` through an `os.Root` on the skill one component and one link at a
  time, applying the copy's own link rule (`link.LinkStaysInside`, and the
  reserved root names) to every link on the way, including directory links, with
  a limit of 8 links (`os.Root`'s own limit, so discovery never accepts what
  the copy would refuse). A manifest that cannot be resolved (a loop, more than 8
  links, a path through a non-directory) is `SKILL.md cannot be resolved inside
  the skill`. A relative in-skill link to a regular file is accepted and copied
  as a link; `WriteSkill` verifies before swapping into place that the staged
  skill has a regular `SKILL.md`. Dry run and real run therefore agree. `sm`
  takes the opposite, dereferencing policy for its own store (see Placement).
- **Normalization.** The output directory is named for the frontmatter `name`,
  validated with the same `skillmeta` rules `sm` uses, so the output always
  satisfies the directory spec. A missing or invalid name, or frontmatter that
  is not valid YAML, skips the skill with a message naming the file and the fix
  (`frontmatter must be valid YAML (quote values that contain ": ")`).
- **Precedence.** A skill is a plugin skill when the path it was reached by, or
  its real path, has a `plugins` component (relative to the root when inside
  it; this can only over-report). Duplicates by name resolve after the whole
  walk: personal beats plugin; among plugin copies the newest `SKILL.md` mtime
  wins, then lexical path order. Every loser is warned about.
- **Skipped count.** `ms: +N (skipped M)`: `M` counts invalid skills,
  duplicates, collisions with existing destination skills, unreadable
  directories, skipped or refused symlinks, refused `SKILL.md` links, and a
  skill skipped because its target overlaps its source.
- **Collisions.** An existing destination skill is skipped
  (`<path> exists; use --force to overwrite`) unless `--force`, which replaces
  it by the swap above. The destination entry itself is replaced: a symlinked
  entry is swapped out as an entry and its referent is never touched.
- **Overlap.** `ms` refuses, before any write and also under `--force` and
  `--dry-run`, when the resolved destination equals, contains, or lies inside
  the resolved source (fatal). A per-skill overlap (the target, or a symlinked
  target's referent, overlaps that skill's source, for example a followed link
  whose real path is the destination skill) is a skip with a warning, counted as
  skipped, and the rest of the run continues.
- **Failure isolation.** A per-skill write error (an unreadable file) prints
  `ms: <name>: <error>`, counts as failed and does not stop the loop: the other
  skills are written and ledgered, the summary line is always printed, then
  `ms: <n> skill(s) could not be written` and exit `1`. The destination
  directory is checked once up front, so an unusable destination stops the run
  once instead of failing every skill. Identity and state errors (lock,
  ledger) still stop the run.
- **Write.** Through `link.CopyDir` / `link.ReplaceDir` with the write-safety
  rules above (target-directory check on the resolved destination, random
  stage, filtered content). No `.sm-copy` marker is written: the store is
  neutral.
- **Provenance and trust.** Every written skill is appended to a private ingest
  ledger, `$XDG_STATE_HOME/skills-mapper/ingest-log.json`
  (`~/.local/state/skills-mapper/ingest-log.json`; `version` 1, records of
  name, source dir, source root, plugin flag and time; `0600` file in a `0700`
  directory; never inside the store). Until that file exists, `ms` reads the
  ledger an earlier release kept at `$XDG_DATA_HOME/skills-mapper/ingest-log.json`
  and its next save writes the history to the new place; the old file is left
  untouched. It is append-only, so a `--force` re-run
  adds records. A corrupt ledger makes `ms` fail before writing anything; if
  saving it fails after skills were written, `ms` says so and exits `1`. When
  any written skill came from a plugin path, stderr gets
  `note: N ingested skill(s) came from plugin directories; review third-party
  skills before enabling them for your agents`.
- **Lock.** A non-dry run takes `sm.lock` first and then the same kind of lock
  on `ingest-log.json.lock` (see State); a concurrent `ms` on the
  ledger lock fails with `another ms process is running (lock <path>)`.
- **Leftovers.** `ms` does not sweep `.sm-stage-*` directories (a crash can
  leave one in the store; it is a dot entry that `sm` ignores).

## Error handling

| Situation | Behavior |
| --- | --- |
| Empty flag value, stray positional argument, empty `ms` path | Usage error before anything is read or written; exit `2`. |
| Config missing | `sm: load <path>: ... (run 'sm init' or 'sm probe' to create it)`; exit `1`. For the default config with an `agents.toml` present: `run 'sm migrate' to convert it`. |
| Invalid config (bad JSON, unknown key, empty `sources`/`skills`, duplicate dest name, unset/empty variable, relative path, home or ancestor, overlap with a source) | Fail loud; change nothing; exit `1`. |
| None of the default sources exists | `sync` refuses (`no source folder exists ...; no changes made`); exit `1`. `status` warns. |
| Listed source missing or unreadable | `sync` warns `...; no changes made` and prints `sm: sync failed: ...` (`status` only the failure line); touch nothing; exit `1`. |
| Source is world-writable | Refuse (`store <dir> is world-writable; refusing`); exit `1`. |
| Sources have no skills but entries are recorded | Refuse (unless `--allow-empty`, or every recorded name is an unusable entry); exit `1`. |
| `skills` lists a name absent from, or non-conforming in, the sources | `sm: sync failed: <config>: unknown skills: ...; unusable skills: ...; no changes made`; place nothing; exit `1`. |
| Non-conforming or unreadable source entry | Warn; treat as unusable; keep its recorded entries; continue. |
| Source entry starting with `.` | Ignore silently. |
| Pre-existing unmanaged entry at a wanted name | Warn and skip; never overwrite. |
| Recorded entry replaced by the user (link re-pointed, copy without matching marker) | Warn; leave it in place; drop the record; continue. |
| A dest's `copy` setting flipped while it holds entries of the other mode | Warn `managed by sm in <mode> mode; run 'sm clean' to switch ...` and skip each. |
| Dest directory not owned by the user, world-writable, or not a directory | Refuse with a hint (`refusing target dir ...`), for additions and for `clean`/link-mode removals; exit `1`. |
| Source skill replaced (or its manifest changed) between validation and copy | Refuse (`source changed since it was validated: <path>` / `SKILL.md changed since it was validated: <path>`); exit `1`. |
| Source skill resolves to the dest directory or a parent | Refuse (`refusing to copy <src> to <dst>: the destination overlaps the source`); no recursion. |
| One skill cannot be copied or written (unreadable file) | Record it and continue with the others; print the summary; exit `1` (`sm: sync failed:` or `ms: <n> skill(s) could not be written`). |
| `ms`: `SKILL.md` is a symlink leaving the skill, or cannot be resolved inside it | Skip with a warning, count as skipped (dry run too); exit `0`. |
| Ledger of another version, without `targets`, with an unclean key, or malformed | Refuse to use or overwrite it; exit `1`. |
| `sm migrate` with `config.json` already present, or no `agents.toml` | Refuse; change nothing; exit `1`. |
| Another `sm sync`/`clean`/`migrate`/`ms` running | `another sm or ms process is running (lock <path>)` for `sm.lock`; `another ms process is running (lock <path>)` for the ledger lock; exit `1`. |
| Old version of a refreshed copy cannot be deleted | Warn `previous version kept at <path>; remove it manually`; continue. |
| Failure part way through a dest | Save the progress made so far, report the error, exit `1`; re-running `sm sync` completes the job. |
| Process killed between a filesystem change and the ledger save | The new entry is unrecorded and later reported as unmanaged (left alone); a killed copy leaves a `.sm-stage-*` that the next copy-mode sync sweeps, except in the narrow window after the sentinel is removed and before the rename. |

## Testing

All tests use the standard `testing` package and run only through the Makefile
(`make test` / `make run-tests`); `make build` builds both binaries. Every test
that runs a command points `HOME` and the XDG base directories at temporary
folders, so no test can write to the real `~/skills` or
`~/.local/state/skills-mapper`.

- **Unit, table-driven:** source enumeration over conforming, non-conforming,
  dot-prefixed and unreadable entries; `SKILL.md` parsing (BOM, delimiter
  whitespace, size cap, non-regular files, invalid YAML); config resolution
  (`--config` names and paths), strict JSON loading and every validation rule,
  atomic and symlink-following writes (`internal/config`); default, legacy and
  default sources (`internal/store`); ledger paths per config and the lock path;
  path helpers (tilde, XDG fallbacks, resolution of dangling links, overlap);
  the reconcile planner (create / repoint / keep / remove / unmanaged / lost);
  ledger version and record validation; the lock; probe detection over a fake
  `$HOME` and adding dests.
- **Copy mode and write safety:** staged copy and marker, refresh and removal
  by identity, spoofed and foreign markers, special files and escaping
  symlinks, mode stripping, the swap with a failure injected at the final
  rename (old copy restored), leftover reporting, and the stage sweep
  (sentinel-only, owned-only, permission errors).
- **`ms`:** discovery (personal vs plugin precedence, newest plugin version,
  pruned directories, unreadable subdirectories, symlinked root,
  `--follow-symlinks` ingest-once and ancestor links), writing (`--force` swap,
  symlinked destination entries, overlap in both directions), the default
  destination `~/skills`, the ledger (append, corrupt ledger, legacy fallback,
  lock), and the command line (`--`, `-h`, literal `$VAR`).
- **Integration, hermetic:** `sync`, `status`, `clean`, `probe`, `init` and
  `migrate` driven end to end over temp `HOME` / XDG trees, covering default
  and listed sources (missing defaults skipped, missing listed source refused,
  the same folder read once, nested sources refused), the `skills` list
  (subset, shrinking, unknown names fail closed), `--config` by name and path,
  profile configs tracked independently of the default config (their dests are
  never orphans of it), alias adoption, orphan classification, the empty-source
  guard, per-dest copy mode and mixed-mode directories; `sm migrate` converting
  `agents.toml`, `[store]`, profiles, `sm map` folders and the old ledger with
  ownership kept (`internal/cli/migrate_test.go`).
- **`install-skill` conformance:** `skill/conformance_test.go` runs the bundled
  `check-install-skill.sh` against `sm` and against stub tools that ignore
  `--dir`, ignore `SM_DEFAULT_STORE_DIR`, keep the old default store, or
  overwrite without `--force`.
- **Black-box regression suite:** `internal/cli/regress_test.go` and
  `internal/mscli/regress_test.go` drive only `cli.Run` / `mscli.Run` and
  assert observable filesystem state, exit codes and messages for every
  finding of the 2026-10-20 review, including the final-wave hardening
  (`hardening_test.go`, `source_safety_test.go`).
- **Race seams.** Time-of-check/time-of-use defenses are tested without relying
  on timing: package-level hooks (`beforeMoveAside`, `afterStageBuilt`,
  `beforePrivateDirDelete`, `afterEnumerate`, `afterDiscover`, ...) let a test
  swap an entry between the check and the use. Each such test was shown to fail
  when the corresponding check is removed. Real foreign ownership cannot be
  created without root, so the ownership decision goes through a seam and the
  real uid comparison is tested separately. Tests that use `syscall` (FIFOs,
  `flock`) live in `*_unix_test.go` files tagged `//go:build unix`.

## Residual risks and known limitations

These are accepted, not defended against:

- **Trust in the target directory.** The target directory must be owned by the
  user and not world-writable, but group-writable is allowed and its ancestors
  are not checked. A member of a group that can write the target directory can
  still race the final rename, and can replace an empty directory of the
  owner's during a removal (a non-empty one is never removed that way, because
  deletion goes through handles and the final step is an rmdir). Random staging
  names, `os.Root`-confined writes, handle-based, identity-checked removal and
  the swap-with-restore make symlink planting, deleting foreign content (a
  group writer can no longer redirect a recursive delete) and losing the old
  skill impossible for a non-owner; none of this defends against a hostile
  process running as the user.
- **Marker forgery by the same owner.** The `.sm-copy` marker is a plain,
  world-readable file naming a store path. Ownership of the directory and the
  marker is checked, but a process running as the same user can create a
  directory with a matching marker and have `sm` treat it as its own copy (and
  remove it when its store skill vanishes).
- **The store is not authenticated.** Beyond refusing a world-writable store,
  `sm` trusts the store's contents; anyone who can write it controls what every
  agent is told. State keys that are not clean paths are refused, but the file
  is trusted: an editor of a ledger can add any absolute directory as a
  target, and `clean --orphans` removes there any entry that verifies by
  identity (a link whose target matches the record, or a marked copy owned by
  the user). Only the store root is checked for world-writability, not the
  skill directories inside it.
- **Absolute links in symlink mode.** Absolute symlinks inside a store skill
  pass through unfiltered in symlink mode; copy mode and `ms` skip them.
- **`--follow-symlinks`.** `ms --follow-symlinks` can pull any directory the
  user can read that contains a `SKILL.md`; the flag exists to do that.
- **Unbounded ledger, no `fsync`.** The ingest ledger is append-only and never
  trimmed. The state and ledger saves rename a temp file without `fsync`, so a
  power loss can lose the latest save (the file is never truncated).
- **Manifest pin.** The pin of a dereferenced `SKILL.md` is identity, size and
  modification time; an in-place edit that preserves size and time, or a
  recycled inode that matches all three, is not detected (low risk).
- **Restore race.** Restoring after a failed swap uses a plain rename and can
  overwrite a third entry that appeared at the same name in that window (needs
  two concurrent writers in the user's own directory).
- **Byte-wise overlap checks.** Overlap and containment compare path bytes; on
  a case-insensitive filesystem a differently cased spelling can bypass them.
- **Dry run and directory safety.** `--dry-run` does not check target-directory
  safety, so for a world-writable dest directory (or `ms` destination) it
  reports counts and exits `0` while the real run refuses.
- **Store root only.** Only the store root is checked for world-writability,
  not the skill directories inside it.
- **Configs are not coordinated.** Each config reconciles only its own
  ledger. Two configs that place the same skill name in the same folder do not
  fight (the second finds an entry it did not record and skips it as
  unmanaged), but neither will remove the other's entry either. A config moved
  to a new path starts an empty ledger (see State).
- **Leftover warning.** `previous version kept at <path>; remove it manually`
  after a detected swap names whatever is at that path now; inspect it before
  deleting.
- **Dangling aliases.** A dangling symlink used as an alias is resolved by
  following it by hand, up to 40 hops.
- **Leftovers.** A crash between the sentinel removal and the final rename can
  leave a `.sm-stage-*` directory that is no longer swept; `.sm-old-*`
  directories are never deleted automatically. Both need manual removal.
- **Ledger keys and aliased dests.** A ledger is keyed by the directory as
  spelled. When two dests alias one directory, the first by name is kept, so
  adding or renaming a dest can change which spelling is the key. `sync`
  adopts the records that verify by identity into the new key, which covers a
  respelled directory. It does **not** cover: records of the other mode (they
  move on the next sync in that mode, or on `sm clean --orphans`); records
  whose entry no longer verifies; names the new key already records; and keys
  that cannot be resolved (`unclassifiable`). Until the next `sync`, `status`
  shows the adoptable entries as `unmanaged` and the old key as an `aliased
  target`. `sm clean --dest` with a dropped duplicate's name is refused in
  favour of the kept name.
- **Skill content is untrusted.** A skill is instructions an AI agent will
  follow with the agent's permissions. `ms` can copy third-party plugin skills
  into a store that `sm` fans out to every dest; the `note:` line and the
  ingest ledger are the only provenance. In symlink mode the agent reads the
  store skill directly.
- **Live vs snapshot.** Symlink-mode links are live (a source edit is seen at
  once, and an edit through a dest path edits the source); copy mode is a
  snapshot refreshed on every sync.
- **One mode per directory.** Flipping a dest's `copy` setting while it holds
  entries skips those entries; `sm clean --dest <name>` first to switch.
- **Platform.** Linux and macOS only; Windows is untested (symlink mode needs
  privileges; the ownership check, lock and state-directory tightening are
  no-ops there). User-global scope only.

## Migration from 0.3 (`agents.toml`)

0.3 kept `~/.config/skills-mapper/agents.toml` (`[agents]` and `[store]`
tables), `~/.config/skills-mapper/profiles/*.toml` (`skills = [...]` for
`sm map`), one `state.json` and the ingest log under
`~/.local/share/skills-mapper/`, and wrote new skills to
`~/.local/share/skills`. `sm migrate` converts all of it in one step:

```mermaid
flowchart LR
    A["agents.toml<br/>[agents] + [store]"] --> C["config.json<br/>dests + sources"]
    S["state.json"] -- "non-mapped targets" --> L["config-<hash>.state.json"]
    S -- "each mapped target" --> M["map-<folder>.json<br/>+ its ledger"]
    P["profiles/NAME.toml"] --> R["NAME.json<br/>skills, no dests yet"]
```

1. **Refusals.** It refuses when `config.json` already exists (it never
   overwrites a config or starts a second ledger for it) or when there is no
   `agents.toml`.
2. **`dests`.** One dest per `[agents]` entry, with the name and the directory
   exactly as written. A directory whose old records hold only copies gets
   `"copy": true`, so a `--copy` setup keeps its mode.
3. **`sources`.** With no `[store]` table and no `SM_DEFAULT_STORE_DIR`, the
   key is left out: the new defaults read `~/skills` and the old
   `~/.local/share/skills`. Otherwise the list is `SM_DEFAULT_STORE_DIR` (when
   set), or else `"~/skills"` (created if missing, since a listed source must
   exist and that is where `install-skill` now writes) and the old store when it
   exists, then every `[store]` value as written. A `[store]` value naming a
   folder already listed (for example the same folder as
   `SM_DEFAULT_STORE_DIR`) is listed once.
4. **Ledger.** Every non-mapped target of `state.json`, orphans and aliases
   included, goes into `config.json`'s ledger unchanged, so every existing link
   and copy stays owned: the first `sm sync` after migrating changes nothing
   that was in sync.
5. **`sm map` folders.** Each target marked `mapped` becomes
   `map-<folder name>.json` with that folder as its one dest, the recorded names
   as its `skills`, and its records in that config's ledger; `sm clean --config
   map-<folder>` does what `sm unmap` did. Three exceptions: a mapped folder
   that is also an `[agents]` directory (as written or symlink-resolved; 0.3's
   `sync` managed it too) keeps its records in `config.json`'s ledger so the
   agent's links stay owned; a mapped folder that no longer exists is dropped
   with a note (0.3's `clean --orphans` would have dropped it); an empty mapped
   record is dropped.
6. **Profiles.** Each `profiles/NAME.toml` becomes `NAME.json` with the same
   sources and its `skills`, and no dests yet (migrate says so); add a dest,
   then `sm sync --config NAME`.
7. **Order and safety.** Both locks are held (the new `sm.lock` and the old
   `state.json.lock`, so neither an old nor a new `sm` can run meanwhile). Every
   ledger is written first and `config.json` last, so a failure part way leaves
   no `config.json` and `sm migrate` can simply be run again. `--dry-run`
   prints the plan and writes nothing.
8. **Old files are left in place** (`agents.toml`, `profiles/`, `state.json`,
   the old ingest log); delete them once `sm status` looks right. `ms` carries
   the ingest log over on its next write.

Removed in 0.4: `sm map`, `sm unmap`, `agents.toml`, `profiles/*.toml`,
`--store`, `--agent-home`, `--copy`, `--agent` (now `--dest`), the `mapped`
ledger flag and the `provisioned`/`mapped` target classes. The `internal/profile`
package is gone; `internal/legacy` exists only for `sm migrate`.

## Migration from the pre-store design

The earliest `sm` read a `skills.toml` of git/local **sources**, cloned them
into a durable cache, discovered and resolved skills across sources, and fanned
the result out. None of that remains: put skills into a source folder (`git
clone` a skills repo into `~/skills`, let a producer install there, or run
`ms`), run `sm probe`, then `sm sync`. Removed then: `skills.toml`, the clone
cache, cross-source discovery and the `prefix_on_collision` / resolve step, and
the `add`, `remove`, `update` and `link` verbs.

## Open / future

- **Project scope** — a project-local config (sources and dests inside a repo)
  found automatically, without `--config`.
- **Copy-mode polish** — a refresh could skip re-copying a copy already
  equivalent to the store, by the
  [skill-directory equivalence](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILLS-DIRECTORY-SPEC.md#55-skill-directory-equivalence)
  the directory specification defines (the same test the `install-skill` spec
  uses for its no-op rule).
- **Watch / auto-sync** — re-sync when the store changes.
- **More agents** — additive registry entries (Codex, Amp, OpenCode, …).
- **More `ms` formats** — only `claude-code` exists.
