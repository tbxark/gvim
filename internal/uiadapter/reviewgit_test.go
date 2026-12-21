package uiadapter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tbxark/gvim/authority"
	"github.com/tbxark/gvim/authority/authoritytest"
	"github.com/tbxark/gvim/internal/tui/reviewdiff"
	"github.com/tbxark/gvim/plugin/hostos"
)

// localReviewGit is the Review Diff port over a local slot: git runs as a child process
// and files are read from disk, as the local authority does in the editor.
func localReviewGit() ReviewGit {
	slot := authoritytest.New()
	slot.OneShotter = execGit{}
	slot.FileSystem = diskFiles{}
	return ReviewGit{Slot: slot}
}

// execGit runs the command directly with the options' cwd, environment and output cap.
type execGit struct{}

func (execGit) Run(ctx context.Context, argv []string, o hostos.ProcOptions) (hostos.ProcResult, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = o.Cwd
	cmd.Env = os.Environ()
	for k, v := range o.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	res := hostos.ProcResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if o.MaxOutput > 0 && len(res.Stdout) > o.MaxOutput {
		res.Stdout, res.Truncated = res.Stdout[:o.MaxOutput], true
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		res.Code = ee.ExitCode()
		return res, nil
	}
	return res, err
}

// diskFiles reads files from the local disk.
type diskFiles struct{ authority.UnsupportedFiles }

func (diskFiles) ReadFile(_ context.Context, p string, limit int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit))
}

func TestReviewGitComparesIndexAndWorkingTree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	dir := t.TempDir()
	g := localReviewGit()
	runGitTest(t, dir, "init", "-b", "main")
	writeTestFile(t, dir, "both.txt", []byte("base\n"))
	writeTestFile(t, dir, "pic.png", testReviewPNG(t, 2, 3))
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "base")
	writeTestFile(t, dir, "both.txt", []byte("index\n"))
	writeTestFile(t, dir, "pic.png", testReviewPNG(t, 4, 5))
	runGitTest(t, dir, "add", ".")
	writeTestFile(t, dir, "both.txt", []byte("worktree\n"))
	writeTestFile(t, dir, "pic.png", testReviewPNG(t, 6, 7))
	writeTestFile(t, dir, "untracked.png", testReviewPNG(t, 1, 1))

	for _, tc := range []struct {
		scope    reviewdiff.Scope
		paths    []string
		old, new string
		sizes    [2]image.Point
	}{
		{reviewdiff.ScopeStaged, []string{"both.txt", "pic.png"}, "base", "index", [2]image.Point{image.Pt(2, 3), image.Pt(4, 5)}},
		{reviewdiff.ScopeUnstaged, []string{"both.txt", "pic.png", "untracked.png"}, "index", "worktree", [2]image.Point{image.Pt(4, 5), image.Pt(6, 7)}},
	} {
		t.Run(tc.scope.Label(), func(t *testing.T) {
			res, err := g.Changes(t.Context(), dir, "HEAD", tc.scope)
			if err != nil {
				t.Fatal(err)
			}
			var paths []string
			for _, entry := range res.Files {
				paths = append(paths, entry.Path)
			}
			if !slices.Equal(paths, tc.paths) {
				t.Fatalf("paths = %v, want %v", paths, tc.paths)
			}
			fd, err := g.FileDiff(t.Context(), res.RepoRoot, "HEAD", res.Files[0])
			if err != nil {
				t.Fatal(err)
			}
			if fd.Scope != tc.scope || !slices.Equal(fd.OldLines, []string{tc.old}) || !slices.Equal(fd.NewLines, []string{tc.new}) {
				t.Fatalf("text diff = %+v, want %s → %s", fd, tc.old, tc.new)
			}
			fd, err = g.FileDiff(t.Context(), res.RepoRoot, "HEAD", res.Files[1])
			if err != nil {
				t.Fatal(err)
			}
			if fd.Images == nil {
				t.Fatalf("binary image did not have a preview: %+v", fd)
			}
			for i, side := range fd.Images {
				if side.Pixels == nil || side.Size != tc.sizes[i] {
					t.Fatalf("image side %d = %+v, want %v with pixels", i, side, tc.sizes[i])
				}
			}
			if len(res.Files) == 3 {
				fd, err := g.FileDiff(t.Context(), res.RepoRoot, "HEAD", res.Files[2])
				if err != nil {
					t.Fatal(err)
				}
				if fd.Images == nil || fd.Images[0].Pixels != nil || fd.Images[0].Error != "" || fd.Images[1].Pixels == nil {
					t.Fatalf("untracked image must have an absent old side and a new raster: %+v", fd.Images)
				}
			}
		})
	}
}

func testReviewPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func runGitTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func writeTestFile(t *testing.T, dir, rel string, content []byte) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func TestReviewGitNotRepo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	res, err := localReviewGit().Changes(context.Background(), dir, "HEAD", reviewdiff.ScopeWorkingTree)
	if err != nil {
		t.Fatalf("Changes err = %v, want nil", err)
	}
	if !res.NotRepo {
		t.Fatalf("NotRepo = false, want true")
	}
}

func TestReviewGitChangesDiffAndBaseRef(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGitTest(t, dir, "init", "-b", "main")

	writeTestFile(t, dir, "keep.txt", []byte("one\ntwo\nthree\n"))
	writeTestFile(t, dir, "del.txt", []byte("bye\n"))
	writeTestFile(t, dir, "oldname.txt", []byte("rename me line 1\nrename me line 2\nrename me line 3\nline4\n"))
	runGitTest(t, dir, "add", ".")
	runGitTest(t, dir, "commit", "-m", "initial")

	// Create a feature branch with one commit, then working-tree edits.
	runGitTest(t, dir, "checkout", "-b", "feat")
	writeTestFile(t, dir, "branch_only.txt", []byte("from feat\n"))
	runGitTest(t, dir, "add", "branch_only.txt")
	runGitTest(t, dir, "commit", "-m", "feat commit")

	// Working tree changes: modified (staged+unstaged), deleted, renamed, untracked, binary.
	writeTestFile(t, dir, "keep.txt", []byte("one\nTWO\nthree\nfour\n"))
	runGitTest(t, dir, "add", "keep.txt")
	writeTestFile(t, dir, "keep.txt", []byte("one\nTWO\nthree\nfour\nfive\n"))
	if err := os.Remove(filepath.Join(dir, "del.txt")); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, dir, "mv", "oldname.txt", "newname.txt")
	writeTestFile(t, dir, "newname.txt", []byte("rename me line 1\nrename me line 2\nrename me line 3\nline4 edited\n"))
	writeTestFile(t, dir, "notes.md", []byte("# hello\nworld\n"))
	writeTestFile(t, dir, "blob.bin", []byte{0x00, 0x01, 0x02, 0x03})

	rg := localReviewGit()
	ctx := context.Background()

	// 1. Default vs HEAD: every file appears once in flat list.
	res, err := rg.Changes(ctx, dir, "HEAD", reviewdiff.ScopeWorkingTree)
	if err != nil {
		t.Fatalf("Changes(HEAD): %v", err)
	}
	if res.NotRepo || res.Branch != "feat" {
		t.Fatalf("res = %+v, want NotRepo=false Branch=feat", res)
	}
	byPath := map[string]reviewdiff.FileEntry{}
	for _, f := range res.Files {
		if _, dup := byPath[f.Path]; dup {
			t.Fatalf("duplicate path %q in flat changes list", f.Path)
		}
		byPath[f.Path] = f
	}
	if f, ok := byPath["keep.txt"]; !ok || f.Status != reviewdiff.StatusModified || f.Added != 3 || f.Deleted != 1 {
		t.Fatalf("keep.txt = %+v (%v), want Modified +3 -1", f, ok)
	}
	if f, ok := byPath["del.txt"]; !ok || f.Status != reviewdiff.StatusDeleted {
		t.Fatalf("del.txt = %+v (%v), want Deleted", f, ok)
	}
	if f, ok := byPath["newname.txt"]; !ok || f.Status != reviewdiff.StatusRenamed || f.OldPath != "oldname.txt" {
		t.Fatalf("newname.txt = %+v (%v), want Renamed from oldname.txt", f, ok)
	}
	if f, ok := byPath["notes.md"]; !ok || f.Status != reviewdiff.StatusUntracked || f.Added != 2 {
		t.Fatalf("notes.md = %+v (%v), want Untracked +2", f, ok)
	}
	if f, ok := byPath["blob.bin"]; !ok || !f.Binary {
		t.Fatalf("blob.bin = %+v (%v), want Binary=true", f, ok)
	}

	// 2. Load FileDiff for modified, renamed, untracked, binary.
	fd, err := rg.FileDiff(ctx, res.RepoRoot, "HEAD", byPath["keep.txt"])
	if err != nil {
		t.Fatalf("FileDiff(keep.txt): %v", err)
	}
	if len(fd.Hunks) == 0 || len(fd.OldLines) != 3 || len(fd.NewLines) != 5 {
		t.Fatalf("keep.txt diff = old:%d new:%d hunks:%d", len(fd.OldLines), len(fd.NewLines), len(fd.Hunks))
	}
	rfd, err := rg.FileDiff(ctx, res.RepoRoot, "HEAD", byPath["newname.txt"])
	if err != nil {
		t.Fatalf("FileDiff(newname.txt): %v", err)
	}
	if len(rfd.OldLines) != 4 || len(rfd.NewLines) != 4 || len(rfd.Hunks) != 1 {
		t.Fatalf("rename diff = old:%d new:%d hunks:%d", len(rfd.OldLines), len(rfd.NewLines), len(rfd.Hunks))
	}
	bfd, err := rg.FileDiff(ctx, res.RepoRoot, "HEAD", byPath["blob.bin"])
	if err != nil || !bfd.Binary {
		t.Fatalf("binary diff = %+v, err=%v", bfd, err)
	}

	// 3. Switching base ref to main includes branch_only.txt as well.
	mainRes, err := rg.Changes(ctx, dir, "main", reviewdiff.ScopeWorkingTree)
	if err != nil {
		t.Fatalf("Changes(main): %v", err)
	}
	foundBranchFile := false
	for _, f := range mainRes.Files {
		if f.Path == "branch_only.txt" && f.Status == reviewdiff.StatusAdded {
			foundBranchFile = true
		}
	}
	if !foundBranchFile {
		t.Fatalf("Changes(main) missing branch_only.txt: %+v", mainRes.Files)
	}

	// 4. Refs includes HEAD, main, and feat.
	refs, err := rg.Refs(ctx, dir)
	if err != nil {
		t.Fatalf("Refs: %v", err)
	}
	for _, want := range []string{"HEAD", "main", "feat"} {
		if !slices.Contains(refs, want) {
			t.Errorf("Refs = %v, missing %q", refs, want)
		}
	}
}

