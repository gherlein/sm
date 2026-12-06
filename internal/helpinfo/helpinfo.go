// Package helpinfo describes this machine's skills setup for the sm and ms help
// screens. Help must always print, so nothing here returns an error: a
// problem is rendered into the text the user reads instead.
package helpinfo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/gherlein/sm/internal/pathutil"
	"github.com/gherlein/sm/internal/store"
)

// DefaultStore describes the default store: its path, how many skills it
// holds, and where the path came from, or the error that keeps it from being
// resolved.
func DefaultStore() string {
	storeDir, err := store.DefaultPath()
	if err != nil {
		return "error: " + pathutil.Printable(err.Error())
	}
	origin := "where ms and install-skill write; set " + store.DefaultStoreEnv + " to move it"
	if _, isSet := os.LookupEnv(store.DefaultStoreEnv); isSet {
		origin = "where ms and install-skill write; set by " + store.DefaultStoreEnv
	}
	return fmt.Sprintf("%s  (%s; %s)", pathutil.Printable(storeDir), StoreContents(storeDir), origin)
}

// StoreContents summarizes a store directory as its conforming skill count,
// or says why it has none to count.
func StoreContents(storeDir string) string {
	listing, err := store.Enumerate(storeDir)
	if errors.Is(err, fs.ErrNotExist) {
		return "does not exist yet"
	}
	if err != nil {
		return "cannot be read: " + pathutil.Printable(err.Error())
	}
	return fmt.Sprintf("%d skills", len(listing.Skills))
}
