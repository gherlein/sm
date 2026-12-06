# Sample `sm` configs

Each file is a complete config. JSON has no comments, so each one is explained
here. Copy one into `~/.config/skills-mapper/`, edit the folders and skill
names to match yours, and use it:

```sh
cp everyday.json ~/.config/skills-mapper/config.json    # the default config
cp go-review.json ~/.config/skills-mapper/               # a profile
sm sync --config go-review --dry-run                     # preview, then drop --dry-run
```

`sm init` refuses to overwrite a config, and `sm probe` only adds dests, so
copying a sample over an existing `config.json` is the one way to replace it:
look at it first. The skill names in the profiles come from one real library;
`sm sync` stops with `unknown skills: <names>` for any your sources don't have.

| File | Use it as | What it does |
| --- | --- | --- |
| [`everyday.json`](everyday.json) | `config.json` | Every skill in the default sources (`~/skills`, or `$SM_DEFAULT_STORE_DIR`, plus the legacy `~/.local/share/skills`) linked into Claude Code, Copilot and pi. No `sources` and no `skills`, so it follows whatever is in the store. |
| [`multiple-sources.json`](multiple-sources.json) | `config.json` | Reads three folders: the store, a personal skills checkout and a team checkout. A listed `sources` replaces the defaults, so `~/skills` is listed to keep what `ms` and `install-skill` write. Every folder must exist, and a skill name may be in only one of them. |
| [`go-review.json`](go-review.json) | a profile | Four review skills placed in one sub-agent's run folder. `sm sync --config go-review` before the run, `sm clean --config go-review` after. Its ledger is its own, so your agents are never touched. |
| [`project-go.json`](project-go.json) | a profile | Go skills for one repository, as project-level Claude Code skills in `<repo>/.claude/skills`. Add the repo's `.claude/skills/` to its `.gitignore`: the entries are symlinks into your home. |
| [`container-worker.json`](container-worker.json) | a profile | Real copies (`"copy": true`) for a container that mounts `~/containers/worker` as its home and cannot follow symlinks out of it. Re-run `sm sync --config container-worker` after editing skills to refresh the copies. |

Rules worth remembering (the README's
[Configuration](../../README.md#configuration) section has all of them):

- `dir` and `sources` expand a leading `~` and `$VAR`; an unset variable is an
  error, and the result must be absolute.
- `name` defaults to `dir`; names must be unique, and `sm clean --dest NAME`
  uses them.
- Omit `sources` for the defaults and `skills` for every skill; an empty list
  is an error.
- Each config keeps its own ledger in `~/.local/state/skills-mapper/`. Before
  moving or renaming a config file, `sm clean --config <old path>`.
