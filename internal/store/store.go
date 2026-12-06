// Package store enumerates conforming skill directories in the canonical,
// agent-neutral skills store.
package store

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/skillmeta"
)

const (
	skillFileName      = "SKILL.md"
	storeDirectoryName = "skills"

	// worldWritable marks a store any user could plant or swap skills in.
	worldWritable fs.FileMode = 0o002
)

// Skill is a conforming skill directory in the store.
type Skill struct {
	// Name is the directory name, which is authoritative.
	Name string
	// Dir is the path to the skill directory.
	Dir string
	// Identity is the os.Stat of Dir (its real directory) taken just before
	// the skill was validated. A copy is made only from that very directory,
	// so an entry swapped for a link elsewhere during or after validation is
	// refused.
	Identity fs.FileInfo
	// ManifestIdentity is the os.FileInfo of the SKILL.md file validation
	// actually read (the symlink's target when SKILL.md is a link). sm --copy
	// copies a symlinked manifest by content and requires that same file, so
	// a target swapped after validation is never copied in its place.
	ManifestIdentity fs.FileInfo
}

// DefaultStoreEnv names the environment variable that relocates the default
// store: the one store ms and install-skill write to when not told otherwise.
const DefaultStoreEnv = "SM_DEFAULT_STORE_DIR"

// DefaultPath returns $SM_DEFAULT_STORE_DIR when it is set, otherwise ~/skills.
// A set but empty or relative SM_DEFAULT_STORE_DIR is an error: the user named
// this variable on purpose, and quietly falling back would write to or read
// the wrong store. A leading "~" is expanded so the value can be written as in
// a config file.
func DefaultPath() (string, error) {
	if value, isSet := os.LookupEnv(DefaultStoreEnv); isSet {
		if value == "" {
			return "", fmt.Errorf("%s is set but empty", DefaultStoreEnv)
		}
		expanded, err := pathutil.ExpandTilde(value)
		if err != nil {
			return "", fmt.Errorf("%s: %w", DefaultStoreEnv, err)
		}
		if !filepath.IsAbs(expanded) {
			return "", fmt.Errorf("%s=%q is not an absolute path", DefaultStoreEnv, value)
		}
		return filepath.Clean(expanded), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, storeDirectoryName), nil
}

// LegacyPath returns $XDG_DATA_HOME/skills, the default store of releases
// before 0.4. Tools built against that contract still install there, so sm
// reads it by default alongside DefaultPath.
func LegacyPath() (string, error) {
	dataHome, err := pathutil.DataHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataHome, storeDirectoryName), nil
}

// DefaultSources returns the folders a config without "sources" reads, in
// order: the default store, then the legacy store. Either may be missing; the
// caller skips the ones that do not exist.
func DefaultSources() ([]string, error) {
	defaultStore, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	legacy, err := LegacyPath()
	if err != nil {
		return nil, err
	}
	return []string{defaultStore, legacy}, nil
}

// Listing is the result of enumerating a store.
type Listing struct {
	// Skills are the conforming skills sorted by name.
	Skills []Skill
	// Warnings describe entries that were skipped.
	Warnings []string
	// Unusable is the sorted set of entry names that exist but are
	// non-conforming or unreadable; callers must not treat them as absent.
	Unusable []string
}

// Enumerate returns the conforming immediate subdirectories of storeDir sorted
// by name. Non-conforming subdirectories yield warnings, not errors; the error
// is non-nil only when storeDir itself cannot be read. Entries beginning with
// "." (such as .git) are ignored silently.
func Enumerate(storeDir string) (Listing, error) {
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return Listing{}, fmt.Errorf("read skills store: %w", err)
	}

	var listing Listing
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		// Symlinked skill directories are resolved so a linked skill counts.
		skillDir := filepath.Join(storeDir, entry.Name())
		info, err := os.Stat(skillDir)
		if err != nil {
			listing.Warnings = append(listing.Warnings, pathutil.Printable(fmt.Sprintf("skipping %q: %v", entry.Name(), err)))
			listing.Unusable = append(listing.Unusable, entry.Name())
			continue
		}
		if !info.IsDir() {
			continue
		}

		manifest, problem := checkSkill(entry.Name(), skillDir)
		if problem != "" {
			listing.Warnings = append(listing.Warnings, pathutil.Printable(problem))
			listing.Unusable = append(listing.Unusable, entry.Name())
			continue
		}
		listing.Skills = append(listing.Skills, Skill{Name: entry.Name(), Dir: skillDir, Identity: info, ManifestIdentity: manifest})
	}

	sort.Slice(listing.Skills, func(first, second int) bool { return listing.Skills[first].Name < listing.Skills[second].Name })
	sort.Strings(listing.Unusable)
	return listing, nil
}

