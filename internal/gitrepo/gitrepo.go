// Package gitrepo is the thin layer between folio and the `git` command: the
// working tree's status, the diff of one file in it, and the operations the
// web UI offers on it — stage, unstage, commit, push, sync.
//
// It shells out rather than linking a Git implementation in: the projects
// folio manages are ordinary clones the user also works with from a terminal,
// with their own hooks, credential helpers, signing keys, and config, and
// only the real git honours all of those. Where git is not installed,
// which Available reports, every operation falls back on go-git instead
// (see nogit.go), which does the same without those.
package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Timeout bounds a single git invocation. Status, staging, and committing
// are local and quick; a push talks to a remote and may sit waiting for a
// credential prompt that nobody can answer, because there is no terminal
// attached. The bound is what keeps such a call from occupying the panel
// forever.
var Timeout = 2 * time.Minute

// ErrNoGit is returned when the git command is not installed.
var ErrNoGit = errors.New("git is not installed")

// Available reports whether the git command can be found.
func Available() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

// File is one path the working tree or the index has changed since the
// last commit.
type File struct {
	// Path is the file, relative to the repository root. A rename carries
	// its new path; From then names where it came from.
	Path string
	From string
	// Code is the two-letter porcelain status ("M ", " M", "??", ...) as
	// git writes it, and Description says the same in words.
	Code        string
	Description string
	// Staged says which of the two lists the entry belongs to: what the
	// next commit would contain, or what it would leave behind.
	Staged bool
}

// Status is the working tree as the Git panel shows it.
type Status struct {
	// Branch is the checked-out branch, or "(detached)" when the head is
	// not on one. Upstream is the remote branch it tracks, if any, and
	// Ahead and Behind count the commits between them.
	Branch   string
	Upstream string
	Ahead    int
	Behind   int
	// Staged and Unstaged are the changed files, split by whether the
	// next commit would carry them. A file changed both in the index and
	// in the working tree appears in both.
	Staged   []File
	Unstaged []File
}

// IsRepo reports whether dir is inside a Git working tree.
func IsRepo(dir string) bool {
	if !Available() {
		return isRepoNoGit(dir)
	}
	out, err := run(dir, "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(out) == "true"
}

// Root is the top of the working tree dir is in — the directory the paths
// of a status are relative to, which is not the directory folio was pointed
// at whenever the project sits somewhere inside a larger repository.
func Root(dir string) (string, error) {
	if !Available() {
		return rootNoGit(dir)
	}
	out, err := run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	// Git answers with forward slashes on every platform.
	return filepath.FromSlash(strings.TrimSpace(out)), nil
}

// Dir is the git directory of the repository dir is in, absolute: where
// git keeps the index and HEAD, whose changes say that the status may
// have changed without a file of the working tree being touched.
func Dir(dir string) (string, error) {
	if !Available() {
		return dirNoGit(dir)
	}
	out, err := run(dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	return filepath.FromSlash(strings.TrimSpace(out)), nil
}

// top is Root for the callers that have nowhere to report a failure: a
// directory that is not in a working tree has no top, and the command run
// there will say so better than this could.
//
// Every operation below runs at the top rather than at the project, because
// that is the one directory in which the paths git reports are the paths
// git accepts. Run from a project that is a subdirectory of its repository,
// `git add -- doc/book/index.qmd` looks for doc/book/index.qmd *inside*
// doc/book, finds nothing, and fails.
func top(dir string) string {
	root, err := Root(dir)
	if err != nil {
		return dir
	}
	return root
}

// GetStatus reads the changes since the last commit.
//
// The porcelain v1 format is asked for explicitly and read with NUL
// separators, because that is the one output of git that is documented as
// stable across versions and the only one in which a path containing a
// space, a quote, or a newline still arrives in one piece.
func GetStatus(dir string) (Status, error) {
	if !Available() {
		return statusNoGit(dir)
	}
	out, err := run(top(dir), "status", "--porcelain", "-z", "--branch", "--untracked-files=all")
	if err != nil {
		return Status{}, err
	}
	return parseStatus(out), nil
}

// Changed lists the files under dir changed since the last commit --
// staged, not staged, or untracked -- by their slash-separated paths
// inside dir, sorted and each once. What changed elsewhere in the
// repository is left out.
func Changed(dir string) ([]string, error) {
	root, err := Root(dir)
	if err != nil {
		return nil, err
	}
	st, err := changes(root)
	if err != nil {
		return nil, err
	}
	// Git reports the top with every symlink resolved, so dir has to be
	// seen the same way for the paths to be found inside it; go-git does
	// not, so the top is resolved too.
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	var changed []string
	for _, f := range slices.Concat(st.Staged, st.Unstaged) {
		rel, err := filepath.Rel(dir, filepath.Join(root, filepath.FromSlash(f.Path)))
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		changed = append(changed, filepath.ToSlash(rel))
	}
	slices.Sort(changed)
	return slices.Compact(changed), nil
}

// changes is the status Changed reads, without the branch.
func changes(root string) (Status, error) {
	if !Available() {
		return statusNoGit(root)
	}
	// --no-optional-locks keeps status from refreshing the index, which
	// would otherwise change on every call and read as a change of its own
	// to whoever watches it.
	out, err := run(root, "--no-optional-locks", "status", "--porcelain", "-z", "--untracked-files=all")
	return parseStatus(out), err
}

// parseStatus reads the NUL-separated records of `git status --porcelain
// -z --branch`. The first record is the branch header; every other one is
// "XY <path>", followed by a record of its own with the original path when
// X or Y reports a rename or a copy.
func parseStatus(out string) Status {
	var st Status
	recs := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if rec == "" {
			continue
		}
		if strings.HasPrefix(rec, "## ") {
			st.Branch, st.Upstream, st.Ahead, st.Behind = parseBranch(rec[3:])
			continue
		}
		if len(rec) < 4 { // "XY " plus at least one character of path
			continue
		}
		x, y, path := rec[0], rec[1], rec[3:]
		from := ""
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			if i+1 < len(recs) {
				i++
				from = recs[i]
			}
		}
		// "??" and "!!" are not an index/worktree pair but one state of
		// the whole file: it is not in the index at all, so nothing about
		// it can be staged.
		if x == '?' || x == '!' {
			st.Unstaged = append(st.Unstaged, File{
				Path: path, From: from, Code: rec[:2], Description: describe(x, y), Staged: false,
			})
			continue
		}
		if x != ' ' {
			st.Staged = append(st.Staged, File{
				Path: path, From: from, Code: string([]byte{x, ' '}), Description: describe(x, ' '), Staged: true,
			})
		}
		if y != ' ' {
			st.Unstaged = append(st.Unstaged, File{
				Path: path, From: from, Code: string([]byte{' ', y}), Description: describe(' ', y), Staged: false,
			})
		}
	}
	return st
}