// slowReadFS is a remote file system whose ReadFile takes a round trip and records how many
// reads were in flight at once.
type slowReadFS struct {
	authority.UnsupportedFiles
	inFlight, maxFlight atomic.Int64
	reads               atomic.Int64
}

func (f *slowReadFS) ReadFile(_ context.Context, p string, _ int64) ([]byte, error) {
	f.reads.Add(1)
	n := f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	for {
		m := f.maxFlight.Load()
		if n <= m || f.maxFlight.CompareAndSwap(m, n) {
			break
		}
	}
	time.Sleep(10 * time.Millisecond)
	switch {
	case strings.HasSuffix(p, "bin.dat"):
		return []byte("a\x00b"), nil
	case strings.HasSuffix(p, "gone.txt"):
		return nil, errors.New("vanished")
	}
	return []byte("one\ntwo\nthree\n"), nil
}

// TestReviewGitStatsUntrackedFilesConcurrently checks the untracked files of a remote repo
// are read with overlapping calls, and the line count, binary flag and unreadable file keep
// their results and entry order.
func TestReviewGitStatsUntrackedFilesConcurrently(t *testing.T) {
	t.Parallel()
	fs := &slowReadFS{}
	slot := authoritytest.New()
	slot.FileSystem = fs
	var entries []reviewdiff.FileEntry
	for i := range 20 {
		entries = append(entries, reviewdiff.FileEntry{Path: fmt.Sprintf("f%02d.txt", i), Status: reviewdiff.StatusUntracked})
	}
	entries = append(entries,
		reviewdiff.FileEntry{Path: "bin.dat", Status: reviewdiff.StatusUntracked},
		reviewdiff.FileEntry{Path: "gone.txt", Status: reviewdiff.StatusUntracked},
		reviewdiff.FileEntry{Path: "skipped.txt", Status: reviewdiff.StatusUntracked, StatOnly: true},
	)
	ReviewGit{Slot: slot, Remote: true}.statUntracked(context.Background(), "/srv/repo", entries)
	for i, e := range entries[:20] {
		if e.Path != fmt.Sprintf("f%02d.txt", i) || e.Added != 3 || e.Binary || e.StatOnly {
			t.Fatalf("entry %d = %+v, want 3 added lines", i, e)
		}
	}
	if bin := entries[20]; !bin.Binary || bin.Added != 0 {
		t.Fatalf("binary entry = %+v", bin)
	}
	if gone := entries[21]; !gone.StatOnly {
		t.Fatalf("unreadable entry = %+v, want StatOnly", gone)
	}
	if got := fs.reads.Load(); got != 22 {
		t.Fatalf("%d reads, want 22 (the StatOnly entry is not read)", got)
	}
	if got := fs.maxFlight.Load(); got < 2 {
		t.Fatalf("at most %d read in flight at once, want the reads to overlap", got)
	}
}