// StoreListing is one store's own enumeration, kept beside the merged one so
// callers can report each store separately.
type StoreListing struct {
	Dir     string
	Listing Listing
}

// EnumerateStores enumerates every store in order and merges the results into
// one listing, as if they were a single store. A skill name may come from only
// one store: a name that is a skill in two stores, or a skill in one and an
// unusable entry in another, is an error naming both, because either choice
// would silently hide a skill the user keeps. The same unusable name in two
// stores is not an error since nothing would be linked for it. Any store that
// cannot be read fails the whole call, so a missing store never looks like a
// store whose skills were deleted.
func EnumerateStores(storeDirs []string) (Listing, []StoreListing, error) {
	var merged Listing
	perStore := make([]StoreListing, 0, len(storeDirs))
	// Each map records the path a name was first seen at, for the error.
	skillSource := make(map[string]string)
	unusableSource := make(map[string]string)
	for _, storeDir := range storeDirs {
		// Enumerate's error already names the store path.
		listing, err := Enumerate(storeDir)
		if err != nil {
			return Listing{}, nil, err
		}
		perStore = append(perStore, StoreListing{Dir: storeDir, Listing: listing})
		for _, skill := range listing.Skills {
			if previous, seen := skillSource[skill.Name]; seen {
				return Listing{}, nil, duplicateError(skill.Name, previous, skill.Dir)
			}
			if previous, seen := unusableSource[skill.Name]; seen {
				return Listing{}, nil, duplicateError(skill.Name, previous, skill.Dir)
			}
			skillSource[skill.Name] = skill.Dir
			merged.Skills = append(merged.Skills, skill)
		}
		for _, name := range listing.Unusable {
			here := filepath.Join(storeDir, name)
			if previous, seen := skillSource[name]; seen {
				return Listing{}, nil, duplicateError(name, previous, here)
			}
			if _, seen := unusableSource[name]; seen {
				continue
			}
			unusableSource[name] = here
			merged.Unusable = append(merged.Unusable, name)
		}
		merged.Warnings = append(merged.Warnings, listing.Warnings...)
	}
	sort.Slice(merged.Skills, func(first, second int) bool { return merged.Skills[first].Name < merged.Skills[second].Name })
	sort.Strings(merged.Unusable)
	return merged, perStore, nil
}

func duplicateError(name, first, second string) error {
	return fmt.Errorf("skill %q is in more than one store: %s and %s; keep it in one store only", name, first, second)
}

// RequireDistinct refuses a store list in which one store equals or contains
// another: their skills would be enumerated twice or a nested store would be
// read as a non-conforming entry of its parent. The paths must already be
// symlink-resolved, since the comparison is lexical.
func RequireDistinct(storeDirs []string) error {
	for first := 0; first < len(storeDirs); first++ {
		for second := first + 1; second < len(storeDirs); second++ {
			if pathutil.Overlaps(storeDirs[first], storeDirs[second]) {
				return fmt.Errorf("stores %s and %s overlap; each store must be a separate directory", storeDirs[first], storeDirs[second])
			}
		}
	}
	return nil
}

// RequireNotWorldWritable refuses a store directory (a symlinked one is judged
// by its target) that any user can add entries to: such a user could plant a
// skill, or swap one for a link to another directory, and sm would fan it out
// to every agent. A group-writable store and a store owned by someone else are
// left to the user's judgment.
func RequireNotWorldWritable(storeDir string) error {
	info, err := os.Stat(storeDir)
	if err != nil {
		return fmt.Errorf("inspect store %s: %w", storeDir, err)
	}
	if info.Mode().Perm()&worldWritable != 0 {
		return fmt.Errorf("store %s is world-writable; refusing", storeDir)
	}
	return nil
}

// checkSkill returns the identity of the manifest it read and an empty
// string when the directory conforms, otherwise a human-readable warning.
func checkSkill(directoryName, skillDir string) (fs.FileInfo, string) {
	if !skillmeta.ValidName(directoryName) {
		return nil, fmt.Sprintf("skipping %q: illegal skill name (must match %s)", directoryName, skillmeta.NamePattern)
	}
	declaredName, manifest, err := skillmeta.ReadNameInfo(filepath.Join(skillDir, skillFileName))
	if err != nil {
		return nil, fmt.Sprintf("skipping %q: %v", directoryName, err)
	}
	if declaredName != directoryName {
		return nil, fmt.Sprintf("skipping %q: name mismatch, %s declares %q", directoryName, skillFileName, declaredName)
	}
	return manifest, ""
}