// parseBranch reads the "## <branch>...<upstream> [ahead N, behind M]"
// header. A repository without commits yet says "No commits yet on
// <branch>", and a detached head says "HEAD (no branch)"; both are shown
// as the branch name they name.
func parseBranch(h string) (branch, upstream string, ahead, behind int) {
	if rest, ok := strings.CutPrefix(h, "No commits yet on "); ok {
		h = rest
	}
	if i := strings.Index(h, " ["); i >= 0 {
		track := strings.TrimSuffix(h[i+2:], "]")
		h = h[:i]
		for _, part := range strings.Split(track, ", ") {
			if n, ok := strings.CutPrefix(part, "ahead "); ok {
				ahead, _ = strconv.Atoi(n)
			}
			if n, ok := strings.CutPrefix(part, "behind "); ok {
				behind, _ = strconv.Atoi(n)
			}
		}
	}
	branch, upstream, _ = strings.Cut(h, "...")
	return branch, upstream, ahead, behind
}

// codeWords says what one porcelain status letter means, in the words the
// panel shows on hover.
var codeWords = map[byte]string{
	'M': "modified",
	'T': "type changed",
	'A': "added",
	'D': "deleted",
	'R': "renamed",
	'C': "copied",
	'U': "unmerged",
	'?': "untracked",
	'!': "ignored",
}

// describe turns a status pair into the phrase the panel shows: what
// happened, and where — in the index, which is what a commit would carry,
// or in the working tree, which is what it would leave behind.
func describe(x, y byte) string {
	if x == '?' {
		return "untracked"
	}
	if x == '!' {
		return "ignored"
	}
	if x != ' ' {
		return codeWords[x] + " in the index"
	}
	if word, ok := codeWords[y]; ok {
		return word + " in the working tree"
	}
	return "changed"
}

// Stage adds a path to the index, so the next commit carries it. An empty
// path stages every change in the repository.
func Stage(dir, path string) (string, error) {
	if !Available() {
		return stageNoGit(dir, path)
	}
	dir = top(dir)
	if path == "" {
		return run(dir, "add", "--all", "--", ".")
	}
	return run(dir, "add", "--", path)
}

