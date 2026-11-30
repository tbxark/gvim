package app

import (
	"fmt"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/tbxark/gvim/authority"
	"github.com/tbxark/gvim/gitstate"
	"github.com/tbxark/gvim/internal/tui/searchpanel"
	"github.com/tbxark/gvim/internal/tui/textsafe"
)

// gitGrep runs git grep in the work tree of the workspace root for the panel's Git Grep
// sheet. It passes git its arguments directly, without a shell, so a query with spaces
// and quotes reaches git as it is.
type gitGrep struct {
	// spawnEnv is the active project environment's set-only overlay for the git
	// process; nil applies the inherited environment.
	spawnEnv func() []string
	// oneShot is the workspace authority's one-shot surface: git grep runs through
	// it, under the authority's trust gate and environment.
	oneShot authority.OneShot
}

// gitGrepTimeout bounds one git grep run.
const gitGrepTimeout = 20 * time.Second

// GitGrep searches the tracked files of the work tree that holds req.Root. git grep's
// exit codes are honored: 0 means matches, 1 means none (a successful search), and 2 or
// more is an error. Only the workspace root's work tree is searched; a root outside a
// repository is an error.
func (g gitGrep) GitGrep(req searchpanel.GitRequest) (searchpanel.GitResult, error) {
	var out searchpanel.GitResult
	if req.Query == "" {
		return out, nil
	}
	root, ok := gitstate.FindRoot(req.Root)
	if !ok {
		return out, fmt.Errorf("not a git repository: %s", req.Root)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	argv := gitGrepNullArgv(req)
	var extraEnv []string
	if g.spawnEnv != nil {
		extraEnv = g.spawnEnv()
	}
	text, code, err := runGitGrepOneShot(g.oneShot, root, argv, extraEnv, gitGrepTimeout)
	if err != nil {
		return out, err
	}
	if code > 1 {
		return out, fmt.Errorf("git grep failed (exit %d)", code)
	}
	if code == 1 || text == "" {
		return out, nil
	}
	return parseGitGrepNullOutput(text, limit, utf8.RuneCountInString(textsafe.Clean(req.Query)), func(rel string) string {
		return filepath.Join(root, filepath.FromSlash(rel))
	}), nil
}
