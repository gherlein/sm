---
name: using-skills-mapper
description: Use when driving the sm and ms CLIs (skills-mapper) to manage AI-agent skills - mirroring one agent-neutral skills store out into each agent's folder (sm sync/status/clean/probe/init), projecting a named subset of the store into one folder such as a sub-agent's run dir (sm map, sm unmap, profiles), ingesting an agent's existing skills into the store (ms), installing or printing the carried skill (sm/ms install-skill and print-skill), editing agents.toml, choosing symlink vs copy mode, using --store/--agent-home, or diagnosing owned/missing/unmanaged/dangling output. Also use when building a tool, in any language, that carries and installs its own skill (implementing install-skill and print-skill so the tool is sm-aware).
---

# Using skills-mapper (`sm` and `ms`)

## Overview

AI coding agents share a skill *format* (a directory holding a `SKILL.md`) but
each keeps skills in its own folder (Claude Code `~/.claude/skills`, Copilot
`~/.copilot/skills`, ...). **skills-mapper** keeps one agent-neutral **store**
and mirrors it into every agent's folder.

- **`sm`** (skills-mapper) fans the store *out* to the agents.
- **`ms`** (the reverse) ingests an agent's existing skills *into* the store.

```mermaid
flowchart LR
    existing["agent's own skills<br/>~/.claude/skills"] -- "ms (one-time ingest)" --> store
    producers["git clone / packages / tools"] -- write --> store["store<br/>~/.local/share/skills/&lt;name&gt;"]
    store -- "sm sync" --> claude["~/.claude/skills"]
    store -- "sm sync" --> copilot["~/.copilot/skills"]
    store -- "sm sync" --> others["pi, oh-my-pi, hax, kit, ..."]
    store -- "sm map (a chosen subset)" --> run["a sub-agent's run folder"]
```

The normal direction of work is: edit skills **in the store**, then `sm sync`.
`ms` is only the on-ramp that seeds the store from skills you already have.

**Linux is the only tested platform** (macOS builds, untested; Windows
unsupported). Build with `make build` (produces `./bin/sm` and `./bin/ms`);
`make install` puts them in `~/.local/bin`. Never run `go build` directly.

## Core concepts

- **Skill**: a directory containing `SKILL.md`, which starts with YAML
  frontmatter declaring a `name` (usually a `description` too), then markdown.
  Files beside `SKILL.md` belong to the skill.