// Unstage takes a path back out of the index, leaving the file itself as
// it is. An empty path unstages everything.
//
// `restore --staged` needs a commit to restore the index entry from, so a
// repository whose first commit is still to come is unstaged with `rm
// --cached` instead: there is no HEAD to name.
func Unstage(dir, path string) (string, error) {
	if !Available() {
		return unstageNoGit(dir, path)
	}
	dir = top(dir)
	args := []string{"restore", "--staged", "--"}
	if !hasHead(dir) {
		args = []string{"rm", "--cached", "-r", "--"}
	}
	if path == "" {
		path = "."
	}
	return run(dir, append(args, path)...)
}

// hasHead reports whether the repository has a commit yet.
func hasHead(dir string) bool {
	_, err := run(dir, "rev-parse", "--verify", "HEAD")
	return err == nil
}

// Commit records the staged changes under message.
func Commit(dir, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", errors.New("a commit needs a message")
	}
	// A browser sends a textarea's line breaks as CRLF; git keeps them
	// under commit.cleanup=verbatim, so they are made LF here.
	message = strings.ReplaceAll(message, "\r\n", "\n")
	if !Available() {
		return commitNoGit(dir, message)
	}
	return run(top(dir), "commit", "-m", message)
}

// Push sends the current branch to its remote. A branch that tracks
// nothing yet is pushed with its upstream set, which is what the same
// branch's next push then follows.
func Push(dir string) (string, error) {
	if !Available() {
		return pushNoGit(dir)
	}
	dir = top(dir)
	st, err := GetStatus(dir)
	if err == nil && st.Upstream == "" && st.Branch != "" {
		return run(dir, "push", "--set-upstream", "origin", st.Branch)
	}
	return run(dir, "push")
}

// ErrNoUpstream, ErrConflict, and ErrDiverged are the states Sync refuses
// to act in: a branch with no remote branch to sync with, one whose own
// commits and its upstream's change the same lines, and one that has
// diverged where the installed git cannot tell whether they do.
var (
	ErrNoUpstream = errors.New("this branch tracks no remote branch yet; Push sets one up")
	ErrConflict   = errors.New("this branch and its upstream changed the same lines; merge them in a terminal, then sync again")
	ErrDiverged   = errors.New("this branch and its upstream have diverged; merge or rebase them in a terminal, then sync again")
)

// SyncResult is what a sync did: how many commits it brought in and sent
// out, and git's transcript of both.
type SyncResult struct {
	Pulled int
	Pushed int
	Output string
}

// Sync brings the branch level with its upstream: it fetches, takes in
// what arrived, and pushes what the remote lacks.
//
// A branch that has diverged from its upstream is merged with it, as a
// terminal's `git pull` would — diverging is what happens whenever both
// sides committed, and only rarely means a conflict (#201). The merge is
// worked out without touching the working tree first, so one that would
// stop halfway with conflicts is never started: a panel without a terminal
// is no place to leave a working tree in that state, and Sync reports the
// files instead. Only then does the branch move, by the same fast-forward
// that takes in a branch that has not diverged.
//
// Uncommitted edits are left alone: git carries them across a fast-forward
// that does not touch them, and refuses one that would, which Sync then
// reports with git's own list of the files.
func Sync(dir string) (SyncResult, error) {
	if !Available() {
		return syncNoGit(dir)
	}
	dir = top(dir)
	var res SyncResult
	st, err := GetStatus(dir)
	if err != nil {
		return res, err
	}
	if st.Upstream == "" {
		return res, ErrNoUpstream
	}
	step := func(args ...string) error {
		out, err := run(dir, args...)
		res.Output += out
		return err
	}
	if err := step("fetch"); err != nil {
		return res, err
	}
	if st, err = GetStatus(dir); err != nil {
		return res, err
	}
	if st.Behind > 0 {
		target := "@{upstream}"
		if st.Ahead > 0 {
			if target, err = merge(dir, st.Upstream); err != nil {
				return res, err
			}
		}
		if err := step("merge", "--ff-only", target); err != nil {
			return res, err
		}
		res.Pulled = st.Behind
	}
	if st.Ahead > 0 {
		if err := step("push"); err != nil {
			return res, err
		}
		res.Pushed = st.Ahead
	}
	return res, nil
}

