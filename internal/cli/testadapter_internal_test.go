package cli

import (
	"io"

	"github.com/gherlein/sm/internal/config"
)

// testOpts are the sync options the internal tests were written against: one
// CopyMode for every dest. The adapters below apply it to each dest's own
// Copy setting and keep the lock beside the ledger.
type testOpts struct {
	CopyMode   bool
	DryRun     bool
	Verbose    bool
	AllowEmpty bool
}

func withCopy(cfg config.Config, copyMode bool) config.Config {
	cfg.Agents = append(cfg.Agents[:0:0], cfg.Agents...)
	for index := range cfg.Agents {
		cfg.Agents[index].Copy = copyMode
	}
	return cfg
}

func testSync(cfg config.Config, storeDirs []string, statePath string, opts testOpts, log io.Writer) (string, error) {
	return doSync(withCopy(cfg, opts.CopyMode), storeDirs, statePath, statePath,
		syncOptions{DryRun: opts.DryRun, Verbose: opts.Verbose, AllowEmpty: opts.AllowEmpty}, log)
}

func testClean(cfg config.Config, statePath, only string, orphans bool, out io.Writer) (string, error) {
	return doClean(cfg, statePath, statePath, only, orphans, out)
}

func testStatus(cfg config.Config, storeDirs []string, statePath string, _ bool, out io.Writer) error {
	return doStatus(cfg, storeDirs, statePath, out)
}
