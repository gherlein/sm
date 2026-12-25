<p align="center">
  <img src="images/sm-logo.png" alt="skills-mapper logo: a Go gopher in a central burrow with tunnels to six agent burrows" width="313">
</p>

# skills-mapper (`sm` and `ms`)

AI coding agents have converged on a skill *format* (a directory with a
`SKILL.md`), but each commercial agent keeps its skills in its own proprietary
location: Anthropic's Claude Code reads `~/.claude/skills`, GitHub Copilot
reads `~/.copilot/skills`, and so on. A skill written for one has to be copied
by hand into every other agent's folder. skills-mapper keeps your skills in
agent-neutral **source folders** (by default one **store**, `~/skills`) and
mirrors them into every agent's folder: `sm` places them in each **dest** a
config names, and `ms` is the on-ramp that copies the skills you already have
into the store.

> [!WARNING]
> **Claude Code signed in with a claude.ai account: `sm` cannot control which
> skills it sees.** On top of whatever `sm` places, Claude Code always loads
> the skills attached to your claude.ai account (`claude.ai sync` in
> `/skills`), the plugins your organization pushes (`locked by plugin`), and its
> own built-in skills. That holds with a separate `CLAUDE_CONFIG_DIR` and inside
> a container, because those skills come with the login, not from a folder. So
> `sm sync` still delivers your skills to Claude Code, but no config can keep
> those other skills out, and an "only these skills" run is not possible. Signing in with a Console API key (`ANTHROPIC_API_KEY`) instead
> should avoid the account skills, but that is untested. Agents that load only
> what is on disk, such as pi, do not have this problem. See
> [Run an agent with only one skill](#run-an-agent-with-only-one-skill).

> **Tested on Linux only.** macOS builds but has not been tested; Windows is
> unsupported. See [Limitations](#limitations).

```mermaid
flowchart LR
    existing["skills an agent already has<br/>~/.claude/skills"] -- "ms (one-time ingest)" --> store
    producers["producers<br/>git clone, packages,<br/>tool install-skill"] -- "write" --> store["default store<br/>~/skills/&lt;name&gt;<br/>(or $SM_DEFAULT_STORE_DIR)"]
    extras["other source folders<br/>listed in a config's sources"] -- "merged by name" --> sources
    store --> sources["a config's sources"]
    sources -- "sm sync" --> claude["~/.claude/skills/&lt;name&gt;"]
    sources -- "sm sync" --> copilot["~/.copilot/skills/&lt;name&gt;"]
    sources -- "sm sync" --> others["pi, oh-my-pi, hax, kit,<br/>or any custom agent"]
    sources -- "sm sync --config review<br/>(a profile: chosen skills)" --> run["a sub-agent's run folder"]
```

Background: [`VISION.md`](VISION.md) (why), [`docs/DESIGN.md`](docs/DESIGN.md)
(how), [`SKILLS-DIRECTORY-SPEC.md`](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILLS-DIRECTORY-SPEC.md) (the store
contract).

## Why this exists, and what we propose

Skills are worth reusing across agents, yet nothing says where they should live
on disk. `AGENTS.md` standardizes repository-level instructions for coding
agents, but there is no equivalent specification for the user-global skills
directory: every vendor chose its own path, so a skill you wrote or installed
for one agent is invisible to the others.

Two proposals in this repository address that, and `sm` and `ms` bridge the gap
until agents adopt them:

1. **A standard place for skills.** The
   [Skills Directory Specification](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILLS-DIRECTORY-SPEC.md) proposes one
   agent-neutral store with one directory per skill. An agent that reads the
   store directly needs no mapping. Since version 0.4 the store is
   **`~/skills`** (or `$SM_DEFAULT_STORE_DIR` when set); the earlier
   `~/.local/share/skills` is a legacy location that `sm` still reads by
   default, so tools that install there keep working (see
   [Sources and the default store](#sources-and-the-default-store)).
2. **Tools that carry their own skill.** The
   [Skill Self-Installation Specification](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md) proposes that a
   command-line tool, especially one written in Go, embeds its own skill in the
   executable (with `//go:embed`) and exposes two fixed subcommands.
   `<tool> print-skill` writes the skill to standard output, so an agent can
   learn about a tool it has never seen, dynamically, with nothing installed.
   `<tool> install-skill` writes the skill into the store (or into the folder
   given with `--dir`), and `sm sync` then maps it into the default skills
   folder of whichever coding agents the user prefers. Whoever has the binary gets the documentation for it, and the
   skill and the tool ship as one artifact. **`sm` and `ms` implement this
   specification:** each carries this repository's own skill and installs it
   with `sm install-skill` (or `ms install-skill`), or prints it to stdout with
   `print-skill` (see [Command reference](#command-reference)).

Until agents read the standard place themselves, a mapping step is needed in
both directions: `ms` maps skills *from* an agent's proprietary folder *into*
the store, and `sm` maps the store *out to* each agent's folder. Both
specifications are proposals (drafts), not adopted standards.

## Contents

- [Why this exists, and what we propose](#why-this-exists-and-what-we-propose)
- [Install](#install)
- [Quick start](#quick-start)
- [Upgrading from 0.3: `sm migrate`](#upgrading-from-03-sm-migrate)
- [Day to day](#day-to-day)
- [Examples](#examples)
- [Profiles: other configs](#profiles-other-configs)
- [Concepts](#concepts)
- [Getting skills into the store](#getting-skills-into-the-store)
- [Sources and the default store](#sources-and-the-default-store)
- [Configuration](#configuration)
- [Command reference](#command-reference)
- [Copy mode](#copy-mode)
- [Safety and trust model](#safety-and-trust-model)
- [Limitations](#limitations)
- [Troubleshooting](#troubleshooting)
- [Uninstall](#uninstall)
- [Files and locations](#files-and-locations)
- [Development](#development)
- [Tools that carry their own skill](#tools-that-carry-their-own-skill)
- [Credits](#credits)

## Install

`sm` and `ms` are static binaries for Linux (x86_64 and aarch64). macOS
binaries are built too but are untested. Every method below installs both, and
`sm --version` shows which version you have.

### Debian and Ubuntu: install or upgrade in one step

```sh
arch=$(dpkg --print-architecture)   # amd64 or arm64
ver=$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/gherlein/sm/releases/latest | sed 's|.*/v||')
curl -fLO https://github.com/gherlein/sm/releases/download/v${ver}/skills-mapper_${ver}_linux_${arch}.deb
sudo apt install ./skills-mapper_${ver}_linux_${arch}.deb
```

This installs the newest release's `skills-mapper` package: `sm` and `ms` into
`/usr/bin`, and this README into `/usr/share/doc/skills-mapper/`. There is no
apt repository yet, so run the same lines again to upgrade. `sudo apt remove
skills-mapper` removes the binaries (see [Uninstall](#uninstall) for the rest).
`make deb` builds the same packages from a checkout into `dist/`.

### Homebrew

```sh
brew tap gherlein/tap
brew trust gherlein/tap
brew install skills-mapper
```

Homebrew refuses to load formulae from a tap it does not trust, so the `brew
trust` step is required. One formula installs both `sm` and `ms`; `brew upgrade
skills-mapper` picks up new releases. The formula installs prebuilt static
binaries that need nothing else: no Go toolchain, no libraries.

Prebuilt `.tar.gz` archives holding both binaries (Linux and macOS, amd64 and
arm64) are also on the [Releases](https://github.com/gherlein/sm/releases) page.

### Go, if you already work in Go

With Go 1.26.2 or later, install the two binaries straight from the module,
with no checkout:

```sh
go install github.com/gherlein/sm/cmd/sm@latest
go install github.com/gherlein/sm/cmd/ms@latest
```

They land in `$GOBIN` (`~/go/bin` by default; put it on your `PATH`). Running
the same lines again upgrades. If you also have a packaged copy, check which one
runs with `type -a sm`.

### From a checkout

Needs Go 1.26.2 or later, `git` and `make`:

```sh
git clone https://github.com/gherlein/sm.git
cd sm
make build      # ./bin/sm and ./bin/ms
make install    # copies both to ~/.local/bin (put it on your PATH)
```

This is also the way to get the other `make` targets and run the tests (see
[Development](#development)).

### Then install the carried skill

Both binaries carry a skill, `sm-cli`, that teaches agents to
drive them. `sm install-skill` writes it into the store (`~/skills`), and the
next `sm sync` mirrors it to your agents. `sm print-skill` prints it without
installing anything.

## Quick start

This walks through a first setup from a checkout. If you installed with the
`.deb`, Homebrew or `go install`, skip to step 2. **Upgrading from 0.3** (you
have `~/.config/skills-mapper/agents.toml`)? Run `sm migrate` instead of steps
2 to 4; see [Upgrading from 0.3](#upgrading-from-03-sm-migrate).

```sh
# 0. Get the source (run everything below from the checkout).
git clone https://github.com/gherlein/sm.git
cd sm

# 1. Build and install both binaries.
make build                 # ./bin/sm and ./bin/ms
make install               # ~/.local/bin/sm and ~/.local/bin/ms

# 2. Put skills into the store. Either adopt the skills Claude Code already has:
ms ~/.claude/skills
#    ...or clone a skills repository laid out as one directory per skill:
#    git clone <your-skills-repo-url> ~/skills

# 3. Only if you used ms in step 2: move the originals out of the agent folder
#    (see "After ingesting" below for why).
mv ~/.claude/skills ~/claude-skills-backup

# 4. Tell sm which agents you use. It asks y/N for each one it detects and
#    writes ~/.config/skills-mapper/config.json.
sm probe

# 5. Preview, apply, check.
sm sync --dry-run
sm sync
sm status
```

What a run looks like with two personal Claude Code skills and Copilot
installed (paths shortened to `~`):

```
$ ms ~/.claude/skills
ms: +2 (skipped 0)
$ mv ~/.claude/skills ~/claude-skills-backup
$ sm probe
add claude-code (~/.claude/skills)? [y/N] y
add copilot (~/.copilot/skills)? [y/N] y
added to ~/.config/skills-mapper/config.json: claude-code, copilot
$ cat ~/.config/skills-mapper/config.json
{
  "dests": [
    {
      "name": "claude-code",
      "dir": "~/.claude/skills"
    },
    {
      "name": "copilot",
      "dir": "~/.copilot/skills"
    }
  ]
}
$ sm sync --dry-run
sync: claude-code +2 -0   copilot +2 -0
$ sm sync
sync: claude-code +2 -0   copilot +2 -0
$ sm status
config: ~/.config/skills-mapper/config.json
source: 2 skills (~/skills)
claude-code    owned=2 missing=0 unmanaged=0 dangling=0  ~/.claude/skills
copilot        owned=2 missing=0 unmanaged=0 dangling=0  ~/.copilot/skills
```

`~/.claude/skills/<name>` and `~/.copilot/skills/<name>` are now symlinks into
`~/skills/<name>`. From here on, change skills in the store and run `sm sync`.
`sm` keeps its record of those links in a private ledger under
`~/.local/state/skills-mapper/` (see [Files and locations](#files-and-locations)).

The config has no `sources` key, so it reads the default sources: `~/skills`
and, if it exists, the old store `~/.local/share/skills`. `sm status` prints
absolute paths; the examples in this README show them shortened to `~`. `sm
probe` asks about every agent it detects, including ones found only because
their command is on your `PATH`; answer `n` to skip one.

## Upgrading from 0.3: `sm migrate`

0.4 replaced `agents.toml`, `profiles/*.toml` and `sm map` with JSON configs,
moved the default store to `~/skills`, and moved `sm`'s state to
`~/.local/state/skills-mapper/`. Until you migrate, `sm sync`, `status` and
`clean` stop with:

```
sm: ~/.config/skills-mapper/config.json does not exist, but ~/.config/skills-mapper/agents.toml from an earlier release does; run 'sm migrate' to convert it
```

`sm migrate` converts everything in one step and keeps ownership of every link
and copy `sm` already made, so the next `sm sync` changes nothing that was in
sync:

```
$ sm migrate --dry-run
would create store folder ~/skills (ms and install-skill write here now)
would write ~/.config/skills-mapper/map-review-42.json (from sm map folder ~/runs/review-42: 1 dest(s), 2 skill(s))
would write ~/.config/skills-mapper/go-review.json (from profile go-review: 0 dest(s), 2 skill(s))
would write ~/.config/skills-mapper/config.json (from agents.toml: 2 dest(s))
  ledger ~/.local/state/skills-mapper/config-1a2b3c4d.state.json (14 record(s))
note: ~/.config/skills-mapper/go-review.json has no dests yet: add one before 'sm sync --config go-review'
dry run: nothing written
$ sm migrate
...
left in place: ~/.config/skills-mapper/agents.toml, its profiles folder and ~/.local/share/skills-mapper/state.json; delete them once 'sm status' looks right
$ sm sync
sync: claude-code +0 -0   copilot +0 -0
```

What it does:

- `[agents]` becomes `dests`, names and directories as written. A directory
  that held only `--copy` copies gets `"copy": true`.
- With no `[store]` table and no `SM_DEFAULT_STORE_DIR`, `sources` is left out:
  the new defaults read `~/skills` and your old `~/.local/share/skills`.
  Otherwise `sources` lists `SM_DEFAULT_STORE_DIR` (if set) or `~/skills` and
  the old store, then every `[store]` folder; `~/skills` is created if
  missing.
- The old `state.json` becomes `config.json`'s ledger. Each `sm map` folder
  becomes a config `map-<folder>.json` (that folder as its dest, the mapped
  skills as its `skills`) with its own ledger; `sm clean --config
  map-<folder>` does what `sm unmap` did. A map folder that is also an agent's
  folder stays with `config.json`, and one that no longer exists is dropped.
- Each `profiles/<name>.toml` becomes `<name>.json` with its `skills` and no
  dests yet: add a dest, then `sm sync --config <name>`.
- It refuses if `config.json` already exists, writes `config.json` last (so an
  interrupted run can simply be repeated), and leaves every old file in place.
  `ms` carries its ingest log over to the new location on its next write.

If you scripted `sm map`, `sm unmap`, `--store`, `--agent-home`, `--copy` or
`--agent`, see [Profiles](#profiles-other-configs) and
[Copy mode](#copy-mode) for what replaces each.

## Day to day

Once set up, these are the whole routine. Every one ends with `sm sync`, which
is safe to run any time (use `sm sync --dry-run` to preview).

| You want to | Do this |
| --- | --- |
| Add or edit a skill | Create or edit `~/skills/<name>/SKILL.md` (the directory name must equal the `name` in the frontmatter), then `sm sync`. A new skill needs the sync to appear in each agent; an edit to an existing skill is seen at once in symlink mode. |
| Pull skills from a git-backed store | `git -C ~/skills pull`, then `sm sync`. Skills deleted upstream are unlinked by the sync. |
| Remove a skill | Delete its directory from the store, then `sm sync`. |
| Read skills from another folder too | Add a `sources` list to `config.json` naming every folder, the store included (see [Sources](#sources-and-the-default-store)), then `sm sync`. |
| Start using another agent | `sm probe` (or add a dest to `config.json`), then `sm sync`. |
| Stop using an agent | Remove its dest from `config.json`, then `sm clean --orphans` to remove the links `sm` left there. |
| Check that all is well | `sm status`: every dest should show `missing=0 unmanaged=0 dangling=0`. Warnings about source entries are printed after the `source:` line. |
| Adopt skills an agent made itself | `ms <agent skills folder>`, then `sm sync` (see [Getting skills into the store](#getting-skills-into-the-store)). |
| Give a one-shot run only some skills | Write a profile config naming the skills and the run's folder, then `sm sync --config <name>` (see [Profiles](#profiles-other-configs)). |
| Remove a profile's skills | `sm clean --config <name>`: removes what that config placed; the folder stays. |
| Undo everything | `sm clean` (and `sm clean --config <name>` per profile), then see [Uninstall](#uninstall). |

When something looks off, start with `sm status`, then
[Troubleshooting](#troubleshooting).

### After ingesting

`ms` copies; it never moves or deletes your originals. If you skip step 3, the
originals stay real directories in `~/.claude/skills`, `sm` refuses to replace
them, and every sync warns about each one:

```
warning: claude-code: ~/.claude/skills/emoji exists and is not managed by sm; skipping
sync: claude-code +0 -0   copilot +2 -0
```

Moving the folder aside (step 3) fixes that; `sm sync` recreates
`~/.claude/skills` with links. Before you move it, read the `ms` warnings: a
skill `ms` skipped (invalid frontmatter, a symlinked skill without
`--follow-symlinks`, a `SKILL.md` that is a symlink leaving the skill) is not
in the store and will then exist only in the backup. Keep the backup outside
`~/.claude` so a later `ms ~/.claude` does not ingest it again.

### Ingesting all of `~/.claude` also pulls plugin skills

`ms ~/.claude/skills` takes only your personal skills. `ms ~/.claude` walks the
whole tree, including `~/.claude/plugins`, so it also copies the skills that
Claude Code plugins installed. `sm sync` then links those into
`~/.claude/skills` as well, and Claude Code sees each of them twice (once from
the plugin, once as a personal skill). Ingest the whole tree only when you want
plugin skills in your other agents, and review them first: `ms` prints a
`note:` line whenever it wrote plugin skills (see
[Safety and trust model](#safety-and-trust-model)).

## Examples

Each example starts from the setup in [Quick start](#quick-start), with
Claude Code and Copilot as dests in `config.json`. Paths are shortened to `~`.

### Write a skill once, use it in every agent

Create the skill in the store. The directory name must match `name` in the
frontmatter.

```sh
mkdir -p ~/skills/commit-msg
cat > ~/skills/commit-msg/SKILL.md <<'EOF'
---
name: commit-msg
description: Write a conventional commit message for the staged changes.
---
Read `git diff --staged` and write a one-line conventional commit subject...
EOF
```

```
$ sm sync
sync: claude-code +1 -0   copilot +1 -0
$ sm status
config: ~/.config/skills-mapper/config.json
source: 1 skills (~/skills)
claude-code    owned=1 missing=0 unmanaged=0 dangling=0  ~/.claude/skills
copilot        owned=1 missing=0 unmanaged=0 dangling=0  ~/.copilot/skills
```

Both agents now see `commit-msg`. Later edits to `SKILL.md` show up in both
right away, because each agent's entry is a symlink to the one copy in the
store.

### Add skills someone else published

A skill published as its own repository clones straight into the store, one
directory per skill:

```
$ git clone https://github.com/<someone>/go-test ~/skills/go-test
$ git clone https://github.com/<someone>/lint    ~/skills/lint
$ sm sync
sync: claude-code +2 -0   copilot +2 -0
```

Read a skill before you add it: an agent follows its instructions with the
agent's own permissions (see [Safety and trust model](#safety-and-trust-model)).

### Give a sub-agent only the skills it needs

Write a profile config once. It names the skills and the folder they go into:

```sh
cat > ~/.config/skills-mapper/go-review.json <<'EOF'
{
  "dests": [{ "name": "run", "dir": "~/runs/review-42" }],
  "skills": ["go-test", "lint"]
}
EOF
```

Sync it, point the sub-agent at that folder, and clean it when the run is done:

```
$ sm sync --config go-review
run: linked /home/me/skills/go-test -> /home/me/runs/review-42/go-test
run: linked /home/me/skills/lint -> /home/me/runs/review-42/lint
sync: run +2 -0
$ ls ~/runs/review-42
go-test  lint
$ sm clean --config go-review
run: unlinked go-test
run: unlinked lint
clean: run -2
```

The profile has its own ledger, so `sm status` and `sm clean --orphans` for
your default config never see the run folder, and the profile never touches
your agents. For a new run, edit `dir` (or write the profile from a script).

### Run an agent with only one skill

Place the skill in a temporary folder with a throwaway profile, then start the
agent so that folder is the only place it loads skills from. How well that
works depends on the agent.

**pi** has flags for exactly this: `--no-skills` turns off skill discovery, and
`--skill` loads the folder you name (pi follows the symlinks `sm` makes):

```sh
run=$(mktemp -d)
printf '{"dests":[{"dir":"%s/skills"}],"skills":["sm-cli"]}\n' "$run" > "$run/only.json"
sm sync --config "$run/only.json"
pi --no-skills --skill "$run/skills"
sm clean --config "$run/only.json" && rm -rf "$run"
```

**Claude Code** has no flag that limits it to the skills you choose. The
closest you can get is to point `CLAUDE_CONFIG_DIR` (default `~/.claude`) at a
temporary folder, so the placed skill is the only *personal* skill, and to
start in an empty folder, so there are no *project* skills:

```sh
run=$(mktemp -d)
printf '{"dests":[{"dir":"%s/claude/skills"}],"skills":["sm-cli"]}\n' "$run" > "$run/only.json"
sm sync --config "$run/only.json"
mkdir "$run/work" && cd "$run/work"
CLAUDE_CONFIG_DIR="$run/claude" claude    # type /skills to see what loaded
cd - && sm clean --config "$run/only.json" && rm -rf "$run"
```

That still isn't one skill. Claude Code always adds its built-in skills, and if
you sign in with a claude.ai account it also loads the skills attached to that
account (shown in `/skills` as `claude.ai sync`) and any plugins your
organization pushes (`locked by plugin`). Those come with the login, so a
container signed in to the same account gets them too. Signing in with a
Console API key (`ANTHROPIC_API_KEY`) instead should avoid the account skills,
and `claude --bare` (which requires an API key) also skips plugin sync; neither
has been tested here yet. The new config folder starts with no login, no
settings, no plugins and no MCP servers.

### Set up skills for a container

A container can't follow symlinks into your home directory, so give it real
copies. A profile whose dests sit under the folder you will mount as the
container's home, with `"copy": true`, does it:

```sh
cat > ~/.config/skills-mapper/worker.json <<'EOF'
{
  "dests": [
    { "name": "claude-code", "dir": "~/containers/worker/.claude/skills", "copy": true },
    { "name": "copilot",     "dir": "~/containers/worker/.copilot/skills", "copy": true }
  ]
}
EOF
```

```
$ sm sync --config worker
sync: claude-code +3 ~0 -0   copilot +3 ~0 -0
$ ls ~/containers/worker/.claude/skills
commit-msg  go-test  lint
```

Mount `~/containers/worker` as the container's home. Run the same command again
after you change the store to refresh the copies. To remove them, run
`sm clean --config worker`. Add `"sources"` (or `"skills"`) to the profile to
give the container a different library, or only part of yours.

### Stop using an agent

Delete the agent's dest from `~/.config/skills-mapper/config.json`. `sm` then
reports its old folder as orphaned, and `clean --orphans` removes only the
links `sm` made there:

```
$ sm status | tail -1
orphaned target: ~/.copilot/skills (3 entries; remove with: sm clean --orphans)
$ sm clean --orphans
~/.copilot/skills: unlinked commit-msg
~/.copilot/skills: unlinked go-test
~/.copilot/skills: unlinked lint
clean: ~/.copilot/skills -3
```

## Profiles: other configs

Ready-made samples are in [`examples/configs/`](examples/configs/) (the `.deb`
installs them in `/usr/share/doc/skills-mapper/examples/configs/`): an everyday
config, several sources, a sub-agent review profile, project-level skills for
one repository, and real copies for a container home.

`sm` always works from one **config**. Without `--config` that is
`~/.config/skills-mapper/config.json`, which normally places every skill into
every agent. Any other config is a **profile**: its own `sources`, `dests` and,
usually, a `skills` list.

```sh
sm sync   --config go-review          # ~/.config/skills-mapper/go-review.json
sm sync   --config ./ci/skills.json   # any file by path (has a / or ends in .json)
sm status --config go-review
sm clean  --config go-review          # remove what that profile placed
```

- `--config NAME` reads `~/.config/skills-mapper/NAME.json`; a value with a
  `/`, or ending in `.json`, is a path (`~` is expanded; a relative path is
  taken from the current directory). A name may not start with `.`.
- A profile's dest is taken **literally**: `"dir": "./run"` (or better an
  absolute or `~/` path) places `./run/<skill>`. Pass `.../.agents/skills` when
  that is what you want. It is created on first sync.
- `skills` lists exactly what to place. A name that is not in the sources, or
  is broken there, fails the whole run and places nothing
  (`unknown skills: <names>`). Shortening the list and syncing again removes the
  skills that left it; a name listed twice is used once, with a warning.
- **Each config has its own ledger** in `~/.local/state/skills-mapper/`. A
  profile's sync or clean never touches what another config placed, and the
  default config's `status` and `clean --orphans` never list a profile's
  folders. This is what makes special runs safe: a container home or a
  sub-agent folder can come and go without disturbing your agents.
- `sm clean --config <name>` removes the links and copies that profile placed
  (identity-checked, so anything you put there by hand stays). The folder
  itself is left in place.
- A profile's ledger follows the file's path: if you move or rename the file,
  run `sm clean --config <old path>` first, or its old entries are left behind
  as `unmanaged`.
- Two configs placing the same skill name into the same folder do not fight,
  but the second one skips the first one's entry as `not managed by sm`. Give
  each config its own folders.

## Concepts

- **Skill**: a directory containing a `SKILL.md` that starts with YAML
  frontmatter declaring a `name` (and usually a `description`), followed by
  markdown instructions for the agent. Any files beside `SKILL.md` belong to
  the skill.
- **Store** / **source folder**: one flat directory of skills. The **default
  store** is `$SM_DEFAULT_STORE_DIR` when set, otherwise `~/skills`; `ms` and
  `install-skill` write there. A config reads its **sources**: the folders it
  lists, or by default the default store plus the old `~/.local/share/skills`
  (see [Sources](#sources-and-the-default-store)). Each entry's directory name
  must match `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$` and equal the frontmatter
  `name`. Entries starting with `.` (such as `.git`) are ignored, so a git
  checkout works as a source. Anything else that does not conform is warned
  about and not placed. The full contract is
  [`SKILLS-DIRECTORY-SPEC.md`](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILLS-DIRECTORY-SPEC.md).
- **Dest**: a name plus a directory `sm` places skills into, usually an agent's
  skills folder. `sm` only writes into dests listed in the config it runs with.
- **Config**: a JSON file with `sources`, `dests` and optionally `skills`. The
  default is `~/.config/skills-mapper/config.json`; any other, chosen with
  `--config`, is a profile (see [Profiles](#profiles-other-configs)).
- **Symlink mode (default)**: each skill appears in each dest as a symlink to
  the source copy. Live: an edit in the source is seen at once, and an edit
  made through the dest path edits the source.
- **Copy mode** (`"copy": true` on a dest): each skill is copied as a real
  directory, marked with a hidden `.sm-copy` file. A snapshot, refreshed on
  every sync, so a local edit made inside a copy is discarded by the next sync
  (edit the source instead). Needed when the agent runs where the source path
  does not exist, such as a container that mounts only a home folder.
- **Ledger**: `sm` records every link and copy it creates in a private ledger,
  one per config, under `~/.local/state/skills-mapper/`, and only ever removes
  entries it recorded and can still identify as its own.

`sm` and `ms` move skills in opposite directions:

| Tool | Direction | Use it when |
| --- | --- | --- |
| `ms` | agent folder to store, one-off copy | You already have skills inside one agent and want them in the store. |
| `sm` | sources to dests, kept in sync | Always: after any change to the sources, or to a config. |

`sm` never fetches or creates skills, and `ms` never touches dests.

## Getting skills into the store

The store is filled by whoever produces skills. `sm` only reads it.

- **A git repository** laid out as one directory per skill can be cloned
  straight into the store, and updated with `git -C ~/skills pull` followed by
  `sm sync`. A checkout somewhere else works too: list it in `sources`.
- **A tool or package** can write its own skill into the store with
  `<tool> install-skill` (into `~/skills`, `$SM_DEFAULT_STORE_DIR`, or the
  folder given with `--dir`); the companion
  [`SKILL-INSTALL-SPEC.md`](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md) describes how a command-line
  tool carries and installs its skill. Producing that install step (the
  "producer-side install", piece 3 of [`NEEDED.md`](NEEDED.md)) is **out of
  scope for this repository**: `sm` and `ms` do not implement it, and nothing
  here installs a tool's skill for you.
- **`ms`** copies skills out of an existing agent folder (today only the Claude
  Code layout).

### How `ms` works

`ms [flags] [--] <source> [dest]` copies every skill found under `<source>` into
`[dest]` (default: the store, `~/skills` or `$SM_DEFAULT_STORE_DIR`). A `dest`
somewhere else is read by `sm` only once a config lists it in `sources`. Flags
may come before or after the paths.

- **Discovery is recursive.** Every directory under `<source>` holding a
  `SKILL.md` is a skill; `ms` does not descend into a skill it found, and skips
  `.git`, `node_modules`, `vendor`, `dist` and `build`.
- **Names are normalized.** Each skill is written under the `name` from its
  frontmatter, whatever its source directory was called. A missing or invalid
  name, or frontmatter that is not valid YAML, skips that skill with a warning.
- **Duplicates are resolved by priority.** A personal skill beats a plugin
  skill (a skill is a plugin skill when its path has a `plugins` component).
  Among plugin copies, the newest `SKILL.md` wins, then path order. Every loser
  is reported and counted as skipped.
- **Existing skills are kept.** A skill already in `dest` is skipped unless
  `--force` is given; `--force` builds the new copy completely before swapping
  it in, so a failure never loses the old one.
- **Symlinked skill directories are skipped** with a warning, unless
  `--follow-symlinks` is given. That flag follows links even when they lead
  outside `<source>` (so it can pull in any directory of yours that contains a
  `SKILL.md`), refuses a link to an ancestor of `<source>`, and ingests a
  directory reached twice only once. A symlinked `<source>` itself is fine.
- **Content is filtered.** A symlink inside a skill is copied only when it is
  relative and stays inside the skill; absolute or escaping links, named pipes,
  sockets and devices are skipped with a warning. Group and world write bits
  are dropped from copied files.
- **A symlinked `SKILL.md` must stay inside the skill.** `ms` ingests a skill
  whose `SKILL.md` is a relative link to a file inside the skill (the link is
  copied as a link), but skips one whose `SKILL.md` is absolute or leaves the
  skill, including through a linked subdirectory (`SKILL.md is a symlink that
  leaves the skill; not ingested`), and one it cannot resolve inside the skill
  (`SKILL.md cannot be resolved inside the skill`, for example a loop). A
  chain of links is followed at most 8 links deep. A dry run reports the same
  skips as a real run. The skill's own tree is untrusted, so `ms` will not copy
  a manifest from outside it.
- **A skill that cannot be written does not stop the others.** If one skill
  fails (for example an unreadable file inside it), `ms` reports it
  (`ms: <name>: cannot write ...`), still writes and ledgers the rest, always
  prints the summary line, then prints `ms: <n> skill(s) could not be written`
  and exits `1`.
- **The source is checked when it is copied.** Each skill directory is pinned
  when it is validated; if it is replaced by something else (for example a
  symlink) before the copy, `ms` refuses with `source changed since it was
  validated: <path>`.
- **Overlap is refused.** `ms` will not write into the tree it is reading
  (`dest` equal to, inside, or containing `source`), with or without `--force`
  or `--dry-run`. A single skill whose target would overlap its own source (for
  example a followed link whose real path is the destination skill) is skipped
  with a warning rather than stopping the run.
- **One run at a time.** A real run (not `--dry-run`) takes `sm`'s lock
  (`~/.local/state/skills-mapper/sm.lock`) and then its own ledger lock, so it cannot run while `sm sync` or `sm clean`
  does (see [Safety and trust model](#safety-and-trust-model)).
- **A crash can leave `.sm-stage-*` directories in the store.** `ms` does not
  sweep them; they start with `.`, so `sm` ignores them. Delete them by hand.
- **Provenance is logged.** Every skill written is appended to a private
  ingest ledger (`~/.local/state/skills-mapper/ingest-log.json`), never inside
  the store. A ledger left by an earlier release in
  `~/.local/share/skills-mapper/` is read and carried over on the next write.
- **Paths:** `~` is expanded; `$VAR` is not (your shell already expands it).
  An empty source or destination is a usage error (exit `2`), so an unset
  shell variable cannot silently turn into the current directory.

Run `sm sync` afterwards to fan the new skills out.

## Sources and the default store

A config reads skills from its **sources**. You can keep skills in more than
one place (a personal folder, a team checkout, a mounted share); `sm` reads
them together, as one library.

```mermaid
flowchart LR
    list{"config has<br/>a sources list?"} -- "yes" --> only["read exactly those folders<br/>(each must exist)"]
    list -- "no" --> env{"SM_DEFAULT_STORE_DIR<br/>set?"}
    env -- "yes" --> envstore["$SM_DEFAULT_STORE_DIR"]
    env -- "no" --> home["~/skills"]
    envstore --> merge["default store<br/>+ ~/.local/share/skills<br/>(missing ones skipped)"]
    home --> merge
    merge --> sync["sm sync / status"]
    only --> sync
```

### The default store

The **default store** is where skills are written: by `ms`, `sm
install-skill`, `ms install-skill` and every tool that follows the same
`install-skill` contract. It is:

1. `$SM_DEFAULT_STORE_DIR`, when set (it may start with `~`);
2. otherwise `~/skills`.

```sh
export SM_DEFAULT_STORE_DIR=~/src/my-skills
ms ~/.claude/skills       # ingests into ~/src/my-skills
sm install-skill          # installs sm-cli into ~/src/my-skills
sm sync                   # reads ~/src/my-skills (and ~/.local/share/skills)
```

If `SM_DEFAULT_STORE_DIR` is set but empty, or is a relative path, every command
that resolves the default store (`ms`, `install-skill`, and `sm` with a config
that has no `sources`) fails with an error naming the variable instead of
falling back.

For one run, write somewhere else without changing the variable:
`sm install-skill --dir ~/team-skills`, or `ms ~/.claude/skills ~/team-skills`.
`sm` reads that folder once a config lists it in `sources`; that is the whole
contract between the tools that write skills and `sm`.

### Default sources

A config **without** a `sources` key reads, in order:

1. the default store (`$SM_DEFAULT_STORE_DIR` or `~/skills`);
2. `$XDG_DATA_HOME/skills` (`~/.local/share/skills`), the default store of
   releases before 0.4, where tools built against the old contract still
   install their skills.

A default source that does not exist is skipped. If **neither** exists, `sm
sync` refuses and changes nothing (`no source folder exists (looked in ...);
create ~/skills, or add "sources" to <config>`), and `sm status` warns and
prints `source: none`.

### Listing sources

A `sources` list **replaces** the defaults: only the folders listed are read.

```json
{
  "sources": ["~/skills", "~/team-skills", "/mnt/shared/skills"],
  "dests": [{ "name": "claude-code", "dir": "~/.claude/skills" }]
}
```

- Include `~/skills` (or the default store you use) when you want skills that
  `ms` and `install-skill` write; the list does not add it for you.
- Values expand `~` and `$VAR` exactly like dest directories (an unset or empty
  variable is an error; the result must be absolute). An empty list is an
  error: remove the key to use the defaults.
- Sources are **read only**; nothing writes to a source except you, `ms` and
  `install-skill` (which write only to the default store or the folder you
  name).

### Rules (checked strictly)

- **One name, one source.** If the same skill name is in two sources (or is a
  skill in one and a broken entry in another), `sm sync` and `status` refuse
  with
  `skill "<name>" is in more than one store: <path> and <path>; keep it in one store only`
  and change nothing.
- **Every listed source must exist.** A missing or unreadable listed folder
  (for example an unmounted share) is an error and nothing is changed, so a
  share that is offline never looks like a store whose skills were deleted.
- **The same folder is read once.** A source that resolves to a folder already
  listed (including through a symlink) is read once.
- **Nested sources are refused.** One source inside another is an error:
  `stores <a> and <b> overlap; each store must be a separate directory`.
- No dest may overlap **any** source.
- The empty-sources guard (`--allow-empty`) looks at all sources together: it
  refuses only when no source has any skill.
- Moving a skill from one source to another is fine: the next `sm sync`
  repoints its links (the summary shows `~1`).

`sm status` prints one `source:` line per source, in config order.

## Configuration

`sm` writes only into the dests of the config it runs with. The default config
is `~/.config/skills-mapper/config.json` (`$XDG_CONFIG_HOME/skills-mapper/`).
Create it with `sm probe` or `sm init`, or write it by hand; if you are coming
from 0.3, `sm migrate` writes it for you.

### `config.json` format

```json
{
  "sources": ["~/skills", "~/team-skills"],
  "dests": [
    { "name": "claude-code", "dir": "~/.claude/skills" },
    { "name": "copilot", "dir": "~/.copilot/skills" },
    { "name": "myagent", "dir": "$MYAGENT_HOME/skills" },
    { "name": "worker", "dir": "~/containers/worker/.claude/skills", "copy": true }
  ],
  "skills": ["commit-msg", "go-test"]
}
```

| Key | Required | Meaning |
| --- | --- | --- |
| `sources` | no | Folders to read skills from. Leave it out to read `~/skills` and `~/.local/share/skills` (see [Sources](#sources-and-the-default-store)). |
| `dests` | yes (`[]` is fine) | Where to place skills. `dir` is required. `name` is what output and `--dest` use; it defaults to `dir` as written and must be unique. `copy: true` places real copies instead of symlinks (see [Copy mode](#copy-mode)). |
| `skills` | no | Place only these skills. Leave it out to place every skill. Usually only in a [profile](#profiles-other-configs). |

- A dest is enabled by being listed. Remove it to stop syncing into it, then
  run `sm clean --orphans` to remove the links `sm` left there (see
  [`status` labels](#sm-status)).
- Any name works; the directory is all `sm` needs, so a **custom agent** is just
  another dest.
- Directories expand a leading `~` and `$VAR` / `${VAR}`. Only a `~` written in
  the value itself is expanded; a `~` that comes from a variable's value stays
  literal and is rejected as not absolute. A variable that is unset or empty is
  an error (it would otherwise turn `$X/skills` into `/skills`), and the result
  must be absolute.
- JSON has no comments. Keep notes elsewhere, or in a key-free README beside
  the file.

The file is checked strictly, so a mistake fails loudly instead of syncing the
wrong thing:

- Unknown keys (for example a typo such as `"dest"`), values of the wrong type,
  anything after the closing `}`, an empty `sources` or `skills` list, and two
  dests with the same name are errors.
- A directory that is `/`, your home directory, or any ancestor of your home is
  refused.
- A dest that overlaps any source (is it, inside it, or contains it) is refused.
- Two dests whose directories resolve to the same real directory are synced
  once, under the first name alphabetically, with a warning.

### `sm probe`

Detects installed agents from the known-agents table below and offers to add
each one that is not listed yet as a dest. It only ever adds dests; it never
removes one, and never touches a source or any dest directory. It writes the
directories in their `~/...` form.

```
$ sm probe --dry-run
would add claude-code (~/.claude/skills)
would add copilot (~/.copilot/skills)
dry run: 2 agent(s) would be added; nothing written
$ sm probe --yes
added to ~/.config/skills-mapper/config.json: claude-code, copilot
$ sm probe
no new agents added
```

With nothing to add, `--dry-run` prints `dry run: no new agents to add`.
`sm probe` creates the file if it is missing, rewrites it atomically (keeping
its mode, and following it if it is a symlink into your dotfiles), keeps every
other key as it was, and refuses a file that is invalid. `--config` adds to
another config.

### `sm init`

Writes a starter config with no dests. It never overwrites an existing file.

```
$ sm init
wrote starter config to ~/.config/skills-mapper/config.json; add dests with 'sm probe' or by editing it
$ cat ~/.config/skills-mapper/config.json
{
  "dests": []
}
```

With no dests, `sm sync` prints `no dests in <config> (run 'sm probe' or edit
it)`. `sm init --config <name>` starts a profile.

### Known agents

`sm probe` knows these agents. The table only suggests dests; `sm sync` uses
whatever the config lists.

| Agent | Skills directory | Detected when |
| --- | --- | --- |
| `claude-code` | `~/.claude/skills` | `~/.claude` exists or `claude` is on `PATH` |
| `copilot` | `~/.copilot/skills` | `~/.copilot` exists or `copilot` is on `PATH` |
| `hax` | `~/.config/hax/skills` | `~/.config/hax` exists or `hax` is on `PATH` |
| `pi` | `~/.pi/agent/skills` | `~/.pi/agent` exists or `pi` is on `PATH` |
| `oh-my-pi` | `~/.config/agents/skills` | `~/.config/agents` exists or `omp` is on `PATH` |
| `kit` | `~/.config/kit/skills` | `~/.config/kit` exists or `kit` is on `PATH` |

Earlier releases listed pi as `~/.pi-go/skills`, which the current pi
(`pi-coding-agent`) never reads. If your config still has that dest, change its
`dir` to `~/.pi/agent/skills`, run `sm clean --orphans` to remove the links
left in the old folder, then `sm sync`. If you set `PI_CODING_AGENT_DIR`, use
`<that dir>/skills` instead.

## Command reference

`sm [-v] <command> [flags]`. `sync` and `clean` print one line per link or
copy they create, repoint or remove, on stderr (`--dry-run`: one `would ...`
line per change it would make). `-v` / `--verbose` may appear anywhere and adds
the remaining actions, such as copy refreshes. Summaries go to stdout; warnings
and errors go to stderr. `sm -h`, `sm --help`, `sm help` and `sm <command> -h`
print usage. Flags accept one or two dashes.

`sm` and `ms` with no arguments (or `-h`) print a full help screen: what the
tool does, its commands grouped by task with their flags, a quick start or
examples, a short description of configs, and an **on this machine** section
resolved live: the default store (path, skill count, and whether
`SM_DEFAULT_STORE_DIR` set it), the default config with its dests, the sources
it reads, and the state directory. Help only reads; a broken config or
`SM_DEFAULT_STORE_DIR` is shown on its line instead of failing. With no
arguments the screen goes to stderr and the exit status is `2`; with `-h` it
goes to stdout and the exit status is `0`.

Every `sm` command that reads a config takes `--config NAME|PATH` (see
[Profiles](#profiles-other-configs)); without it, the default config is used.

| Command | Flag | Meaning |
| --- | --- | --- |
| `sm sync` | | Place the config's skills in each of its dests and reconcile. |
| | `--config NAME\|PATH` | Use that config (and its ledger). |
| | `--dry-run` | Report the counts and warnings; change nothing. |
| | `--allow-empty` | Let sources with no skills remove everything `sm` recorded (refused by default). |
| `sm status` | | Read-only report per dest. Never changes anything. |
| | `--config NAME\|PATH` | Report on that config. |
| `sm clean` | | Remove every link and copy the config's ledger records, for every dest. |
| | `--config NAME\|PATH` | Clean what that config placed. |
| | `--dest NAME` | Only that dest. |
| | `--orphans` | Only ledger targets that are no longer dests in the config. Cannot be combined with `--dest`. |
| `sm probe` | | Detect installed agents and offer to add each to the config's dests. |
| | `--config NAME\|PATH` | Add to that config (created if missing). |
| | `--yes` | Add every detected agent without asking. |
| | `--dry-run` | Report what would be added; write nothing. |
| `sm init` | | Write a starter config (`{"dests": []}`); never overwrites. |
| | `--config NAME\|PATH` | Write that config instead. |
| `sm migrate` | | Convert 0.3's `agents.toml`, profiles and state (see [Upgrading from 0.3](#upgrading-from-03-sm-migrate)). |
| | `--dry-run` | Print what would be written; write nothing. |
| `sm install-skill` | | Install the carried `sm-cli` skill into the default store. Needs no config; works on a freshly built binary. |
| | `--dir DIR` | Install into `DIR` instead (`~` expanded; relative to the current directory). |
| | `-f`, `--force` | Replace an existing skill of that name that differs from the carried one. |
| `sm print-skill` | | Write the carried skill's `SKILL.md` to stdout verbatim; install nothing. |
| `ms <source> [dest]` | | Copy the skills under `source` into `dest` (default: the default store). |
| | `--format NAME` | Source layout. Only `claude-code` (the default) exists. |
| | `--force` | Replace skills that already exist in `dest`. |
| | `--dry-run` | Report what would be written; write nothing. |
| | `-v`, `--verbose` | One line per skill on stdout. |
| | `--follow-symlinks` | Also ingest skills reached through symlinks, even outside `source`. |
| | `--` | End of flags; everything after it is a path. |

Exit codes for both tools: `0` success, `1` error, `2` usage error (a bad flag,
missing arguments, `sm` with no command), and `3` when `install-skill` refuses
an existing skill that differs from the carried one (re-run with `--force`).

`ms` accepts the same two self-skill subcommands as its first argument
(`ms install-skill [--dir DIR] [-f]`, `ms print-skill`); both binaries carry and
install the identical `sm-cli` skill, so either one puts it in the store.

Usage errors are caught before anything is read or written, so a mistake never
widens what a command touches:

- A flag given an empty value (`--config ""`, `--dest ""`,
  `install-skill --dir ""`, typically an unset shell variable) is refused:
  `sm sync: --config must not be empty`. It never falls back to the default
  config, every dest, or the default store. An empty `ms` source or destination
  is refused the same way.
- No `sm` command takes positional arguments; `sm clean a` and `sm sync now
  --dry-run` fail with `sm clean: unexpected argument "a"` instead of cleaning
  everything or syncing for real.

The summary lines in `sm -h` and `ms -h` are short: `status` reports "linked"
skills, though it also counts copies (`owned`); `ms -h` calls the source "a
proprietary agent skills folder", meaning an agent's own skills folder such as
`~/.claude/skills`.

### `sm sync`

One term per dest. In symlink mode `+N` links were created, `-M` removed (the
skill is gone from the sources, or no longer in the `skills` list), and `~R`
(shown only when non-zero) links were repointed because the skill moved to
another source.

Above the summary, each change gets its own line on stderr, reading source to
destination: `linked <source skill> -> <link in the dest>`, or the link it
removed. A sync with nothing to do prints only the summary.

```
$ sm sync
claude-code: linked /home/me/skills/emoji -> /home/me/.claude/skills/emoji
claude-code: linked /home/me/skills/lint -> /home/me/.claude/skills/lint
copilot: linked /home/me/skills/emoji -> /home/me/.copilot/skills/emoji
copilot: linked /home/me/skills/lint -> /home/me/.copilot/skills/lint
sync: claude-code +2 -0   copilot +2 -0
$ sm sync
sync: claude-code +0 -0   copilot +0 -0
```

After `emoji` moves to another listed source and `lint` is deleted:

```
$ sm sync
claude-code: relinked /home/me/team-skills/emoji -> /home/me/.claude/skills/emoji
claude-code: unlinked /home/me/.claude/skills/lint
copilot: relinked /home/me/team-skills/emoji -> /home/me/.copilot/skills/emoji
copilot: unlinked /home/me/.copilot/skills/lint
sync: claude-code +0 -1 ~1   copilot +0 -1 ~1
```

A copy dest always shows `+N ~R -M`, where `~R` counts copies refreshed from
the source:

```
$ sm sync --config worker
claude-code: copied /home/me/skills/code-review to /home/me/agent-homes/worker/.claude/skills/code-review
...
sync: claude-code +3 ~0 -0   copilot +3 ~0 -0
$ sm -v sync --config worker
claude-code: refreshed code-review
...
sync: claude-code +0 ~3 -0   copilot +0 ~3 -0
```

`--dry-run` prints `would link`, `would relink`, `would unlink`, `would copy`
and `would remove copy` lines for the changes a real run would make, and the
same summary with the counts a real run would produce, except that it does not
check whether the dest directory is safe to write (see
[Limitations](#limitations)): with a world-writable dest directory it reports
counts and exits `0` where a real run refuses. Other change lines:
`<dest>: removed copy <path>` and `dropped record for <path> (link already
gone)`. A copy refresh repeats on every run, so `<dest>: refreshed <name>` is
printed only with `-v`, as is `swept <n> orphaned stage dir(s)`. A dest
directory that does not exist yet is created.

A copy-mode `--dry-run` does not read file contents, so it cannot predict
warnings about skipped entries inside a skill (special files, escaping links)
or read errors such as an unreadable file; those appear only in a real run.

If copying one skill fails (an unreadable file, for example), the sync keeps
going: the other skills are copied for every dest, the ledger is saved, the
summary is printed, and the command then prints `sm: sync failed:` followed by
one `agent <a>: <skill>: <error>` line per failure and exits `1`. Fix the cause
and run it again; it completes the rest. Errors that make the run unsafe to
continue (an unusable dest directory, a lock, a ledger or identity error) still
stop it at once.

A listed source that does not exist gives `warning: read skills store: ...; no
changes made` followed by `sm: sync failed: ...` for `sync`, and only the `sm:
status failed: ...` line for `status`; both exit `1` and change nothing. `sync`
refuses a world-writable source (`store <dir> is world-writable; refusing`,
also with `--dry-run`); a group-writable source, or a read-only one owned by
someone else, is accepted.

With a `skills` list, a listed name that is not in the sources stops the run
before anything changes: `sm: sync failed: <config>: unknown skills: <names>;
no changes made`.

When you change how a dest's directory is spelled in the config, `sync` moves
its records for you; see
[If you respell a dest directory](#if-you-respell-a-dest-directory).

### `sm status`

```
$ sm status
config: ~/.config/skills-mapper/config.json
source: 5 skills (~/skills)
source: 2 skills (~/team-skills)
claude-code    owned=4 missing=1 unmanaged=0 dangling=0  ~/.claude/skills
copilot        owned=4 missing=1 unmanaged=0 dangling=0  ~/.copilot/skills
orphaned target: ~/.pi/agent/skills (4 entries; remove with: sm clean --orphans)
```

| Column | Meaning |
| --- | --- |
| `owned` | Wanted skills present as `sm`'s own link or copy. |
| `missing` | Wanted skills not present yet; `sm sync` adds them. |
| `unmanaged` | Wanted skills whose name is taken by something `sm` did not create (or no longer recognizes); `sm` leaves it alone. |
| `dangling` | `sm` links that no longer resolve, or records for skills that are no longer wanted (gone from the sources, or dropped from the `skills` list); `sm sync` removes or repoints them. |

"Wanted" means every skill in the sources, or only those in the config's
`skills` list (then a `skills: <n> listed in the config` line is printed, and a
warning when a listed skill is missing). There is one `source:` line per
source, in config order; source warnings (non-conforming entries) are printed
after the line of the source they belong to. With no source folder at all,
`status` prints `source: none (no source folder exists)` and warns on stderr.

`status` also lists directories in this config's ledger that are no longer
dests:

| Line | Meaning | What `sm clean --orphans` does |
| --- | --- | --- |
| `orphaned target: <dir> (<n> entries; remove with: sm clean --orphans)` | A dest removed from the config. | Removes its `sm` entries (identity-checked) and forgets it. |
| `aliased target: <dir> (same directory as dest <name>)` | Another spelling (via a symlink) of a dest's directory, for example after you changed how the path is written. The next `sm sync` adopts its verified records (see [If you respell a dest directory](#if-you-respell-a-dest-directory)). | Merges the records that still verify into the dest (`merged <n> record(s) from <old> into <dir>`) and drops the duplicate (`<old>: same directory as dest <a>; dropped its duplicate record, removed nothing`); removes nothing on disk. |
| `unclassifiable target: <dir> (<reason>)` | A record whose path cannot be resolved. | Leaves it alone. |

Other configs keep their own ledgers, so a profile's folders never appear here;
run `sm status --config <name>` to see them.

### `sm clean`

Removes entries only when they are still `sm`'s by identity; the sources and
anything you placed by hand are untouched. Per-entry lines go to stderr, the
summary to stdout. Before cleaning a dest, `clean` first adopts records kept
under another spelling of its directory (the same step `sync` does), so
cleaning after respelling a dest directory still removes its links. With no
dest in the config it prints `no dests in <config> (run 'sm probe' or edit it)`.

```
$ sm clean --dest copilot
copilot: unlinked code-review
copilot: unlinked emoji
clean: copilot -2
$ sm clean
claude-code: unlinked code-review
claude-code: unlinked emoji
clean: claude-code -2   copilot -0
$ sm clean --config worker
claude-code: removed copy code-review
...
clean: claude-code -3   copilot -3
$ sm clean --orphans
~/.pi/agent/skills: unlinked code-review
...
clean: ~/.pi/agent/skills -4
$ sm clean --orphans
clean: no orphaned targets
```

`--orphans` also tidies aliases, removing nothing on disk:

```
merged 1 record(s) from ~/.claude/skills into ~/cl2/skills
~/.claude/skills: same directory as dest claude-code; dropped its duplicate record, removed nothing
```

The dest directories themselves are left in place (empty).

`clean` also refuses to remove anything inside a dest directory that is
world-writable or not owned by you, and says how to proceed:

```
sm: clean failed: agent claude-code: refusing target dir /home/you/.claude/skills: world-writable (fix with: chmod o-w '/home/you/.claude/skills'); to clean the other dests meanwhile, run: sm clean --dest copilot
```

(the path is always absolute; the last clause appears only for an unscoped
`clean` when other dests exist).

### `ms`

```
$ ms --dry-run -v ~/.claude/skills
would-copy code-review -> ~/skills/code-review
would-copy emoji -> ~/skills/emoji
ms: +2 (skipped 0)
$ ms -v ~/.claude
ms: warning: skipping symlink ~/.claude/skills/code-review (use --follow-symlinks)
ms: warning: skipping symlink ~/.claude/skills/emoji (use --follow-symlinks)
copied pdf-tools -> ~/skills/pdf-tools (plugin)
note: 1 ingested skill(s) came from plugin directories; review third-party skills before enabling them for your agents
ms: +1 (skipped 2)
$ ms ~/claude-skills-backup
ms: warning: skipped code-review: ~/skills/code-review exists; use --force to overwrite
ms: warning: skipped emoji: ~/skills/emoji exists; use --force to overwrite
ms: +0 (skipped 2)
```

`+N` is the number of skills written (or that would be written); `skipped`
counts invalid skills, duplicates, collisions with existing skills, skipped
symlinks, and skills refused for a symlinked `SKILL.md`. In the second example
the symlinks are `sm`'s own links in `~/.claude/skills`, which point back into
the store, so skipping them is correct.

The `note:` about plugin skills is printed only by a real run. A `--dry-run`
prints no note; use `-v` to see which skills are plugin skills (their
`would-copy` line ends with `(plugin)`).

If any skill could not be written, the summary is still printed and `ms` ends
with `ms: <n> skill(s) could not be written` and exit status `1`.

## Copy mode

A dest with `"copy": true` gets real directories instead of symlinks, for an
agent that runs where the source path does not exist (typically a container
that mounts only a home folder). Put such dests in a profile so your everyday
agents keep live symlinks:

```json
{
  "sources": ["~/my-skillset"],
  "dests": [{ "name": "worker", "dir": "~/agent-homes/worker/.claude/skills", "copy": true }]
}
```

```sh
sm sync --config worker     # -> ~/agent-homes/worker/.claude/skills/<name>/  (real directories)
```

- Copies are snapshots, refreshed on every sync of that config. Run it again
  after the sources change. A refresh replaces the whole directory, so any local
  edit made inside a copy is discarded.
- Each copy carries a `.sm-copy` marker naming its source path; `sm` refreshes
  or removes only a directory whose marker matches its record.
- Manage one directory in one mode. After flipping a dest's `copy` setting,
  each entry made in the other mode is skipped with `managed by sm in <mode>
  mode; run 'sm clean' to switch`; run `sm clean --dest <name>` first, then
  sync.
- Skills meant for copy mode should be self-contained: symlinks that are
  absolute or leave the skill are skipped with a warning.
- A source skill whose `SKILL.md` is a symlink is copied with the manifest's
  content as a regular file (so the copy is never a skill without its manifest;
  the file must be a regular file of at most 1 MiB, and unchanged since the
  source was read, otherwise `SKILL.md changed since it was validated: <path>`).
  Two limits: a chain of links to `SKILL.md` may be at most 8 links long, and
  a `SKILL.md` reached through a directory symlink that is absolute or leaves
  the skill fails with `path escapes from parent` (a relative directory link
  that stays inside the skill works). Make `SKILL.md` a regular file, or a
  relative link that stays inside the skill.
- In symlink mode an absolute symlink inside a source skill is not touched: the
  agent sees the skill through the link to the source and follows it wherever
  it points.

For a worked example of copy mode feeding a containerized agent, see agentdev's
[applying sm-managed skills](https://github.com/emergingrobotics/agentdev/blob/main/docs/applying-sm-managed-skills.md)
(written for 0.3's `--copy --agent-home`; a profile config like the one above
replaces those flags).

## Safety and trust model

**What `sm` and `ms` will and will not delete.** Removal is identity-based. A
symlink is removed only when its target is exactly the string `sm` recorded; a
copy only when its `.sm-copy` marker is a regular file naming the recorded
store path, and both the copy directory and its marker are owned by you.
Being a symlink, or having a marker, is never enough. Anything else at a name
`sm` wants (your hand-placed skill, a link you re-pointed) is left alone and
reported (`exists and is not managed by sm`, `is no longer an sm link`). `ms`
never deletes outside the one entry it replaces under `--force`, and never
follows a symlinked entry into what it points at.

**What is verified before writing.**

- Copies (copy dests, `ms`) are built in a randomly named `.sm-stage-*`
  directory inside the target, written only through a handle confined to that
  stage, and renamed into place after checking the stage is still the directory
  that was created. A replacement is a swap: the old version is moved aside
  (`.sm-old-*`), the new one moved in, then the old one deleted; on failure the
  old one is restored.
- Deletion goes through handles, not paths. A staged or set-aside directory is
  opened, checked to be the directory that was created, and emptied through that
  handle, so a path swapped in afterwards is never recursed into. A member of a
  group that can write the dest directory therefore cannot make `sm` delete one
  of your other directories by renaming it to a `.sm-stage-*` or `.sm-old-*`
  name.
- Each source skill is pinned when it is validated (its directory identity, and
  for a symlinked `SKILL.md` the manifest's identity, size and modification
  time). If the directory is swapped for something else (a symlink to a private
  directory, say) before the copy, the copy is refused:
  `source changed since it was validated: <path>` or `SKILL.md changed since it
  was validated: <path>`. A source skill that resolves to the dest directory, or
  to a parent of it, is refused (`refusing to copy <src> to <dst>: the
  destination overlaps the source`) instead of recursing.
- The directory being written into or removed from (a dest directory, or the
  `ms` destination) must be owned by you and not world-writable (group-writable
  is fine, for example a home directory created with umask `002`, which gives it
  mode `0775`); otherwise the run
  refuses with a hint (`world-writable (fix with: chmod o-w '<dir>')`, `not
  owned by the current user`). In symlink mode the check runs before links are
  added, repointed or removed; a sync that has nothing to create, repoint or
  remove does not check the directory. A source must not be world-writable
  (`sync` refuses it); group-writable and foreign-owned read-only sources are
  accepted.
- `SKILL.md` must be a regular file of at most 1 MiB; named pipes, sockets and
  devices are never copied.
- Overlaps are refused: a dest overlapping a source, an `ms` destination
  overlapping its source, and a skill overlapping its destination.
- One run at a time: `sm sync`, `sm clean`, `sm migrate` and `ms` all take one
  shared lock (`~/.local/state/skills-mapper/sm.lock`) whatever config they
  use, and `ms` also takes its own ledger lock (`ingest-log.json.lock`), always
  in that order. A second concurrent run fails at once: `another sm or ms
  process is running (lock <path>)` for the shared lock, `another ms process is
  running (lock <path>)` for the ledger lock. Dry runs, `status`, `probe` and
  `init` do not lock.
- The ledgers and the ingest log are private (`0600` files in the `0700`
  directory `~/.local/state/skills-mapper/`). A ledger with an unknown version,
  a missing or `null` `targets` object, a target key that is not a clean
  absolute path (a `..` segment, a doubled or trailing separator) or malformed
  records is refused rather than overwritten. Beyond that the file is trusted:
  an editor of a ledger can add any absolute directory as a target, and `clean
  --orphans` removes there any entry that verifies by identity (a link whose
  target matches the record, or a marked copy you own). Keep the directory
  private, and keep it out of synced dotfiles.
- Terminal safety: names and paths taken from a skill tree (directory names,
  symlink targets) are printed with control characters and invalid UTF-8
  escaped as `\x1b` and the like, so a crafted name cannot rewrite or hide
  warnings such as the plugin `note:`.

**Residual limits.** These are not defended against:

- Only the target directory is checked, not its parents. A member of a group
  that can write the target directory can still race the final rename, and can
  win a race that replaces an empty directory of yours during a removal (a
  non-empty one is never removed that way). Deletion through handles closes the
  recursive-delete race; the design stops a non-owner from planting symlinks,
  deleting foreign content or losing the old skill. It is not a defense against
  a hostile process running as you.
- Marker forgery by the same owner: a `.sm-copy` marker is a plain file that
  names a store path. A process running as you can create a directory with a
  matching marker, and `sm` will treat it as its own copy. Ownership is checked
  (a marker made by another user is not trusted), but not authenticated.
- Sources are not authenticated beyond the refusal of a world-writable source:
  anyone who can write one of your sources can put instructions in front of
  every agent,
  and `sm` trusts what is there (see "Skill content is untrusted" below).
- Absolute symlinks inside a source skill pass through in symlink mode: the
  agent follows the link wherever it points. They are skipped only in copy mode
  and by `ms`.
- `ms --follow-symlinks` can pull in any directory you can read that contains a
  `SKILL.md`, because it follows links outside the source tree.
- The ingest ledger only grows (it is append-only and unbounded), and ledgers
  are written by temp file and rename without an `fsync`, so a power loss at
  the wrong moment can lose the latest save.
- The manifest pin is the file's identity, size and modification time: an edit
  in place that keeps all three, or a recycled inode with the same size and
  time, is not detected (low risk).
- Restoring after a failed swap uses a plain rename, which can overwrite an
  entry that a second writer created at that name in the same instant.
- Overlap checks compare paths byte for byte; on a case-insensitive filesystem
  a differently cased spelling can slip past them.
- A dangling symlink used as an alias is resolved by following it (up to 40
  hops).

**Skill content is untrusted.** A skill is a set of instructions an AI agent
will follow, with the agent's permissions. `ms` can copy third-party plugin
skills into the store and `sm` then hands them to every dest you listed.
Review a skill before it reaches the store. The only provenance kept is:

- the `note: N ingested skill(s) came from plugin directories; ...` line `ms`
  prints when it wrote plugin skills, and
- the ingest ledger, which records for every skill `ms` wrote its name, source
  directory, source root, whether it came from a plugin, and when. It is
  append-only, so `--force` re-runs add records.

In symlink mode an agent reads the source copy directly, so whatever is in the
source is what the agent gets.

## Limitations

- User-global only: there is no per-project config found automatically (a
  project can still keep a config file and pass it with `--config`).
- Tested on Linux only. macOS builds but has not been tested. Windows is untested
  and unsupported: symlink mode needs extra privileges there, and the lock and
  ownership checks are no-ops.
- Symlink mode is live, copy mode is a snapshot (see [Concepts](#concepts)).
  Containers and sandboxes that do not see the source path need copy dests.
- `ms` understands only the Claude Code layout (`--format claude-code`).
- Each ledger is keyed by each dest directory as written in the config (symlinks
  not resolved). After you change how a dest's path is spelled, the next `sm
  sync` adopts the records that still verify (see
  [If you respell a dest directory](#if-you-respell-a-dest-directory));
  `sm clean --orphans` tidies what is left under the old spelling.
- A ledger belongs to its config's path. Moving or renaming a config file starts
  an empty ledger; clean with the old path first.
- Configs are not coordinated with one another: two configs placing the same
  skill into the same folder skip each other's entries as unmanaged.
- A regular file in a source root (as opposed to a directory) is ignored
  silently, so if one takes the name of a skill `sm` recorded, that skill's
  links are pruned by the next sync.
- A crash at one precise point of a copy can leave a `.sm-stage-*` directory
  that is not swept automatically, and `.sm-old-*` directories are never
  deleted automatically; remove either by hand. `ms` never sweeps: a leftover
  stage in the store is ignored by `sm` (it starts with `.`) but stays until
  you delete it.
- `--dry-run` does not check target-directory safety. With a world-writable
  (or foreign-owned) dest directory or `ms` destination, a dry run reports
  counts and exits `0` while the real run refuses.
- Only a source's root is checked for world-writability, not the skill
  directories inside it.
- The warning `previous version kept at <path>; remove it manually` after a
  detected swap names whatever is at that path now; inspect it before deleting.
- `sm` does not authenticate the sources, and a few residual races remain; see
  [Safety and trust model](#safety-and-trust-model).
- Tools built for version 0.6 or earlier of the
  [Skill Self-Installation Specification](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md)
  install into `~/.local/share/skills` and have no `--dir`. `sm` reads that
  folder by default, but only while a config has no `sources` list.
- Claude Code signed in with a claude.ai account loads the account's synced
  skills, organization-pushed plugins and its built-in skills on top of
  anything `sm` places, so `sm` cannot limit what it sees (see the warning at
  the top and [Run an agent with only one skill](#run-an-agent-with-only-one-skill)).

## Troubleshooting

`<agent>`, `<path>`, `<name>` stand for the values in your message.

### `sm` configuration

| Message | Meaning and fix |
| --- | --- |
| `<...>/config.json does not exist, but <...>/agents.toml from an earlier release does; run 'sm migrate' to convert it` | You upgraded from 0.3. Run `sm migrate` (see [Upgrading from 0.3](#upgrading-from-03-sm-migrate)). `init` and `probe` refuse the same way, because a fresh config would leave your existing links unmanaged. |
| `load .../config.json: open ...: no such file or directory (run 'sm init' or 'sm probe' to create it)` | No config yet (or a `--config` name or path that does not exist). Run `sm probe` or `sm init`, with the same `--config`. |
| `json: unknown field "<key>"` | A key the config does not have, often a typo (`"dest"` for `"dests"`). Fix the file. |
| `json: cannot unmarshal ...`, `invalid character ...`, `unexpected content after the top-level object` | Not valid JSON, or a value of the wrong type. Fix the file. |
| `"sources" is empty ...`, `"skills" is empty ...` | Remove the key to use the defaults (every source, every skill), or list something. |
| `dest "<n>" in <config>: the name is used more than once`, `dest <i> in <config>: "dir" is missing or empty` | Give every dest a `dir` and a unique `name`. |
| `undefined or empty environment variable $X in "..."` | Set `X` or write the path out. |
| `path "..." is not absolute after expansion` | Use an absolute path, `~/...`, or a variable holding one. |
| `skills directory "..." is the home directory "..." or contains it` | The path is `/`, your home, or above it. Point it at the agent's `skills` folder. |
| `dest <a>: directory "..." overlaps the source "..."` | The dest is a source, inside one, or contains one. Change one of them. |
| `sm: warning: dest <a> maps to the same directory as dest <b> (...); syncing it once under <b>` | Two names for one directory. Remove one dest. |
| `dest <a> shares a directory with dest <b>; use --dest <b>` | `clean --dest` named the duplicate; use the name shown. |
| `unknown dest "<a>"` | `clean --dest` names a dest not in the config. For a removed dest use `--orphans`. |
| `invalid config name ".x" ...` | A `--config` name may not start with `.`; give a path instead. |
| `path "...": the ~user form is not supported` | Raised for `--config`, `--dir` and `ms` paths. Write the full path. In a config, `~bob/skills` instead fails as `path "~bob/skills" is not absolute after expansion`. |
| `init failed: ... already exists; edit it, or remove it first` | `sm init` never overwrites. |
| `no dests in <config> (run 'sm probe' or edit it)` | The config has no dests (printed by `sync` and `clean`). Run `sm probe` or add some. |
| `sm sync: unexpected argument "<x>"`, `sm clean: --dest must not be empty`, `ms: source must not be empty` (exit `2`) | A stray word, or an empty flag value (usually an unset shell variable). Nothing was changed; correct the command line. |
| `sm: migrate: <...>/config.json already exists; nothing to migrate` | Already migrated. To redo it, move `config.json` (and its ledger in `~/.local/state/skills-mapper/`) aside first. |

### `sm sync` and `sm status`

| Message | Meaning and fix |
| --- | --- |
| `sm: no source folder exists (looked in ~/skills, ~/.local/share/skills); create ~/skills, or add "sources" to <config>; no changes made` | The config has no `sources` and neither default folder exists. Create `~/skills` (or run `ms` / `install-skill`), or list your folders in `sources`. |
| `warning: read skills store: open <path>: no such file or directory; no changes made`, then `sm: sync failed: read skills store: ...` (`status` prints only `sm: status failed: ...`) | A listed source does not exist (an unmounted share, say, or a typo). Create, mount or fix it, then sync. |
| `sm: sync failed: store <dir> is world-writable; refusing` | Remove write access for others on that source (`chmod o-w <dir>`). Group-writable is accepted. |
| `source <dir> has no skills, but sm recorded entries for <a> (<n>); refusing to remove them (pass --allow-empty ...)` (several sources: `sources <a>, <b> have no skills, ...`) | Empty sources would remove everything. Check the paths or disk; pass `--allow-empty` only if you mean it. |
| `skill "<name>" is in more than one store: <path> and <path>; keep it in one store only` | The same skill name is in two sources. Nothing was changed. Delete or rename one copy. |
| `stores <a> and <b> overlap; each store must be a separate directory` | One source is inside another. Move one of them, or list only the outer one. (The same folder listed twice is not an error; it is read once.) |
| `sm: sync failed: <config>: unknown skills: <names>; unusable skills: <names>; no changes made` | The config's `skills` list names skills that are not in its sources (or are broken there). Fix the list or the sources. `status` shows the same as a warning. |
| `SM_DEFAULT_STORE_DIR is set but empty`, `SM_DEFAULT_STORE_DIR="<x>" is not an absolute path` | Set it to an absolute path (or `~/...`), or unset it to use `~/skills`. `ms` prefixes these with `cannot determine default store:`. |
| `warning: skipping "<name>": illegal skill name (must match ...)` | Rename the source directory to lowercase letters, digits and `-`. |
| `warning: skipping "<name>": name mismatch, SKILL.md declares "<other>"` | Make the directory name and frontmatter `name` equal. |
| `warning: skipping "<name>": cannot read SKILL.md: ...`, `SKILL.md has no frontmatter`, `frontmatter has no name`, `frontmatter is not terminated`, `invalid frontmatter in ...`, `exceeds the 1048576 byte limit`, `is not a regular file` | Fix that skill's `SKILL.md`. Plain files in a source are ignored silently. |
| `warning: <a>: keeping <path>: its store entry is unusable (see the store warning)` | The skill is still in the source but currently broken; its link is kept until you fix it. |
| `warning: <a>: <path> exists and is not managed by sm; skipping` | Something else holds that name (often your original after `ms`, or an entry another config placed). Move it away and sync, or keep it on purpose. |
| `adopted <n> record(s) from <old dir> into <dir>` | You changed how a dest's directory is spelled; `sm` moved its records for the entries it still owns to the new spelling. Nothing to do; see [If you respell a dest directory](#if-you-respell-a-dest-directory). `would adopt` is the `--dry-run` form. |
| `warning: <a>: <path> is no longer an sm link; leaving it in place` (or `sm copy`) | You replaced an entry `sm` made; `sm` forgets it and leaves yours. |
| `warning: <a>: <path> is managed by sm in <mode> mode; run 'sm clean' to switch this directory to <mode> mode; skipping` | The dest's `copy` setting was flipped. `sm clean --dest <a>` (with the same `--config`) and sync again. |
| `warning: <a>: skipped <file>: absolute symlink -> ...`, `symlink escapes the skill -> ...`, `special file (...)`, `reserved sm name at the skill root`, `no longer a regular file` | Copy mode left that file out. Make the skill self-contained. Names and targets are shown with control characters escaped (`\x1b`). |
| `sm: sync failed: agent <a>: <skill>: <error>` (one line per failure, after the summary) | Copy mode could not copy that skill (often a permission on a file inside it). The other skills were copied; fix the cause and rerun. Exit `1`. |
| `agent <a>: <skill>: open <first link target> (the target of .../SKILL.md): openat SKILL.md: too many levels of symbolic links` | A `SKILL.md` symlink chain longer than 8 links (copy mode). Shorten it or make `SKILL.md` a regular file. |
| `agent <a>: <skill>: open <target> (the target of .../SKILL.md): openat SKILL.md: path escapes from parent` | Copy mode and a `SKILL.md` reached through a symlinked directory. Make `SKILL.md` a regular file or a link straight to one. |
| `... source changed since it was validated: <path>` / `SKILL.md changed since it was validated: <path>` | The source skill (or its linked manifest) was replaced or edited while `sm` was copying it. Run `sync` again; if it recurs, find what is rewriting the source. |
| `refusing to copy <src> to <dst>: the destination overlaps the source` | A source skill is a symlink to the dest directory or to a parent of it. Remove the link. |
| `warning: <a>: previous version kept at <path>; remove it manually (...)` | The new copy is in place; delete the `.sm-old-*` directory by hand. |
| `warning: <a>: could not remove orphaned stage <path>: ...` | Delete that `.sm-stage-*` directory by hand. |
| `another sm or ms process is running (lock <path>)` | Another `sm sync`, `sm clean`, `sm migrate` or `ms` run holds the shared lock, whatever config it uses. Wait for it. If none is running, the lock is not held (it is a kernel lock); retry. |
| `state <path>: unsupported state version ...; refusing to use or overwrite it` (or `has no targets object`, `target directory "<dir>" is not a clean path`, `parse state`, `invalid recorded name`, `empty recorded store path`, `is not absolute`) | That config's ledger was written by another release or edited. Restore it, or move it aside and rebuild (see below). |
| `refusing target dir <path>: world-writable (fix with: chmod o-w '<path>')` / `not owned by the current user (the directory must be owned by you)` / `not a directory` | Fix the directory's owner or mode. `sync` adds `sync stops at this dest: fix the directory, or remove dest <a> from the config`; `clean` adds the `sm clean --dest <other>` hint for the other dests. `clean` and link-mode removals refuse in such a directory too. |
| status `orphaned`, `aliased`, `unclassifiable target` lines | See the [`status` labels](#sm-status). |
| status shows `unmanaged` entries after you respelled a dest directory, or moved a config | Respelled: expected until the next `sm sync` adopts them. Moved config: the ledger stayed with the old path; move the file back, `sm clean --config <old path>`, then move it. |

If a ledger is lost or must be discarded, move it aside (it is
`~/.local/state/skills-mapper/<config>-<hash>.state.json`; the `config` field
inside names its config), remove the links `sm` made (in symlink mode they all
point into a source, for example
`find ~/.claude/skills -maxdepth 1 -lname "$HOME/skills/*" -delete`), and run
`sm sync` again.

### If you respell a dest directory

This is an advanced case. If you change how a dest's directory is spelled in
the config (say `~/.claude/skills` becomes `~/claude/claude/skills` because
`~/.claude` is a symlink to `~/claude/claude`), the ledger still holds `sm`'s
records under the old spelling. `sync` notices that both spellings are the
same real directory and adopts every record whose entry is still `sm`'s by
identity, always printing one line per old spelling (`--dry-run` prints `would
adopt` and changes nothing):

```
$ sm sync
adopted 2 record(s) from ~/.claude/skills into ~/claude/claude/skills
sync: claude-code +0 -0
```

Only the records of the dest's mode move. A record whose entry you replaced is
not adopted (the entry is reported as `not managed by sm` and left alone), and
a name the new spelling already records keeps its own record if that record
still verifies (otherwise the verified record from the old spelling replaces
it); such leftovers stay under the old spelling, which `status` lists as an
`aliased target` until `sm clean --orphans` merges or drops them.

After respelling, and before the next `sm sync`, `sm status` shows the entries
under the new spelling as `unmanaged` and the old spelling as an `aliased
target`; this is expected. `sm clean` adopts the same records first, so
cleaning after a respelling still removes the links. `sm clean --orphans`
merges (`merged <n> record(s) from <old> into <dir>`) or drops
(`same directory as dest <a>; dropped its duplicate record, removed nothing`)
whatever is left under the old spelling.

### `ms`

| Message | Meaning and fix |
| --- | --- |
| `ms: warning: skipping symlink <path> (use --follow-symlinks)` | A symlinked skill directory. Pass `--follow-symlinks` if you want it. Links that `sm` made point into the store and should stay skipped. |
| `ms: warning: refusing to follow <path>: it points to an ancestor of the source (...)` | The link would walk a parent of the source. Ingest the target directly instead. |
| `ms: warning: <path> is the same directory as <path>; ingesting it once` | Informational. |
| `ms: warning: skipping <path>: invalid skill name "<name>"` | The frontmatter `name` must match `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`. |
| `ms: warning: skipping <path>: invalid frontmatter in ...; frontmatter must be valid YAML (quote values that contain ": ")` | For example `description: Use when: x` must be quoted. |
| `ms: warning: skipping <path>: duplicate skill name "<name>" (keeping <path>)` | Two skills share a name; the one kept is named. |
| `ms: warning: skipped <name>: <path> exists; use --force to overwrite` | Already in the store. Use `--force` to replace it. |
| `ms: destination <d> overlaps the source <s> ...; refusing to ingest into the tree being read` | Choose a destination outside the source. |
| `ms: warning: skipped <name>: refusing to write <path>: overlaps source <path>` | A followed link makes that skill's target and source overlap; the skill is skipped and counted, the rest continue. Ingest without the link. |
| `ms: warning: skipping <path>: SKILL.md is a symlink that leaves the skill; not ingested` | The skill's `SKILL.md` is absolute, or reaches outside the skill (also through a linked subdirectory). `ms` does not copy a manifest from outside the skill; make it a regular file or a relative link inside the skill. |
| `ms: warning: skipping <path>: SKILL.md cannot be resolved inside the skill` | A `SKILL.md` link loop, a chain of more than 8 links, or a path through something that is not a directory. |
| `ms: <name>: cannot write <path>: ...` then `ms: <n> skill(s) could not be written` (exit `1`) | One skill failed (for example an unreadable file inside it); the others were written. Fix it and rerun (existing skills are skipped without `--force`). |
| `ms: ... source changed since it was validated: <path>` | The skill directory was replaced while `ms` was reading it. Nothing is written for it; rerun. |
| `ms: unsupported source format "<f>"` | Only `claude-code` exists. |
| `ms: source: stat <path>: no such file or directory`, `source <path> is not a directory` | Check the path. `$VAR` is not expanded by `ms`; let the shell do it (no quotes). |
| `note: <n> ingested skill(s) came from plugin directories; ...` | Review those skills before running `sm sync`. |
| `ms: parse ingest ledger <path>: ...` / `unsupported version` | The ledger is damaged; `ms` refuses to write. Repair or move it aside. |
| `ms: skills were written to <dest> but the ingest log could not be saved: ...` | The skills are in the store; fix `~/.local/state/skills-mapper/` and note their origin. |
| `ms: refusing target dir <path>: world-writable (fix with: chmod o-w '<path>')` (or `not owned by the current user`, `not a directory`) | The destination must be owned by you and not world-writable. Fix it, then rerun. |
| `ms: another sm or ms process is running (lock <lock path>)` | `sm sync`, `sm clean`, `sm migrate` or another `ms` holds the shared lock. Wait, then rerun. |
| `ms: another ms process is running (lock <ledger path>)` | Another `ms` holds the ledger lock. Wait, then rerun. |

## Uninstall

```sh
# 1. Remove every link and copy sm made. Do this before deleting the ledgers.
ls ~/.config/skills-mapper/*.json  # every config, including profiles
sm clean --config <name>           # once per profile
sm clean                           # the default config

# 2. Optionally give agents real directories again, from your backup or the store:
mkdir -p ~/.claude/skills
mv ~/claude-skills-backup/* ~/.claude/skills/
#    The glob skips dotfiles, and sm symlinks in the backup would dangle once the
#    store is gone: look in ~/claude-skills-backup first, move only what you want.
#    or: cp -r ~/skills/<name> ~/.claude/skills/

# 3. Remove the binaries (whichever way you installed them), the configs, and
#    the state directory (ledgers, lock, ingest log).
rm ~/.local/bin/sm ~/.local/bin/ms   # make install
#  or: sudo apt remove skills-mapper   (.deb)
#  or: brew uninstall skills-mapper    (Homebrew)
#  or: rm "$(go env GOPATH)/bin/sm" "$(go env GOPATH)/bin/ms"   (go install)
rm -r ~/.config/skills-mapper ~/.local/state/skills-mapper
rm -r ~/.local/share/skills-mapper   # only if left over from 0.3

# 4. Optionally remove the store itself (and the 0.3 store, if you still have it).
rm -r ~/skills
# rm -r ~/.local/share/skills
```

## Files and locations

`$XDG_CONFIG_HOME` defaults to `~/.config`, `$XDG_STATE_HOME` to
`~/.local/state` and `$XDG_DATA_HOME` to `~/.local/share`; a relative value is
ignored, as the XDG specification requires.

**Configuration** (hand-edited; fine to keep in dotfiles):

| Path | What |
| --- | --- |
| `$XDG_CONFIG_HOME/skills-mapper/config.json` | The default config: `sources`, `dests`, `skills`. |
| `$XDG_CONFIG_HOME/skills-mapper/<name>.json` | Profiles, used with `--config <name>`. A config can also live anywhere and be passed by path. |

**State** (written by `sm` and `ms`, private to this machine; **do not** sync or
commit it):

| Path | What |
| --- | --- |
| **`$XDG_STATE_HOME/skills-mapper/`** (`~/.local/state/skills-mapper/`) | Everything `sm` and `ms` record for themselves. Created `0700`; `sm sync` and `sm clean` tighten an existing one you own to `0700`. |
| `.../<config>-<hash>.state.json` | One ledger per config (`config-1a2b3c4d.state.json` for `config.json`): the links and copies that config placed (`0600`). `<hash>` comes from the config's full path, so it follows the file's location. |
| `.../sm.lock` | The lock every `sm sync`, `sm clean`, `sm migrate` and `ms` run takes, so they never overlap. |
| `.../ingest-log.json`, `.../ingest-log.json.lock` | `ms`'s ingest ledger (`0600`) and its lock, taken after `sm.lock`; `sm` never takes it. |

**Skills**:

| Path | What |
| --- | --- |
| `~/skills/` | The default store, unless `$SM_DEFAULT_STORE_DIR` is set: where `ms` and `install-skill` write, and the first default source. |
| `$SM_DEFAULT_STORE_DIR` | Environment variable: relocates the default store for `sm`, `ms` and `install-skill`. |
| `$XDG_DATA_HOME/skills/` | The 0.3 default store; still a default source, never written to. |
| `<dest dir>/<name>/.sm-copy` | Copy-mode provenance marker. |
| `<dir>/.sm-stage-*`, `<dir>/.sm-old-*` | Temporary staging and set-aside directories during a copy or replacement. |

Left behind by 0.3 until you delete them (after `sm migrate`):
`~/.config/skills-mapper/agents.toml`, `~/.config/skills-mapper/profiles/`, and
`~/.local/share/skills-mapper/` (`state.json` and the old ingest log).

## Development

Build and test only through the Makefile (`make help` lists the targets):

| Target | Does |
| --- | --- |
| `make build` | Build `bin/sm` and `bin/ms`. |
| `make test`, `make run-tests` | Run all tests. |
| `make fmt` | `go fmt`. |
| `make vet` | `go vet`. |
| `make lint` | `gofmt` check and `go vet`. |
| `make vuln` | Run `govulncheck` (must be installed; not part of `all` or `test`). |
| `make deps` | Download and tidy dependencies. |
| `make install` | Install `sm` and `ms` to `~/.local/bin`. |
| `make clean` | Remove build artifacts (`bin/` and `dist/`). |
| `make prereqs` | Install the pinned GoReleaser (v2.18.3) if it is missing. |
| `make snapshot` | Local GoReleaser run into `dist/`: tarballs, `.deb` packages, Homebrew formula. Publishes nothing. |
| `make deb` | The `.deb` packages (amd64, arm64) in `dist/`, via `snapshot`. |
| `make release` | Tag HEAD with `version/VERSION`, push `main` and the tag, publish the GitHub release, `.deb` packages and Homebrew formula, then print how to upgrade a host. |
| `make upgrade-help` | Print the commands that upgrade a host to `version/VERSION` with the `.deb` or Homebrew. |
| `make all` | Test, then build. |
| `make help` | List the targets (also the default). |

### Releasing

Releases are built by [GoReleaser](https://goreleaser.com) from
`.goreleaser.yaml`: static (CGO off) binaries for Linux and macOS on amd64 and
arm64, one `.tar.gz` per platform holding both binaries, `.deb` packages for
Linux amd64 and arm64, checksums, and the Homebrew formula pushed to
[gherlein/homebrew-tap](https://github.com/gherlein/homebrew-tap).
`version/VERSION` is the single source of truth for the version: it is embedded
in both binaries (`sm --version`, `ms --version`).

```sh
make prereqs      # installs goreleaser if missing
make snapshot     # builds everything into dist/ and publishes nothing
```

To release, set `version/VERSION` to the new `X.Y.Z`, commit it on `main`, and
run the release:

```sh
echo X.Y.Z > version/VERSION
git commit -am "release X.Y.Z"
make release
```

`make release` does the rest: it tags HEAD `vX.Y.Z` (the version
`sm --version` reports), pushes `main` and the tag, publishes, and finally
prints the commands that upgrade a host to that release with the `.deb` or
Homebrew (`make upgrade-help` prints them again). It first
refuses, changing nothing, if the tree is not clean, the branch is not `main`,
`main` is behind `origin/main`, or `vX.Y.Z` already exists on another commit
(bump the version). A tag that already points at HEAD is reused, so a release
can be run again after a failure before publishing. The release needs a GitHub token that can write to this repository and to the tap. `make release` uses `GITHUB_TOKEN` if it is set, otherwise `gh auth token`, so a logged-in `gh` is enough (`HOMEBREW_TAP_TOKEN`, if set, is used for the tap push only). `gh auth token` itself returns `GH_TOKEN` or `GITHUB_TOKEN` when either is set in the shell, so a stale one there gives `401 Bad credentials`: unset it and run again. If the GitHub release is created but the formula push fails, do not run the release again; open a pull request to the tap with `dist/homebrew/Formula/skills-mapper.rb` instead.

Project structure:

```
cmd/sm/              sm entry point
cmd/ms/              ms entry point
internal/
  agents/            known-agent registry; dest path expansion and checks
  carried/           install-skill (--dir, --force) and print-skill
  cli/               sm commands: sync, status, clean, probe, init, migrate
  config/            config files: --config resolution, strict JSON load, atomic write
  ingest/            ms discovery, skill writing, ingest ledger
  legacy/            reads 0.3's agents.toml, profiles and state.json for sm migrate
  link/              symlink create/remove, safe copy, swap, staging, ownership checks
  mapsel/            select a config's skills list from the sources
  mscli/             ms command line
  pathutil/          ~ expansion, XDG directories, symlink resolution, overlap checks
  probe/             agent detection; adding dests to a config
  skillmeta/         SKILL.md frontmatter reading and the skill name pattern
  state/             per-config ledgers, identity-based reconcile planner, the lock
  store/             default and legacy store, default sources, source enumeration
  helpinfo/          the live "on this machine" lines in sm and ms help
skill/               the carried sm-cli skill (embedded), conformance tests
version/             VERSION, the release version embedded in both binaries
```

Specifications and design:

- [`SKILLS-DIRECTORY-SPEC.md`](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILLS-DIRECTORY-SPEC.md): the store location and skill directory contract.
- [`SKILL-INSTALL-SPEC.md`](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md): how a tool carries and installs its own skill.
- [`docs/DESIGN.md`](docs/DESIGN.md): design of `sm` and `ms`.
- [`VISION.md`](VISION.md) and [`NEEDED.md`](NEEDED.md): the problem and the motivation.
- [`docs/plans/`](docs/plans/): implementation plans.

## Tools that carry their own skill

`sm` and `ms` carry their own skill this way: `sm install-skill` (or `ms
install-skill`) puts the `sm-cli` skill in the store (`~/skills`, or the folder
given with `--dir`), ready for `sm sync`, and `sm print-skill` writes it to
stdout. The same
[Skill Self-Installation Specification](https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md) is followed by
other tools, each embedding its skill in the executable so `<tool> print-skill`
shows it to an agent immediately and `<tool> install-skill` puts it in the
store:

| Logo | Tool | What it does |
| --- | --- | --- |
| <a href="https://github.com/gherlein/gofi"><img src="https://raw.githubusercontent.com/gherlein/gofi/main/images/gofi-logo.png" height="96" alt="gofi logo"></a> | [gofi](https://github.com/gherlein/gofi) | Go command-line tool and library for UniFi controllers: fixed IP assignments, local DNS, clients and networks. |
| <a href="https://github.com/gherlein/gogl"><img src="https://raw.githubusercontent.com/gherlein/gogl/main/images/gl-gopher-antennas-transparent.png" height="96" alt="gogl logo"></a> | [gogl](https://github.com/gherlein/gogl) | Go command-line tool and library for GL.iNet travel routers running firmware 4.x. |

### Building your own skill-aware tool

The carried `sm-cli` skill includes a language-neutral guide for
agents building such a tool, plus a check script that verifies it. After
`sm install-skill`, they are in the store:

- `sm-cli/references/building-skill-aware-tools.md`: the steps,
  from skill layout and carrying it inside the executable (Go, Rust, C,
  interpreted languages) to store resolution (`--dir`, then
  `SM_DEFAULT_STORE_DIR`, then `~/skills`), crash-safe install, `--force`,
  `print-skill` and exit statuses.
- `sm-cli/references/check-install-skill.sh`: run
  `bash ~/skills/sm-cli/references/check-install-skill.sh '<tool command>' <skill-name>`.
  It works in a throwaway `HOME`, prints one `PASS:`/`FAIL:` line per check,
  and exits `0` only when the tool conforms. `sm` and `ms` both pass it.

## Credits

The Go gopher in the logo was designed by Renee French and is licensed under [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/).

## License

MIT. See [LICENSE](LICENSE).

## Write-ups

I wrote about this on my blog:

- [Review Agent Skills Before You Install Them](https://blog.herlein.com/post/review-agent-skills-before-installing/)
- [Control Power to Devices from the Command Line, or from an AI Agent](https://blog.herlein.com/post/pctl-power-control/)
- [My Skills Live in Git. sm Puts Them Where Claude Looks.](https://blog.herlein.com/post/my-skills-live-in-git/)
- [Skills Are the New Man Pages](https://blog.herlein.com/post/skills-are-the-new-man-pages/)
- [Re-use your skills across all your coding agents](https://blog.herlein.com/post/skills-mapper-sm/)
