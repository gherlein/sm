package cli

import (
	"os"
	"testing"

	"github.com/gherlein/sm/internal/store"
)

func TestMain(m *testing.M) {
	// A developer's SM_DEFAULT_STORE_DIR would otherwise redirect the default
	// store away from the temp XDG_DATA_HOME each fixture sets up. Tests that
	// exercise the variable set it themselves with t.Setenv.
	if err := os.Unsetenv(store.DefaultStoreEnv); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
