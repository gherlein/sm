---
name: sm-cli
description: Use when driving the sm and ms CLIs (skills-mapper) to manage AI-agent skills - placing skills from source folders into each agent's folder (sm sync/status/clean/probe/init), writing JSON configs and profile configs chosen with --config (sources, dests, skills, copy mode) such as a sub-agent's run dir or a container home, sample configs and profile recipes, keeping configs in dotfiles or GNU Stow, upgrading from agents.toml (sm migrate) or finding stale duplicate sm/ms installs on PATH, ingesting an agent's existing skills into the store (ms), installing or printing the carried skill (sm/ms install-skill --dir and print-skill), or diagnosing owned/missing/unmanaged/dangling output. Also use when building a tool, in any language, that carries and installs its own skill (implementing install-skill and print-skill so the tool is sm-aware).
---

# Using skills-mapper (`sm` and `ms`)

## Overview

AI coding agents share a skill *format* (a directory holding a `SKILL.md`) but
each keeps skills in its own folder (Claude Code `~/.claude/skills`, Copilot
`~/.copilot/skills`, ...). **skills-mapper** keeps skills in agent-neutral
**source folders** (by default the **store**, `~/skills`) and places them into
every agent's folder.

- **`sm`** (skills-mapper) places skills *out* from the sources into **dests**.
- **`ms`** (the reverse) ingests an agent's existing skills *into* the store.
- A **config** (JSON) says which `sources`, which `dests`, and optionally which
  `skills`. The default config is `~/.config/skills-mapper/config.json`; any
  other config, chosen with `--config`, is a **profile**.

```mermaid
flowchart LR
    existing["agent's own skills<br/>~/.claude/skills"] -- "ms (one-time ingest)" --> store
    producers["git clone / packages /<br/>tool install-skill"] -- write --> store["store<br/>~/skills/&lt;name&gt;"]
    store --> src["a config's sources"]
    src -- "sm sync" --> claude["~/.claude/skills"]
    src -- "sm sync" --> copilot["~/.copilot/skills"]
    src -- "sm sync" --> others["pi, oh-my-pi, hax, kit, ..."]
    src -- "sm sync --config review" --> run["a sub-agent's run folder"]
```

The normal direction of work is: edit skills **in the store**, then `sm sync`.
`ms` is only the on-ramp that seeds the store from skills you already have.

**Linux is the only tested platform** (macOS builds, untested; Windows
unsupported). Build with `make build` (produces `./bin/sm` and `./bin/ms`);
`make install` puts them in `~/.local/bin`. Never run `go build` directly.
`make install-skills SKILLS_DIR=DIR [FORCE=1]` installs the checkout's
`sm-cli` skill into `DIR`; `SKILLS_DIR` is required, with no default.