// merge commits the merge of HEAD and its upstream without checking it
// out, and returns the commit, which HEAD can then fast-forward to. A
// merge with conflicts is not committed; ErrConflict names its files.
func merge(dir, upstream string) (string, error) {
	// Exit status 1 is merge-tree's "there are conflicts"; the output
	// says so too, by listing the files after the tree.
	out, err := runAllowing(dir, 1, "merge-tree", "--write-tree", "--name-only", "HEAD", "@{upstream}")
	if err != nil {
		// A git older than 2.38 has no --write-tree.
		return "", ErrDiverged
	}
	tree, rest, _ := strings.Cut(out, "\n")
	files, _, _ := strings.Cut(rest, "\n\n")
	if files = strings.TrimSpace(files); files != "" {
		names := strings.Split(files, "\n")
		slices.Sort(names)
		return "", fmt.Errorf("%w (%s)", ErrConflict, strings.Join(slices.Compact(names), ", "))
	}
	msg := fmt.Sprintf("Merge remote-tracking branch '%s'", upstream)
	out, err = run(dir, "commit-tree", strings.TrimSpace(tree), "-p", "HEAD", "-p", "@{upstream}", "-m", msg)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Diff is the change to one path, as `git diff` writes it.
//
// staged asks for the diff between HEAD and the index — what the next
// commit would carry — rather than the one between the index and the
// working tree. An untracked file is in neither, so it is diffed against
// an empty file instead, which is what makes a file the panel lists as new
// show its content rather than nothing at all.
//
// The external diff drivers and textconv filters a repository may
// configure are turned off: they are meant for a terminal, may open a
// program of their own, and what the panel colours are the lines git
// itself produces.
func Diff(dir, path string, staged bool) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("no file named")
	}
	if !Available() {
		return diffNoGit(dir, path, staged)
	}
	dir = top(dir)
	args := []string{"diff", "--no-ext-diff", "--no-color", "--find-renames"}
	switch {
	case staged:
		args = append(args, "--cached")
	case !tracked(dir, path):
		// --no-index reports "they differ" as exit status 1, which here
		// is the answer rather than a failure.
		return runAllowing(dir, 1, "diff", "--no-ext-diff", "--no-color", "--no-index", "--", devNull, path)
	}
	return run(dir, append(args, "--", path)...)
}

// devNull is the empty file git compares an untracked one against. Git
// spells it this way on every platform, Windows included: the name is
// recognised by git itself, not handed to the operating system.
const devNull = "/dev/null"

// tracked reports whether the index knows the path. A file staged for the
// first commit it appears in counts: the index is where a diff against
// HEAD finds it.
func tracked(dir, path string) bool {
	_, err := run(dir, "ls-files", "--error-unmatch", "--", path)
	return err == nil
}

// run executes git in dir and returns its combined output. Git says what
// went wrong on stderr, and that text is the whole point of showing the
// output in the panel, so failures carry it rather than just the exit
// status.
func run(dir string, args ...string) (string, error) {
	return runAllowing(dir, 0, args...)
}

// runAllowing is run with one non-zero exit status treated as success:
// `git diff --no-index` says "the two differ" by exiting 1, and there that
// is the answer, not a failure. An ok of 0 allows nothing.
func runAllowing(dir string, ok int, args ...string) (string, error) {
	return runFor(Timeout, dir, ok, args...)
}

// repoVars are the variables with which git is told which repository to
// use instead of finding it from the directory it runs in — the ones `git
// rev-parse --local-env-vars` lists, less the config ones authEnv extends.
var repoVars = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_INDEX_FILE",
	"GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_GRAFT_FILE", "GIT_SHALLOW_FILE", "GIT_NO_REPLACE_OBJECTS",
	"GIT_REPLACE_REF_BASE", "GIT_PREFIX", "GIT_INTERNAL_SUPER_PREFIX",
}

// gitEnv is folio's environment as a git run in dir sees it. A repository
// named by the environment folio was started in would pin every command to
// it, whichever project is open, so those variables go; and PWD names dir,
// which Go only sees to on POSIX. Names are matched without regard to case,
// as Windows does.
func gitEnv(dir string) []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !strings.EqualFold(name, "PWD") && !slices.ContainsFunc(repoVars, func(v string) bool { return strings.EqualFold(v, name) }) {
			out = append(out, kv)
		}
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return append(out, "PWD="+dir)
}

// runFor is runAllowing with a timeout of its own, for a clone.
func runFor(timeout time.Duration, dir string, ok int, args ...string) (string, error) {
	if !Available() {
		return "", ErrNoGit
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// No terminal is attached, so a prompt for a password or a passphrase
	// would hang until the timeout. Refusing to ask turns that into an
	// error message the user can act on.
	cmd.Env = authEnv(append(gitEnv(dir), "GIT_TERMINAL_PROMPT=0"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return string(out), fmt.Errorf("git %s timed out after %s", args[0], timeout)
		}
		var exit *exec.ExitError
		if ok != 0 && errors.As(err, &exit) && exit.ExitCode() == ok {
			return string(out), nil
		}
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return string(out), errors.New(msg)
		}
		return string(out), err
	}
	return string(out), nil
}
