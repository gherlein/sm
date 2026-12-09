# Building a skill-aware tool

How to make any command-line tool, in any language, carry the skill that
teaches an agent to use it, and install that skill where `sm` (and every other
consumer of the agent-neutral store) will find it. A tool built this way is
"sm-aware": `<tool> install-skill` followed by `sm sync` puts its skill in
every agent the user runs.

The specifications are authoritative; this guide condenses them into an order
of work. When in doubt, read them:

- Skill Self-Installation Specification v0.7 (`install-skill`, `--dir`,
  `print-skill`, exit statuses):
  https://github.com/gherlein/skill-embedding-standard/blob/main/SKILL-INSTALL-SPEC.md
- Skills Directory Specification v0.4 (store location `~/skills`, the legacy
  location, skill format, equivalence):
  https://github.com/gherlein/skill-embedding-standard/blob/main/SKILLS-DIRECTORY-SPEC.md

**Definition of done:** the bundled check script passes against the built
tool (see [Verify](#7-verify)). Following the steps is not enough on its own.

## 1. Write the skill in the tool's repository

```
skill/
└── <name>/
    ├── SKILL.md        # frontmatter name: <name>, then instructions
    └── ...             # optional bundled files (references, scripts)
```

- `<name>` matches `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$` and **equals** the
  frontmatter `name` in `SKILL.md`. Use `skill/<name>/SKILL.md`, never
  `skill/SKILL.md`.
- Exactly **one** skill per tool.
- **Self-contained:** nothing in the skill may point outside its own
  directory (no links to `docs/...`, `README.md` or other repo files). It is
  installed from a lone binary with no surrounding tree.
- `SKILL.md` must make sense on its own: `print-skill` emits only `SKILL.md`,
  and bundled files exist only after `install-skill`.

## 2. Carry the skill inside the executable

The skill must be **inside the built artifact**, so a single binary (or a
single-file distributable) with nothing beside it can install it. Never read
it from a path next to the binary, the network, or the source tree at run
time. The mechanism is your choice:

| Language | Mechanism |
| --- | --- |
| Go | Put `skill/embed.go` **beside** the skill directory (one level up) with `//go:embed all:<name>` and export the `embed.FS`. `go:embed` cannot reach `..`, and an `embed.go` inside the skill would get installed with it. `all:` keeps dotfiles. |
| Rust | `include_dir!("$CARGO_MANIFEST_DIR/skill/<name>")` (crate `include_dir`), or one `include_bytes!` per file in a generated module. |
| C / C++ | Generate a source file of byte arrays at build time (`xxd -i`, or `#embed` with C23). |
| Python, Node, other interpreted | Generate, at build time, a module that holds every skill file's relative path and bytes (for example base64), and ship it inside the package or single-file bundle (zipapp, PyInstaller, `pkg`, a single-file executable). Reading loose files that sit beside the installed package does not meet the "inside the executable" rule. |

Carry the **whole** directory: every file, including dotfiles, with its
relative path.

## 3. Resolve the store, exactly this way

Resolve the store on every invocation, in this order:

1. If `--dir DIR` was given: `DIR`. A leading `~/` (or exactly `~`) becomes
   `$HOME`; a relative path is taken from the current directory. An empty
   value (`--dir ""`, usually an unset shell variable) is a **usage error**
   that writes nothing; never treat it as "not given".
2. Otherwise, if `SM_DEFAULT_STORE_DIR` is **set**:
   - a leading `~/` (or exactly `~`) becomes `$HOME`; nothing else is expanded;
   - the result must be absolute;
   - set but **empty**, or **relative**, is an error. Print a message on stderr
     naming `SM_DEFAULT_STORE_DIR`, exit with your failure status, and **do not
     fall back** to the location below.
3. Otherwise `$HOME/skills` (`~/skills`). Do **not** use
   `$XDG_DATA_HOME/skills`: that was the default before `sm` 0.4. `sm` still
   reads it by default, but new installs belong in `~/skills`.

Then resolve symlinks in the store path (the store is often a link into a
dotfiles or source checkout). Do not read any configuration file, contact the
network, or need credentials. `install-skill` must work on a freshly
downloaded, unconfigured binary.

`sm` reads `~/skills` (or `SM_DEFAULT_STORE_DIR`) without any configuration. A
folder given with `--dir` is read once the user's config lists it in
`"sources"`; say so in your `install-skill --help`.

## 4. Implement `install-skill [--dir DIR] [-f|--force]`

1. Create the store directory if it is missing.
2. Let the target be `<store>/<name>`.
3. If the target exists:
   - If it is **equivalent** to the carried skill (a real directory, not a
     symlink, with the same set of relative file paths and byte-identical
     contents; permissions and timestamps are ignored), succeed and change
     nothing, with or without `--force`.
   - Otherwise, **without** `-f`/`--force`: change nothing, print an error on
     stderr naming the skill and the store path, and exit with your
     **refused** status.
   - **With** `-f`/`--force`: replace it (step 4).
4. Write **crash-safely**:
   - build the whole skill in a staging directory in the **parent of the
     resolved store** (same filesystem, so the final step is a rename), named
     with a dot prefix and an unpredictable suffix, for example
     `.install-skill-<name>.<random>`;
   - when replacing, rename the old target aside (same naming), rename the
     staged directory into place, then delete the old one; on failure, restore
     the old one;
   - never stage inside the store itself, and remove every staging and
     set-aside directory before exiting.
5. Write only `<store>/<name>`. No index, lock or manifest files. Files should
   be readable by the user and not world-writable.
6. Never prompt. The only choices are `--dir` and the presence of
   `-f`/`--force`.

## 5. Implement `print-skill`

Write the **exact bytes** of the carried `SKILL.md` to stdout and nothing else
(no banner, path or trailing text). Take it from inside the executable, never
from the store. Touch nothing on the filesystem. Needs no configuration.

## 6. Exit statuses and output

- Success (installed or equivalent no-op): `0`, messages on stdout.
- **Refused** (exists and differs, no `--force`): a non-zero value.
- **Failure** (store unwritable, I/O error, bad `SM_DEFAULT_STORE_DIR`): a
  **different** non-zero value.
- **Usage error** (unknown flag, positional argument, empty `--dir`): `2` is
  conventional.
- Every error goes to stderr. Document the values in `install-skill --help`.

`sm` and `ms` use `0` ok, `1` failure, `2` usage error, `3` refused. Reusing
that set is the simplest choice.

## 7. Verify

This skill bundles a language-neutral check script. Once the tool builds, run:

```sh
bash <store>/sm-cli/references/check-install-skill.sh '<tool command>' <name>
# for example:
bash ~/skills/sm-cli/references/check-install-skill.sh ./bin/mytool mytool
bash ~/skills/sm-cli/references/check-install-skill.sh 'python3 dist/mytool.pyz' mytool
```

Run it with `bash`: `install-skill` installs bundled files without the
executable bit. The tool command is split on whitespace. The script works in a
throwaway `HOME` and `XDG_DATA_HOME` (your real store is never touched) and
prints one `PASS:`/`FAIL:` line per check:

- `print-skill` output declares the name and touches nothing;
- install into a missing store at `~/skills` (not `$XDG_DATA_HOME/skills`);
  `SKILL.md` matches `print-skill` byte for byte;
- no staging leftovers;
- re-run over an identical copy is a no-op;
- a modified copy is refused, left untouched, with stderr naming the skill;
- `--force` and `-f` each replace a modified copy;
- `SM_DEFAULT_STORE_DIR` absolute and `~/` forms are honored, empty and
  relative are errors that write nothing;
- refused and failure exit statuses differ;
- `--dir DIR` installs into `DIR` ahead of `SM_DEFAULT_STORE_DIR`, expands `~`,
  takes relative paths from the current directory, and an empty `--dir` is an
  error that writes nothing.

Fix every `FAIL:` line and re-run until it prints `all checks passed`. Then
`<tool> install-skill && sm sync` delivers the skill to every agent.

## 8. Offer a source-tree install target (optional)

A source checkout often carries an unreleased skill, so a build-system target
that installs it must never fall back to a default store. If your repository
offers one:

- Name it `install-skills` (a `make` target, or your build system's
  equivalent).
- Require `SKILLS_DIR`. When it is unset, empty or only whitespace, print a
  message naming `SKILLS_DIR` on stderr and fail **before** building or
  writing anything. Do not fall back to `SM_DEFAULT_STORE_DIR` or `~/skills`.
- Build the tool, then run `<tool> install-skill --dir "$(SKILLS_DIR)"`.
  Leave `~` expansion, relative paths and the conflict rules to the tool.
- Pass `--force` only when `FORCE` is set to a non-empty value.

```make
install-skills: require-skills-dir build
	$(BINDIR)/mytool install-skill --dir "$(SKILLS_DIR)" $(if $(FORCE),--force)

require-skills-dir:
	@if [ -z "$(strip $(SKILLS_DIR))" ]; then \
		echo "SKILLS_DIR is required, for example: make install-skills SKILLS_DIR=~/skills" >&2; \
		exit 2; \
	fi
```

This rule binds only the build-system target. `<tool> install-skill` with no
`--dir` still installs into the default store (section 3), so a downloaded
binary needs no setup.

## Common mistakes

- Skill directory name differs from the frontmatter `name`.
- `SKILL.md` links to files elsewhere in the repository.
- Reading the skill from disk next to the binary instead of from inside it.
- Ignoring `SM_DEFAULT_STORE_DIR`, or falling back to `~/skills` when it is
  invalid.
- Defaulting to the old `$XDG_DATA_HOME/skills` instead of `~/skills`.
- Not supporting `--dir`, or treating an empty `--dir` as the default store.
- An `install-skills` build target that runs without `SKILLS_DIR`, or falls
  back to the default store when it is unset.
- Writing straight into `<store>/<name>` (a crash leaves a half skill), or
  staging inside the store.
- Overwriting a user's modified copy without `--force`.
- Same exit status for refused and failure.
- Printing a banner or path on stdout from `print-skill`.