**Upgrading from 0.3** (there is a `~/.config/skills-mapper/agents.toml` and no
`config.json`)? `sm sync`/`status`/`clean` stop and say `run 'sm migrate'`. Run
`sm migrate --dry-run`, then `sm migrate`; see [Upgrading](#upgrading-from-03).

## Core concepts

- **Skill**: a directory containing `SKILL.md`, which starts with YAML
  frontmatter declaring a `name` (usually a `description` too), then markdown.
  Files beside `SKILL.md` belong to the skill.
- **Store / source folder**: one flat directory, one subdirectory per skill.
  **The directory name must match `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$` and must
  equal the frontmatter `name`**, or `sm` skips the entry with a warning.
  Entries beginning with `.` (e.g. `.git`) are ignored, so a git checkout works
  as a source.
- **Default store**: `$SM_DEFAULT_STORE_DIR` if set, else **`~/skills`**. `ms`
  and `install-skill` write there (or to the folder you name: `ms <src> DIR`,
  `install-skill --dir DIR`).
- **Sources**: the folders a config reads. **Without** a `sources` key: the
  default store, then the 0.3 store `~/.local/share/skills`, each skipped if
  missing. **With** `sources`: exactly the listed folders (each must exist).
- **Dest**: `{"name": ..., "dir": ..., "copy": false}` in a config. `sm` only
  writes into dests of the config it runs with.
- **Ledger**: `sm` records exactly which links/copies it created, **one ledger
  per config**, in **`~/.local/state/skills-mapper/`**. It only ever touches
  entries whose identity still matches that record. Anything placed by hand is
  left alone, and one config's runs never touch another config's entries.
- **Modes**: per dest, *symlink* (default) or *copy* (`"copy": true`). See
  [Symlink vs copy mode](#symlink-vs-copy-mode).

## Quick reference — `sm`

`sm [-v] <command> [flags]` (`-v`/`--verbose` is global, accepted anywhere).
Every command that reads a config takes `--config NAME|PATH`.

| Command | Does | Flags |
| --- | --- | --- |
| `sm sync` | Place the config's skills into each dest (link, or copy for `copy` dests); reconcile removals | `--config`, `--dry-run`, `--allow-empty` |
| `sm status` | Read-only report per dest: `owned/missing/unmanaged/dangling` | `--config` |
| `sm clean` | Remove the links/copies this config's ledger records (identity-checked) | `--config`, `--dest NAME`, `--orphans` |
| `sm probe` | Detect installed agents, add confirmed ones as dests | `--config`, `--yes`, `--dry-run` |
| `sm init` | Write a starter config `{"dests": []}`. Refuses to overwrite | `--config` |
| `sm migrate` | Convert 0.3's `agents.toml`, profiles and `state.json` | `--dry-run` |
| `sm install-skill` | Install the carried `sm-cli` skill into the default store, or `DIR` | `--dir DIR`, `-f`, `--force` |
| `sm print-skill` | Write the carried skill's `SKILL.md` to stdout (nothing installed) | (none) |
| `sm -h` / `--help` / `help` | Usage, plus the live paths on this machine | |

`--config VALUE`: no flag = `~/.config/skills-mapper/config.json`; a value with
`/` or ending in `.json` = that file (`~` expanded, relative to the current
dir); anything else = `~/.config/skills-mapper/VALUE.json`.

No `sm` command takes positional arguments: a stray word is a usage error
(exit 2), so `sm sync now` is refused rather than silently dropping later
flags. An empty flag value (`--config ""`, `--dest ""`, `--dir ""`) is also a
usage error, so an unset shell variable never widens a run to the default
config or every dest.

Exit codes: `0` ok, `1` error, `2` usage error, `3` `install-skill` refused
(target exists and differs; use `--force`).

## Configs

```json
{
  "sources": ["~/skills", "~/team-skills"],
  "dests": [
    { "name": "claude-code", "dir": "~/.claude/skills" },
    { "name": "worker", "dir": "~/containers/worker/.claude/skills", "copy": true }
  ],
  "skills": ["go-test", "lint"]
}
```

| Key | Required | Meaning |
| --- | --- | --- |
| `sources` | no | Folders to read. Absent = default store + `~/.local/share/skills`. `[]` is an error. A listed folder replaces the defaults, so include `~/skills` if you want what `ms`/`install-skill` write. |
| `dests` | yes (`[]` ok) | Where to place. `dir` required; `name` defaults to `dir` and must be unique; `copy: true` = real copies. |
| `skills` | no | Place only these. Absent = every skill. `[]` is an error. An unknown or broken name fails the whole sync, nothing placed. |

- Directories expand a leading `~` and `$VAR`; the result must be absolute. An
  **undefined or empty** `$VAR` is a hard error (never silently `/skills`).
- Strict JSON: unknown keys (`"dest"`), wrong types, trailing content, and
  duplicate dest names are rejected loudly. JSON has no comments.
- A dest that is `$HOME` or an ancestor of it is refused (too broad), and a dest
  may not overlap any source.
- Two dests resolving to the same real dir collapse to one (warned).
- `sm probe`, `sm init` and `sm migrate` write configs atomically, keep the
  file's mode, and follow a symlinked config (dotfiles) so the link survives.

**Profiles.** A profile is just another config, typically with a `skills` list
and one dest. It has its own ledger, so its sync/clean never touch the default
config's agents, and the default config never lists its folders as orphans.
This replaces 0.3's `sm map`/`sm unmap`/`--agent-home`/`--store`/`--copy`.
The ledger follows the config's **path**: before moving or renaming a config,
run `sm clean --config <old path>` (or its old entries become `unmanaged`).

Well-known agents `sm probe` knows about (it writes them as `~/...` dests):

| Name | Default dir | Binary |
| --- | --- | --- |
| `claude-code` | `~/.claude/skills` | `claude` |
| `copilot` | `~/.copilot/skills` | `copilot` |
| `hax` | `~/.config/hax/skills` | `hax` |
| `pi` | `~/.pi/agent/skills` | `pi` |
| `oh-my-pi` | `~/.config/agents/skills` | `omp` |
| `kit` | `~/.config/kit/skills` | `kit` |

Any other agent works too: add a dest by hand.

### Sample configs

Ready-made configs ship in the repo's `examples/configs/` and, from the `.deb`,
in `/usr/share/doc/skills-mapper/examples/configs/` (each explained in the
README there). Copy one into `~/.config/skills-mapper/` and edit it:

| Sample | Use as | Shape |
| --- | --- | --- |
| `everyday.json` | `config.json` | No `sources`, no `skills`; dests for Claude Code, Copilot, pi |
| `multiple-sources.json` | `config.json` | Store + personal + team folders in `sources` |
| `go-review.json` | profile | Four review skills into one sub-agent run folder |
| `project-go.json` | profile | Go skills into `<repo>/.claude/skills` |
| `container-worker.json` | profile | `"copy": true` dests under a container home |

### Profile recipes

- **A folder an agent loads on demand.** Put each profile's skills in its own
  folder, e.g. `{"dests": [{"name": "go-dev", "dir": "~/agent-profiles/go-dev"}],
  "skills": [...]}`, then point the agent at it: `pi --no-skills --skill
  ~/agent-profiles/go-dev`. Several profiles (go-dev, rust-dev, security-review)
  live side by side, each with its own ledger.
- **Project-level skills.** Set the dest to `<repo>/.claude/skills` and add that
  path to the repo's `.gitignore`: the entries are symlinks into the user's
  home and must not be committed.
- **Choosing the skills.** Read each candidate's `description` in the sources
  first (`awk '/^description:/' <source>/*/SKILL.md`), then list only skills
  that exist: an unknown name fails the whole sync. Keep domain-specific skills
  (one device, one CLI tool, one database) out of general profiles.
- **Changing a profile.** Edit `skills`, then `sm sync --config <name>`: skills
  that left the list are removed from the dest, new ones added.

### Keeping configs in dotfiles

Configs are hand-edited and safe to version (a dotfiles repo, GNU Stow); the
**state directory is not** (`~/.local/state/skills-mapper/` is machine-specific
and `sm` deletes links based on it).

A ledger is named after the config's **symlink-resolved** path, so turning an
existing `config.json` into a symlink into a dotfiles repo starts a new, empty
ledger, and every existing link would show `unmanaged`. Move it in this order:

```sh
sm clean                                   # remove the links via the old ledger
mv ~/.config/skills-mapper/config.json ~/dotfiles/skills-mapper/.config/skills-mapper/
cd ~/dotfiles && stow skills-mapper        # or ln -s; the config is now a symlink
sm sync                                    # recreate the links under the new ledger
```

Then delete the old, now-empty ledger in `~/.local/state/skills-mapper/` (its
`config` field names the old path). New profiles created directly in the
dotfiles package need no clean: stow them (`stow -R <package>`) and sync.

## Quick reference — `ms`

```
ms [flags] [--] <source> [dest]
```

- `<source>`: a proprietary agent skills folder (e.g. `~/.claude/skills`).
- `[dest]`: destination folder (default: the default store, `~/skills` or
  `$SM_DEFAULT_STORE_DIR`). `sm` reads another `dest` only once a config lists
  it in `sources`.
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
`ms install-skill [--dir DIR] [-f|--force]` and `ms print-skill` behave exactly
like the `sm` ones below.

`ms` **copies; it never moves or deletes your originals.** Output ends with
`ms: +<written> (skipped <n>)`. A per-skill failure is reported and the rest
still ingest (exit `1` if any failed). Its provenance log is
`~/.local/state/skills-mapper/ingest-log.json`.

## The carried skill: `install-skill` and `print-skill`

Both binaries **embed this very skill inside the executable**. Whoever has a
binary has the documentation for it, with nothing else to fetch:

- **`<tool> install-skill`** writes the carried skill into the default store as
  `~/skills/sm-cli` (or `$SM_DEFAULT_STORE_DIR/sm-cli`), then `sm sync` mirrors
  it into each agent. `--dir DIR` installs into `DIR` instead (`~` expanded,
  relative paths from the current dir); `sm` reads `DIR` once a config lists it
  in `sources`. It needs no config, no network, no agents set up; it works on
  a freshly built binary.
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
sm sync                        # mirror the sources into each agent's folder
```

`sm install-skill` and `ms install-skill` install the same skill; run either
one.

**Skills installed by other tools.** Any sm-aware tool's `install-skill` writes
its skill into the default store (or `--dir DIR`). The default config, having
no `skills` list, picks it up on the next `sm sync`; a profile places it only
once its name is added to `skills`. These directories are generated by the
tool and rewritten by its next `install-skill --force`, so in a git-backed
store either leave them untracked or add them to the store's `.gitignore`
rather than committing copies that drift. Prefer this over copying files by hand: it always writes the correct store
entry name (`sm-cli`) regardless of where the binary lives.

## Building a skill-aware tool

When writing or changing a tool (any language) so it carries its own skill
and installs it with `install-skill` / `print-skill`, follow the bundled
guide and finish with the bundled check script:

- `references/building-skill-aware-tools.md`: ordered steps (skill layout,
  carrying it inside the executable per language, resolving the store with
  `--dir`, then `SM_DEFAULT_STORE_DIR`, then `~/skills`, crash-safe install,
  refuse vs `--force`, `print-skill`, exit statuses).
- `references/check-install-skill.sh`: run
  `bash <store>/sm-cli/references/check-install-skill.sh '<tool command>' <skill-name>`;
  the tool is done only when it prints `all checks passed`.

Both files exist only in the installed skill (`sm install-skill`), not in
`print-skill` output. Without them, follow the specification directly:
https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md
(version 0.7: default store `~/skills`, required `--dir`; tools built for older
versions still install into `~/.local/share/skills`, which `sm` reads by
default).

## Typical workflows

**First-time setup** (adopt Claude Code's existing skills, then mirror to all):

```sh
ms ~/.claude/skills                 # 1. copy existing skills into ~/skills
mv ~/.claude/skills ~/claude-skills-backup  # 2. move originals aside (see below)
sm probe                            # 3. detect agents -> config.json dests (y/N each)
sm sync --dry-run                   # 4. preview
sm sync                             # 5. apply
sm status                           # 6. verify: all missing/unmanaged/dangling = 0
```

Step 2 matters: `ms` only *copies*. If the real directories stay in
`~/.claude/skills`, `sm` refuses to replace them and every sync warns
`... exists and is not managed by sm; skipping`. Moving them aside lets `sm
sync` recreate the folder as links. **Before moving**, read the `ms` warnings:
a skill `ms` skipped (bad frontmatter, a symlinked skill without
`--follow-symlinks`) is not in the store and would then live only in the backup.
Keep the backup *outside* `~/.claude` so a later `ms ~/.claude` does not re-ingest it.

**Day to day** (every routine ends with `sm sync`; it is always safe to re-run):

| You want to | Do this |
| --- | --- |
| Add/edit a skill | Edit `~/skills/<name>/SKILL.md` (dir name == frontmatter `name`), then `sm sync`. In symlink mode an *edit* to an existing skill is live immediately; a *new* skill needs the sync. |
| Pull from a git-backed store | `git -C ~/skills pull`, then `sm sync` (deletions are unlinked). |
| Remove a skill | Delete its store dir, then `sm sync`. |
| Read another folder too | Add `"sources": ["~/skills", "<other>"]` to `config.json`, then `sm sync`. |
| Start using another agent | `sm probe` (or add a dest), then `sm sync`. |
| Stop using an agent | Remove its dest from `config.json`, then `sm clean --orphans`. |
| Adopt skills an agent made itself | `ms <agent skills folder>`, then `sm sync`. |
| Give one run only some skills | Write a profile config (`skills` + one dest), `sm sync --config <name>`. |
| Undo a profile | `sm clean --config <name>` (the folder stays). |
| Undo everything | `sm clean`, plus `sm clean --config <name>` for each profile in `~/.config/skills-mapper/`. |

**Write a new skill and share it with every agent:**

```sh
mkdir -p ~/skills/commit-msg
$EDITOR ~/skills/commit-msg/SKILL.md   # frontmatter name: commit-msg
sm sync                                # sync: claude-code +1 -0   copilot +1 -0
```

**Give a sub-agent only the skills it needs**, then clean up after the run:

```sh
cat > ~/.config/skills-mapper/go-review.json <<'EOF'
{ "dests": [{ "name": "run", "dir": "~/runs/review-42" }], "skills": ["go-test", "lint"] }
EOF
sm sync --config go-review     # sync: run +2 -0
# ... run the sub-agent with ~/runs/review-42 as its skills folder ...
sm clean --config go-review    # clean: run -2
```

**Run an agent with exactly one skill** (for example, to test a skill in
isolation). pi supports this directly; `--no-skills` disables discovery and
`--skill` loads only the named folder:

```sh
run=$(mktemp -d)
printf '{"dests":[{"dir":"%s/skills"}],"skills":["sm-cli"]}\n' "$run" > "$run/only.json"
sm sync --config "$run/only.json"
pi --no-skills --skill "$run/skills"
sm clean --config "$run/only.json" && rm -rf "$run"
```

Claude Code cannot be limited to chosen skills. A profile whose dest is
`$run/claude/skills`, with `CLAUDE_CONFIG_DIR="$run/claude"` and started from
an empty folder, removes the other personal and project skills, but built-in
skills always load, and a claude.ai login also brings the account's synced
skills and any organization-pushed plugins. A Console API key
(`ANTHROPIC_API_KEY`, optionally with `claude --bare`) should avoid those, but
that is untested. Do not promise a user a one-skill Claude Code session.

**Provision a container home with real copies** (symlinks into your home would
not resolve inside the container):

```sh
cat > ~/.config/skills-mapper/worker.json <<'EOF'
{ "dests": [{ "name": "claude-code", "dir": "~/containers/worker/.claude/skills", "copy": true }] }
EOF
sm sync --config worker     # -> ~/containers/worker/.claude/skills/<name>/ (real dirs)
sm clean --config worker    # remove them again
```

> `ms ~/.claude/skills` takes only personal skills. `ms ~/.claude` walks the
> whole tree **including `~/.claude/plugins`**, pulling in plugin skills (which
> Claude Code then sees twice). `ms` prints a `note:` line when it wrote plugin
> skills; review third-party skills before enabling them.

## Installing, upgrading and checking the binaries

```sh
# Debian/Ubuntu: install or upgrade to a release
arch=$(dpkg --print-architecture)
ver=$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/gherlein/sm/releases/latest | sed 's|.*/v||')
curl -fLO https://github.com/gherlein/sm/releases/download/v${ver}/skills-mapper_${ver}_linux_${arch}.deb
sudo apt install ./skills-mapper_${ver}_linux_${arch}.deb
# Homebrew
brew update && brew upgrade skills-mapper
```

**Check for stale copies after any install or upgrade.** Different install
methods put binaries in different directories, and an older copy earlier on
`PATH` silently wins:

```sh
type -a sm ms          # every copy, in PATH order; the first one runs
sm --version; ms --version
```

Both must report the same, current version. An `ms` that rejects `--version`
predates 0.3. Remove the losers: `brew uninstall skills-mapper` for an old
formula, or delete a stray file left by a source build's `make install` (it
installs into Homebrew's `bin` when brew is present, so it can sit there
without being a formula). After removing one, run `hash -r` in the shell.

## Upgrading from 0.3

`sm migrate` (preview with `--dry-run`) converts in one step and keeps
ownership of every existing link and copy, so the next `sm sync` is `+0 -0`:

- `agents.toml` `[agents]` → `config.json` `dests` (a dir that held only copies
  gets `"copy": true`).
- No `[store]` and no `SM_DEFAULT_STORE_DIR` → no `sources` (the defaults read
  `~/skills` and the old `~/.local/share/skills`). Otherwise `sources` =
  `SM_DEFAULT_STORE_DIR` or `~/skills` (created) + the old store + every
  `[store]` folder.
- `~/.local/share/skills-mapper/state.json` → `config.json`'s ledger in
  `~/.local/state/skills-mapper/`.
- Each `sm map` folder → `map-<folder>.json` (its own ledger); `sm clean
  --config map-<folder>` replaces `sm unmap`. A map folder that is also an
  agent's dir stays with `config.json`; one that no longer exists is dropped.
- Each `profiles/<name>.toml` → `<name>.json` with `skills` and **no dests**
  yet (add one).
- Refuses if `config.json` exists; writes `config.json` last; leaves every old
  file in place. Delete the old files once `sm status` looks right.

Before migrating, fix stale binaries (see above): an old `ms` still uses the
0.3 lock and ledger. After migrating, `sm status` must show the same `owned`
count as before for each agent; the next `sm sync` may add skills that were in
the store but never linked. Then archive and remove
`~/.config/skills-mapper/agents.toml`, `profiles/`, and
`~/.local/share/skills-mapper/` (`ms` copies its ingest log to
`~/.local/state/skills-mapper/` on its next write; copy it by hand to keep it
sooner). Delete `~/.local/share/skills/` too once nothing listed in `sources`
needs it: a config with a `sources` list never reads it.

## `sm status` output

```
config: ~/.config/skills-mapper/config.json
source: 2 skills (~/skills)
claude-code    owned=2 missing=0 unmanaged=0 dangling=0  ~/.claude/skills
```

| Count | Meaning | Fix |
| --- | --- | --- |
| `owned` | `sm`'s own link/copy, intact | none |
| `missing` | Wanted skill not present in the dest | `sm sync` |
| `unmanaged` | A real dir / foreign entry at that name (or another config's entry); `sm` won't touch it | Move it aside, then `sm sync` |
| `dangling` | Recorded entry no longer wanted (gone from the sources, or dropped from `skills`), or an `sm` link whose target moved | `sm sync` repoints/removes |

A healthy dest shows `missing=0 unmanaged=0 dangling=0`. `sm status` also
reports **orphaned / aliased / unclassifiable** targets of this config's ledger
(directories that are no longer dests). With a `skills` list it prints
`skills: <n> listed in the config`, and warns when a listed skill is missing.
`source: none` means none of the default folders exists.

## Symlink vs copy mode

- **Symlink (default)**: `<dest>/<name>` → `<source>/<name>`. Source edits are
  seen instantly. Smallest, fastest, preferred.
- **Copy (`"copy": true`)**: real copied directories, for sandboxed/container
  homes where symlinks don't work. Each copy carries a `.sm-copy` provenance
  marker; **every sync refreshes** owned copies so they track source edits. A
  dir is a mode: after flipping `copy`, run `sm clean --dest <name>` first, then
  sync.

## Safety model (why a run may refuse)

`sm`/`ms` are deliberately strict; a refusal is protecting the setup:

- **None of the default sources exists** → `sync` refuses (`no source folder
  exists`); create `~/skills` or list `sources`.
- **A listed source is missing** (unmounted share?) → refused, nothing changed.
- **World-writable source** → refused (someone could plant/swap a skill).
- **Sources with no skills** that would prune recorded entries → refused unless
  `--allow-empty`.
- **Same skill name in two sources** → refused; keep it in one.
- **`skills` names an unknown skill** → refused, nothing placed.
- **Dest == `$HOME` or an ancestor**, or **overlapping a source** → refused.
- **World-writable target dir** when adding links/copies → refused with a
  `chmod o-w` hint.
- **Removals are identity-checked**: only a link whose `readlink` still equals the
  recorded target, or a copy whose `.sm-copy` marker names the recorded source
  path, is ever removed. A link you re-pointed or a real dir you created is left
  in place and its stale record dropped.
- **One run at a time**: `sync`, `clean`, `migrate` and `ms` share one lock,
  `~/.local/state/skills-mapper/sm.lock`, whatever config they use.
- `ms` never moves or deletes source skills, and refuses a destination that
  overlaps the source.
- `install-skill` refuses to overwrite a differing skill without `--force`, and
  never leaves a partial skill directory in the store.

## Files and locations

`$XDG_CONFIG_HOME` defaults to `~/.config`, `$XDG_STATE_HOME` to
`~/.local/state`, `$XDG_DATA_HOME` to `~/.local/share` (a relative value is
ignored).

| Path | What |
| --- | --- |
| `~/skills/` | The default store (unless `$SM_DEFAULT_STORE_DIR` is set); `ms` and `install-skill` write here |
| `~/.local/share/skills/` | The 0.3 store; still a default source, never written |
| `~/.config/skills-mapper/config.json` | The default config (hand-edited; fine in dotfiles) |
| `~/.config/skills-mapper/<name>.json` | Profiles, used with `--config <name>` |
| **`~/.local/state/skills-mapper/`** | **State, private (`0700`); never sync or commit it** |
| `~/.local/state/skills-mapper/<config>-<hash>.state.json` | One ledger per config: the links/copies it owns (`0600`); the `config` field names its config |
| `~/.local/state/skills-mapper/sm.lock` | Lock shared by `sm sync`/`clean`/`migrate` and `ms` |
| `~/.local/state/skills-mapper/ingest-log.json` | `ms` ingest ledger (`0600`) |
| `<dest dir>/<name>/.sm-copy` | Copy-mode provenance marker |
| `<dir>/.sm-stage-*`, `<dir>/.sm-old-*` | Temp staging/set-aside during copy/replace |

## Troubleshooting

| Symptom | Cause / fix |
| --- | --- |
| `config.json does not exist, but agents.toml from an earlier release does; run 'sm migrate'` | Upgraded from 0.3. `sm migrate`. |
| `load .../config.json: ... no such file (run 'sm init' or 'sm probe' to create it)` | No config yet (or a wrong `--config`). |
| `json: unknown field "<key>"` | Typo in the config (e.g. `"dest"`). |
| `no source folder exists (looked in ~/skills, ~/.local/share/skills)` | No default source exists. Create `~/skills`, run `ms`/`install-skill`, or add `sources`. |
| `... exists and is not managed by sm; skipping` | A real dir (ingested originals left in place) or another config's entry sits at that name. Move it aside, `sm sync`. |
| `... is managed by sm in copy mode; run 'sm clean' ...` | The dest's `copy` setting was flipped. `sm clean --dest <name>`, then sync. |
| `source ... has no skills, but sm recorded entries ...` | Sources look empty (unmounted? typo?). Fix them, or pass `--allow-empty` if truly empty. |
| `<config>: unknown skills: <names>` | The `skills` list names skills not in the sources. Nothing was placed. |
| `undefined or empty environment variable $X` | A config value used an unset `$VAR`. |
| `skill "<name>" is in more than one store: ...` | Same name in two sources. Remove one copy. |
| `stores <a> and <b> overlap; ...` | One source is nested inside another. List only the outer one. |
| `SM_DEFAULT_STORE_DIR is set but empty` / `... is not an absolute path` | Fix or unset the variable. |
| Source skill skipped as `illegal skill name` / `name mismatch` | Dir name must match the regex **and** equal the frontmatter `name`. |
| `no dests in <config>` | The config has no dests; run `sm probe` or edit it. |
| `install-skill` exits `3` | A different `sm-cli` already in the store; re-run with `--force` to replace it. |
| Entries `unmanaged` after moving a config file, or after turning it into a dotfiles symlink | Its ledger stayed with the old path. Restore the old file, `sm clean --config <old path>`, move it, `sm sync`. See [Keeping configs in dotfiles](#keeping-configs-in-dotfiles). |
| `ms` prints usage for `--version`, or behaves like an old release | A stale `ms` is earlier on `PATH`. `type -a sm ms`; remove the old copy. |
| A tool's skill is missing from a profile but present in the default config | Profiles place only their `skills` list; add the name and `sm sync --config <name>`. |
| `another sm or ms process is running (lock ...)` | Another `sync`/`clean`/`migrate`/`ms` is running. Wait, retry. |
| Something looks off | Start with `sm status`, then `sm sync --dry-run`. |

## Installing this skill from a source folder

Besides `install-skill` (which installs the copy embedded in the binary), the
skill can be ingested from a source directory with `ms`. If you have a `skill/`
folder containing this skill, `ms ./skill` copies it into the store as
`~/skills/sm-cli` (ms names the store entry from the frontmatter `name`, not
from the source directory, so no renaming is needed), then `sm sync` mirrors it
to the agents. Preview with `ms --dry-run -v ./skill`. Do **not** install it
with a plain `cp` of a differently named directory: `sm` skips a store entry
whose directory name differs from the frontmatter `name`.