- **Store**: one flat directory, one subdirectory per skill. The **default
  store** is `$SM_DEFAULT_STORE_DIR` if set, else `$XDG_DATA_HOME/skills`
  (default `~/.local/share/skills`); `ms` and `install-skill` write only there.
  `sm` also reads every **extra store** under `[store]` in `agents.toml` (see
  [Multiple stores](#multiple-stores)). **The directory name
  must match `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$` and must equal the frontmatter
  `name`**, or `sm` skips the entry with a warning. Entries beginning with `.`
  (e.g. `.git`) are ignored, so a git checkout works as a store.
- **Agent**: a `name = "dir"` entry in `agents.toml`. `sm` mirrors the store
  into each agent's `dir`.
- **State**: `sm` records exactly which links/copies it created, and only ever
  touches entries whose identity still matches that record. Anything you placed
  by hand is left alone.
- **Modes**: *symlink* (default) or *copy* (`--copy`). See
  [Symlink vs copy mode](#symlink-vs-copy-mode).

## Quick reference — `sm`

`sm [-v] <command> [flags]` (`-v`/`--verbose` is global, accepted anywhere).

| Command | Does | Flags |
| --- | --- | --- |
| `sm sync` | Link (or copy) every store skill into each agent dir; reconcile removals | `--dry-run`, `--copy`, `--store DIR`, `--agent-home DIR`, `--allow-empty` |
| `sm map <folder> [skill…]` | Link (or copy) a **profile subset** of the store into one named folder; reconcile | `--profile NAME`, `--from PATH`, `--copy`, `--dry-run`, `--store DIR` |
| `sm unmap <folder>` | Remove what `sm map` placed in a folder (identity-checked) and forget it; folder stays | (none) |
| `sm init` | Write a starter `agents.toml` (every known agent commented out). Refuses to overwrite | (none) |
| `sm status` | Read-only report per agent: `owned/missing/unmanaged/dangling` | `--store DIR`, `--agent-home DIR` |
| `sm clean` | Remove every `sm`-created link/copy (identity-checked) | `--agent NAME`, `--agent-home DIR`, `--orphans` |
| `sm probe` | Detect installed agents, append confirmed ones to `agents.toml` | `--yes`, `--dry-run` |
| `sm install-skill` | Install the carried `using-skills-mapper` skill into the store | `-f`, `--force` |
| `sm print-skill` | Write the carried skill's `SKILL.md` to stdout (nothing installed) | (none) |
| `sm -h` / `--help` / `help` | Usage | |

Run `sm <command> -h` for per-command flag help. Only `sm map` and `sm unmap`
take positional arguments (`map`: the target folder, then optional ad-hoc skill
names, with flags allowed in any position; `unmap`: exactly one folder); for
every other subcommand a stray positional is a
usage error (exit 2), so `sm sync now` is refused rather than silently dropping
later flags.

`sm map` projects a hand-picked subset of the store into one folder you name —
a one-shot sub-agent dir or a real agent dir. Name the subset exactly one of
three ways:

- `--profile NAME`: the file `~/.config/skills-mapper/profiles/NAME.toml`.
  `NAME` is a plain name (no `/` or `\`, no leading `.`).
- `--from PATH`: any profile file.
- trailing skill names: `sm map ./run lint go-test`.

A profile is a TOML list of store names, `skills = ["rebuild", "lint"]`; a name
listed twice is used once, with a warning. The folder is literal (no
`.agents/skills` is appended). An unknown or non-conforming name fails the run
and places nothing. Re-mapping the same folder with a smaller profile removes
what left it. `sm map` needs no `agents.toml` (if present, its `[store]`
extras are read too). `sm status` lists the folder as
`mapped target`, and neither `sm clean` nor `sm clean --orphans` touches its
links.

`sm unmap <folder>` undoes a map: it removes only the entries `sm map` placed
(files you added stay), forgets the folder, and leaves the folder itself in
place. It refuses any folder not made by `sm map`, so it cannot strip an agent
dir that `sm sync` manages. If a mapped folder was deleted by hand instead,
`sm clean --orphans` drops its leftover record.

Do not map into a folder `agents.toml` also lists: `sync` and `map` would each
undo the other's selection.

Exit codes: `0` ok, `1` error, `2` usage error, `3` `install-skill` refused
(target exists and differs; use `--force`).

## Quick reference — `ms`

```
ms [flags] [--] <source> [dest]
```

- `<source>`: a proprietary agent skills folder (e.g. `~/.claude/skills`).
- `[dest]`: destination store (default: the canonical store).
- Flags may appear **before or after** the positionals. `--` ends flag parsing;
  everything after it is a path even if it starts with `-`.

| Flag | Does |
| --- | --- |
| `--format NAME` | Source tree format (default `claude-code`) |
| `--force` | Overwrite skills already present in the destination |
| `--dry-run` | Report what would be written; write nothing |
| `-v` / `--verbose` | Print one line per skill |
| `--follow-symlinks` | Ingest skills reached through symlinks (incl. outside the source tree) |
| `-h` / `--help` | Usage |

`ms` also accepts the two self-skill subcommands as its first argument:
`ms install-skill [-f|--force]` and `ms print-skill` behave exactly like the
`sm` ones below.

`ms` **copies; it never moves or deletes your originals.** Output ends with
`ms: +<written> (skipped <n>)`. A per-skill failure is reported and the rest
still ingest (exit `1` if any failed).

## The carried skill: `install-skill` and `print-skill`

Both binaries **embed this very skill inside the executable**. Whoever has a
binary has the documentation for it, with nothing else to fetch:

- **`<tool> install-skill`** writes the carried skill into the store as
  `~/.local/share/skills/using-skills-mapper`, then `sm sync` mirrors it into
  each agent. It needs no config, no network, no agents set up — it works on a
  freshly built binary.
  - Refuses (exit `3`) if a *different* directory of that name already exists;
    pass `-f`/`--force` to replace it.
  - If the existing directory is already identical, it is a success no-op.
  - The write is crash-safe (staged beside the store, renamed into place) and
    never leaves a partial skill directory behind.
- **`<tool> print-skill`** writes the carried `SKILL.md` verbatim to stdout and
  nothing else, so an agent can read it straight into context without installing
  anything. `<tool> print-skill > SKILL.md` captures it exactly.

```sh
sm print-skill | less          # read the skill without touching disk
sm install-skill               # install it into the store (or: ms install-skill)
sm sync                        # mirror the store into each agent's folder
```

`sm install-skill` and `ms install-skill` install the same skill; run either
one. Prefer this over copying files by hand — it always writes the correct
store entry name (`using-skills-mapper`) regardless of where the binary lives.

## Building a skill-aware tool

When writing or changing a tool (any language) so it carries its own skill
and installs it with `install-skill` / `print-skill`, follow the bundled
guide and finish with the bundled check script:

- `references/building-skill-aware-tools.md`: ordered steps (skill layout,
  carrying it inside the executable per language, resolving the store with
  `SM_DEFAULT_STORE_DIR`, crash-safe install, refuse vs `--force`,
  `print-skill`, exit statuses).
- `references/check-install-skill.sh`: run
  `bash <store>/using-skills-mapper/references/check-install-skill.sh '<tool command>' <skill-name>`;
  the tool is done only when it prints `all checks passed`.

Both files exist only in the installed skill (`sm install-skill`), not in
`print-skill` output. Without them, follow the specification directly:
https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md

## Typical workflows

**First-time setup** (adopt Claude Code's existing skills, then mirror to all):

```sh
ms ~/.claude/skills                 # 1. copy existing skills into the store
mv ~/.claude/skills ~/claude-skills-backup  # 2. move originals aside (see below)
sm probe                            # 3. detect agents -> agents.toml (y/N each)
sm sync --dry-run                   # 4. preview
sm sync                             # 5. apply
sm status                           # 6. verify: all missing/unmanaged/dangling = 0
```

Step 2 matters: `ms` only *copies*. If the real directories stay in
`~/.claude/skills`, `sm` refuses to replace them and every sync warns
`... exists and is not managed by sm; skipping`. Moving them aside lets `sm
sync` recreate the folder as links. **Before moving**, read the `ms` warnings —
a skill `ms` skipped (bad frontmatter, a symlinked skill without
`--follow-symlinks`) is not in the store and would then live only in the backup.
Keep the backup *outside* `~/.claude` so a later `ms ~/.claude` does not re-ingest it.

**Day to day** (every routine ends with `sm sync`; it is always safe to re-run):

| You want to | Do this |
| --- | --- |
| Add/edit a skill | Edit `~/.local/share/skills/<name>/SKILL.md` (dir name == frontmatter `name`), then `sm sync`. In symlink mode an *edit* to an existing skill is live immediately; a *new* skill needs the sync. |
| Pull from a git-backed store | `git -C ~/.local/share/skills pull`, then `sm sync` (deletions are unlinked). |
| Remove a skill | Delete its store dir, then `sm sync`. |
| Start using another agent | `sm probe` (or add a line to `agents.toml`), then `sm sync`. |
| Stop using an agent | Remove its line from `agents.toml`, then `sm clean --orphans`. |
| Adopt skills an agent made itself | `ms <agent skills folder>`, then `sm sync`. |
| Give one run only some skills | `sm map --profile <name> <folder>` (or `--from PATH`, or trailing names). |
| Undo a mapped folder | `sm unmap <folder>` |
| Undo everything | `sm clean`, plus `sm unmap <folder>` for each `mapped target` in `sm status`. |

**Write a new skill and share it with every agent:**

```sh
mkdir -p ~/.local/share/skills/commit-msg
$EDITOR ~/.local/share/skills/commit-msg/SKILL.md   # frontmatter name: commit-msg
sm sync                                             # sync: claude-code +1 -0   copilot +1 -0
```

**Give a sub-agent only the skills it needs**, then clean up after the run:

```sh
echo 'skills = ["go-test", "lint"]' > ~/.config/skills-mapper/profiles/go-review.toml
sm map --profile go-review ~/runs/review-42   # map: +2 -0
# ... run the sub-agent with ~/runs/review-42 as its skills folder ...
sm unmap ~/runs/review-42                     # unmap: -2
```

**Run an agent with exactly one skill** (for example, to test a skill in
isolation). pi supports this directly; `--no-skills` disables discovery and
`--skill` loads only the named folder:

```sh
run=$(mktemp -d)
sm map "$run" using-skills-mapper
pi --no-skills --skill "$run"
sm unmap "$run" && rm -rf "$run"
```

Claude Code cannot be limited to chosen skills. `CLAUDE_CONFIG_DIR="$run/claude"`
with `sm map "$run/claude/skills" <skill>`, started from an empty folder,
removes the other personal and project skills, but built-in skills always load,
and a claude.ai login also brings the account's synced skills and any
organization-pushed plugins. A Console API key (`ANTHROPIC_API_KEY`, optionally
with `claude --bare`) should avoid those, but that is untested. Do not promise a user a
one-skill Claude Code session.

**Provision a container home with real copies** (symlinks into your home would
not resolve inside the container):

```sh
sm sync --agent-home ~/containers/worker --copy   # -> ~/containers/worker/.claude/skills/<name>/
sm clean --agent-home ~/containers/worker         # remove them again
```

> `ms ~/.claude/skills` takes only personal skills. `ms ~/.claude` walks the
> whole tree **including `~/.claude/plugins`**, pulling in plugin skills (which
> Claude Code then sees twice). `ms` prints a `note:` line when it wrote plugin
> skills — review third-party skills before enabling them.

## agents.toml

Location: `$XDG_CONFIG_HOME/skills-mapper/agents.toml` (default
`~/.config/skills-mapper/agents.toml`). Format:

```toml
[store]                     # optional: extra read-only stores; keys are labels only
store1 = "~/team-skills"

[agents]
claude-code = "/home/you/.claude/skills"
copilot     = "~/.copilot/skills"
```

- Values may use a leading `~` and `$VAR`; the result must be absolute. An
  **undefined or empty** `$VAR` is a hard error (never silently `/skills`).
- Only `[agents]` and `[store]` are allowed; unknown keys or a wrong-shaped
  `agents`/`store` value are rejected loudly.
- A dir that is `$HOME` or an ancestor of it is refused (too broad to manage).
- Two agents resolving to the same real dir collapse to one (warned).

Well-known agents `sm probe` / `sm init` know about:

| Name | Default dir | Binary |
| --- | --- | --- |
| `claude-code` | `~/.claude/skills` | `claude` |
| `copilot` | `~/.copilot/skills` | `copilot` |
| `hax` | `~/.config/hax/skills` | `hax` |
| `pi` | `~/.pi/agent/skills` | `pi` |
| `oh-my-pi` | `~/.config/agents/skills` | `omp` |
| `kit` | `~/.config/kit/skills` | `kit` |

Any other agent works too — add it to `agents.toml` by hand.

## `sm status` output

```
store: 2 skills (~/.local/share/skills)
claude-code    owned=2 missing=0 unmanaged=0 dangling=0  ~/.claude/skills
```

| Count | Meaning | Fix |
| --- | --- | --- |
| `owned` | `sm`'s own link/copy, intact | — |
| `missing` | Store skill not present in the agent dir | `sm sync` |
| `unmanaged` | A real dir / foreign entry at that name; `sm` won't touch it | Move it aside, then `sm sync` |
| `dangling` | Recorded entry whose store skill is gone, or an `sm` link whose target moved | `sm sync` repoints/removes |

A healthy agent shows `missing=0 unmanaged=0 dangling=0`. `sm status` with no
`--agent-home` also reports **orphaned / aliased / provisioned / mapped / unclassifiable**
state targets (directories in state that no configured agent maps).

## Symlink vs copy mode

- **Symlink (default)**: `<agent>/<name>` → `store/<name>`. Store edits are seen
  instantly. Smallest, fastest, preferred.
- **Copy (`--copy`)**: real copied directories, for sandboxed/container homes
  where symlinks don't work. Each copy carries a `.sm-copy` provenance marker;
  **every sync refreshes** owned copies so they track store edits. A dir is a
  mode: switch one by running `sm clean` on it first, then sync in the other mode.

## Multiple stores

Default store precedence: `--store DIR` > `$SM_DEFAULT_STORE_DIR` >
`$XDG_DATA_HOME/skills`. Without `--store`, `sm sync`/`status`/`map` read the
default store **plus** every `[store]` value.

- **`--store DIR` reads only `DIR`**: `[store]` entries and
  `SM_DEFAULT_STORE_DIR` are ignored for that run (a `sync` will prune links to
  skills that live only in the other stores; a plain `sm sync` restores them).
- A skill name in two stores is an error (`skill "<name>" is in more than one
  store: <a> and <b>`); nothing changes. Keep each skill in one store.
- A missing `[store]` folder (unmounted share) is an error; nothing changes.
- A `[store]` entry that is the same folder as the default store or another
  entry (incl. via symlink) is read once. A store nested in another is an error
  (`stores <a> and <b> overlap`).
- `SM_DEFAULT_STORE_DIR` set but empty, or relative, is an error.
- `sm status` prints one `store:` line per store (default first).
- Moving a skill between stores is fine: the next sync repoints it (`~1`).

## Advanced flags

- `--store DIR` (`sync`, `status`, `map`): use **only** `DIR` as the store;
  ignores `[store]` and `SM_DEFAULT_STORE_DIR`.
- `--agent-home DIR` (`sync`, `status`, `clean`): re-root every agent dir from
  `$HOME` into `DIR` (e.g. `~/.claude/skills` → `DIR/.claude/skills`). Used to
  provision a skills layout for another process launched with `DIR` as its
  `HOME` (containers). Agent dirs must be under `$HOME`. `clean --agent-home`
  removes a provisioned layout; `clean --orphans` leaves provisioned targets alone.
- `--allow-empty` (`sync`): permit a run where the store has **zero** skills to
  prune every recorded entry. Refused by default, because an unmounted volume or
  a mistyped `--store` looks exactly like an empty store and would wipe the whole
  setup.

## Safety model (why a run may refuse)

`sm`/`ms` are deliberately strict; a refusal is protecting the setup:

- **World-writable store** → refused (someone could plant/swap a skill).
- **Empty store** that would prune recorded entries → refused unless `--allow-empty`.
- **Agent dir == `$HOME` or an ancestor**, or **overlapping the store** → refused.
- **World-writable target dir** when adding links/copies → that agent is skipped.
- **Removals are identity-checked**: only a link whose `readlink` still equals the
  recorded target, or a copy whose `.sm-copy` marker names the recorded store
  path, is ever removed. A link you re-pointed or a real dir you created is left
  in place and its stale record dropped.
- `ms` never moves or deletes source skills, and refuses a destination that
  overlaps the source.
- `install-skill` refuses to overwrite a differing skill without `--force`, and
  never leaves a partial skill directory in the store.

## Files and locations

`$XDG_CONFIG_HOME` defaults to `~/.config`, `$XDG_DATA_HOME` to `~/.local/share`
(a relative value is ignored).

| Path | What |
| --- | --- |
| `$XDG_DATA_HOME/skills/` | The default store (unless `$SM_DEFAULT_STORE_DIR` is set) |
| `$XDG_CONFIG_HOME/skills-mapper/agents.toml` | Agents to mirror into |
| `$XDG_CONFIG_HOME/skills-mapper/profiles/<name>.toml` | `sm map --profile` skill lists (`skills = [...]`), hand-written |
| `$XDG_DATA_HOME/skills-mapper/state.json` | `sm`'s record of links/copies it owns (`0600`) |
| `$XDG_DATA_HOME/skills-mapper/state.json.lock` | Lock shared by `sm sync`, `sm map`, `sm unmap`, `sm clean`, `ms` |
| `$XDG_DATA_HOME/skills-mapper/ingest-log.json` | `ms` ingest ledger (`0600`) |
| `<agent dir>/<name>/.sm-copy` | Copy-mode provenance marker |
| `<dir>/.sm-stage-*`, `<dir>/.sm-old-*` | Temp staging/set-aside during copy/replace |

The `skills-mapper` data dir is created `0700`; `sm sync`/`sm clean` tighten an
existing one you own to `0700`, and so do `sm map` and `sm unmap`.

## Troubleshooting

| Symptom | Cause / fix |
| --- | --- |
| `... exists and is not managed by sm; skipping` | A real dir sits at that name (ingested originals left in place). Move it aside, `sm sync`. |
| `... is managed by sm in copy mode; run 'sm clean' ...` | Name owned in the other mode. `sm clean` that dir, then sync in the mode you want. |
| `store ... has no skills, but sm recorded entries ...` | Store looks empty (unmounted? wrong `--store`?). Fix it, or pass `--allow-empty` if truly empty. |
| `undefined or empty environment variable $X` | An `agents.toml` value used an unset `$VAR`. |
| `skill "<name>" is in more than one store: ...` | Same name in two stores. Remove one copy. |
| `stores <a> and <b> overlap; ...` | One store is nested inside another. Move it out, or list only the outer one. |
| `SM_DEFAULT_STORE_DIR is set but empty` / `... is not an absolute path` | Fix or unset the variable. |
| Store skill skipped as `illegal skill name` / `name mismatch` | Dir name must match the regex **and** equal the frontmatter `name`. |
| `no agents enabled in agents.toml` | Nothing is uncommented in `agents.toml`; run `sm probe` or edit it. |
| `install-skill` exits `3` | A different `using-skills-mapper` already in the store; re-run with `--force` to replace it. |
| `sm map: unknown skills: <names>` / `unusable skills: <names>` | A profile name is not in the store, or is there but non-conforming. Nothing was placed; fix the name or the store entry. |
| `mapped target: <dir> (folder gone; ...)` | The map folder was deleted by hand; its record remains. Run `sm clean --orphans` to drop it. |
| `sm map: invalid profile name "<x>"` | `--profile` takes a plain name; pass a path with `--from` instead. |
| `sm unmap: <dir> is not a mapped target` | The folder was not made by `sm map` (or was already unmapped). For a `sync` agent dir use `sm clean`. |
| Something looks off | Start with `sm status`, then `sm sync --dry-run`. |

## Installing this skill from a source folder

Besides `install-skill` (which installs the copy embedded in the binary), the
skill can be ingested from a source directory with `ms`. If you have a `skill/`
folder containing this skill, `ms ./skill` copies it into the store as
`~/.local/share/skills/using-skills-mapper` (ms names the store entry from the
frontmatter `name`, not from the source directory, so no renaming is needed),
then `sm sync` mirrors it to the agents. Preview with `ms --dry-run -v ./skill`.
Do **not** install it with a plain `cp` of a differently named directory: `sm`
skips a store entry whose directory name differs from the frontmatter `name`.
