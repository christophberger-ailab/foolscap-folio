package gitrepo

// nogit.go — what folio does with a repository when git is not installed:
// it works on it with go-git, a Git written in Go, so that a user who has
// never installed git can still sign in to a host, load a book from it,
// and commit and share their edits from the Git panel. The clone is an
// ordinary one, which git, once installed, takes over as it is.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	fdiff "github.com/go-git/go-git/v5/plumbing/format/diff"
	"github.com/go-git/go-git/v5/plumbing/format/index"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/go-git/go-git/v5/utils/diff"
	"github.com/sergi/go-diff/diffmatchpatch"
)

// cloneNoGit is Clone without git. Its output is go-git's progress, and
// the reason it failed, so that AuthFailed and NetworkFailed read it as
// they read git's. A clone that fails leaves nothing behind.
func cloneNoGit(url, dest, branch, proxy string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), CloneTimeout)
	defer cancel()
	var out bytes.Buffer
	opts := &gogit.CloneOptions{
		URL:          url,
		Progress:     &out,
		ProxyOptions: transport.ProxyOptions{URL: proxy},
	}
	if a := authFor(url); a != nil {
		opts.Auth = a
	}
	if branch != "" {
		opts.ReferenceName = plumbing.NewBranchReferenceName(branch)
		opts.SingleBranch = false
	}
	r, err := gogit.PlainCloneContext(ctx, dest, false, opts)
	if err == nil && proxy != "" {
		// Kept where git's clone --config keeps it, for the fetches and
		// pushes to come.
		var cfg *config.Config
		if cfg, err = r.Config(); err == nil {
			cfg.Raw.Section("http").SetOption("proxy", proxy)
			err = r.SetConfig(cfg)
		}
	}
	if err != nil {
		os.RemoveAll(dest)
		if ctx.Err() != nil {
			err = fmt.Errorf("the clone timed out after %s", CloneTimeout)
		}
		fmt.Fprintln(&out, err)
	}
	return out.String(), err
}

// authFor is what go-git authenticates with at url: the header authEnv
// hands git for its origin, or nil for none.
func authFor(url string) githttp.AuthMethod {
	tokens.Lock()
	defer tokens.Unlock()
	if h, ok := tokens.m[Origin(url)]; ok {
		return headerAuth(h)
	}
	return nil
}

// headerAuth sends an Authorization header as it stands.
type headerAuth string

func (h headerAuth) SetAuth(r *http.Request) { r.Header.Set("Authorization", string(h)) }
func (h headerAuth) Name() string            { return "http-header-auth" }
func (h headerAuth) String() string          { return "http-header-auth - <redacted>" }

// openNoGit opens the repository dir is in, looking upwards for it as git
// does.
func openNoGit(dir string) (*gogit.Repository, string, error) {
	r, err := gogit.PlainOpenWithOptions(dir, &gogit.PlainOpenOptions{DetectDotGit: true})
	if err != nil {
		return nil, "", fmt.Errorf("%s is not inside a Git working tree", dir)
	}
	wt, err := r.Worktree()
	if err != nil {
		return nil, "", err
	}
	return r, filepath.Clean(wt.Filesystem.Root()), nil
}

// rootNoGit is Root without git.
func rootNoGit(dir string) (string, error) {
	_, root, err := openNoGit(dir)
	return root, err
}

// originNoGit is OriginURL without git.
func originNoGit(dir string) (string, error) {
	r, _, err := openNoGit(dir)
	if err != nil {
		return "", err
	}
	rem, err := r.Remote("origin")
	if err != nil {
		return "", err
	}
	if urls := rem.Config().URLs; len(urls) > 0 {
		return urls[0], nil
	}
	return "", errors.New("the remote origin has no URL")
}

// The rest of this file is the Git panel without git: each function is
// the one of the same name in gitrepo.go, which hands over to it when git
// is missing. They answer as git would, in the same forms, so that the
// panel cannot tell which of the two it talks to.

// isRepoNoGit is IsRepo without git.
func isRepoNoGit(dir string) bool {
	_, _, err := openNoGit(dir)
	return err == nil
}

// dirNoGit is Dir without git.
func dirNoGit(dir string) (string, error) {
	r, _, err := openNoGit(dir)
	if err != nil {
		return "", err
	}
	st, ok := r.Storer.(*filesystem.Storage)
	if !ok {
		return "", fmt.Errorf("the repository of %s keeps no git directory", dir)
	}
	return filepath.Abs(st.Filesystem().Root())
}

// statusNoGit is GetStatus without git. It writes go-git's status out as
// git's porcelain format would have it — tracked files first, untracked
// ones after, each group sorted — and reads that with parseStatus, so
// that both ways to a Status share one reading of it.
func statusNoGit(dir string) (Status, error) {
	r, wt, err := worktree(dir)
	if err != nil {
		return Status{}, err
	}
	fst, err := wt.Status()
	if err != nil {
		return Status{}, err
	}
	head, err := branchHeader(r)
	if err != nil {
		return Status{}, err
	}
	var b strings.Builder
	b.WriteString("## " + head + "\x00")
	untracked := func(name string) bool { return fst[name].Staging == gogit.Untracked }
	names := slices.SortedFunc(maps.Keys(fst), func(a, b string) int {
		if untracked(a) != untracked(b) {
			if untracked(a) {
				return 1
			}
			return -1
		}
		return strings.Compare(a, b)
	})
	for _, name := range names {
		f := fst[name]
		if f.Staging == gogit.Unmodified && f.Worktree == gogit.Unmodified {
			continue
		}
		fmt.Fprintf(&b, "%c%c %s\x00", f.Staging, f.Worktree, name)
		if f.Staging == gogit.Renamed || f.Staging == gogit.Copied || f.Worktree == gogit.Renamed || f.Worktree == gogit.Copied {
			b.WriteString(f.Extra + "\x00")
		}
	}
	return parseStatus(b.String()), nil
}

// branchHeader is the "## " line of git's porcelain status, without the
// "## ": the branch, its upstream, and how far apart the two are.
func branchHeader(r *gogit.Repository) (string, error) {
	head, err := r.Storer.Reference(plumbing.HEAD)
	if err != nil || head.Type() != plumbing.SymbolicReference {
		return "HEAD (no branch)", nil
	}
	branch := head.Target().Short()
	local, err := r.Reference(head.Target(), true)
	if err != nil {
		return "No commits yet on " + branch, nil
	}
	name, err := upstream(r, branch)
	if err != nil || name == "" {
		return branch, err
	}
	h := branch + "..." + name.Short()
	up, err := r.Reference(name, true)
	if err != nil {
		// Configured, but never fetched or gone from the remote.
		return h + " [gone]", nil
	}
	ahead, behind, err := apart(r, local.Hash(), up.Hash())
	if err != nil {
		return "", err
	}
	var track []string
	if ahead > 0 {
		track = append(track, "ahead "+strconv.Itoa(ahead))
	}
	if behind > 0 {
		track = append(track, "behind "+strconv.Itoa(behind))
	}
	if len(track) > 0 {
		h += " [" + strings.Join(track, ", ") + "]"
	}
	return h, nil
}

// upstream names the remote-tracking branch branch follows, "" for none.
func upstream(r *gogit.Repository, branch string) (plumbing.ReferenceName, error) {
	cfg, err := r.Config()
	if err != nil {
		return "", err
	}
	b := cfg.Branches[branch]
	if b == nil || b.Remote == "" || b.Merge == "" {
		return "", nil
	}
	return plumbing.NewRemoteReferenceName(b.Remote, b.Merge.Short()), nil
}

// apart counts the commits of a that b lacks, and those of b that a lacks.
func apart(r *gogit.Repository, a, b plumbing.Hash) (ahead, behind int, err error) {
	ofA, err := ancestry(r, a)
	if err != nil {
		return 0, 0, err
	}
	ofB, err := ancestry(r, b)
	if err != nil {
		return 0, 0, err
	}
	for h := range ofA {
		if !ofB[h] {
			ahead++
		}
	}
	for h := range ofB {
		if !ofA[h] {
			behind++
		}
	}
	return ahead, behind, nil
}

// ancestry is the commit h and every commit before it.
func ancestry(r *gogit.Repository, h plumbing.Hash) (map[plumbing.Hash]bool, error) {
	seen := map[plumbing.Hash]bool{}
	iter, err := r.Log(&gogit.LogOptions{From: h})
	if err != nil {
		return nil, err
	}
	return seen, iter.ForEach(func(c *object.Commit) error {
		seen[c.Hash] = true
		return nil
	})
}

// worktree opens the working tree dir is in.
func worktree(dir string) (*gogit.Repository, *gogit.Worktree, error) {
	r, _, err := openNoGit(dir)
	if err != nil {
		return nil, nil, err
	}
	wt, err := r.Worktree()
	return r, wt, err
}

// stageNoGit is Stage without git.
func stageNoGit(dir, path string) (string, error) {
	_, wt, err := worktree(dir)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", wt.AddWithOptions(&gogit.AddOptions{All: true})
	}
	_, err = wt.Add(path)
	return "", err
}

// unstageNoGit is Unstage without git. Before the first commit there is
// no HEAD to reset the index to, and unstaging is dropping the entries.
func unstageNoGit(dir, path string) (string, error) {
	r, wt, err := worktree(dir)
	if err != nil {
		return "", err
	}
	head, err := r.Head()
	if err != nil {
		idx, err := r.Storer.Index()
		if err != nil {
			return "", err
		}
		idx.Entries = slices.DeleteFunc(idx.Entries, func(e *index.Entry) bool {
			return path == "" || e.Name == path || strings.HasPrefix(e.Name, path+"/")
		})
		return "", r.Storer.SetIndex(idx)
	}
	opts := &gogit.ResetOptions{Commit: head.Hash(), Mode: gogit.MixedReset}
	if path != "" {
		opts.Files = []string{path}
	}
	return "", wt.Reset(opts)
}

// commitNoGit is Commit without git, by the author git's configuration
// names. The message is cleaned up as git does by default: trailing
// space goes, and one line break ends it.
func commitNoGit(dir, message string) (string, error) {
	r, wt, err := worktree(dir)
	if err != nil {
		return "", err
	}
	h, err := wt.Commit(strings.TrimRightFunc(message, unicode.IsSpace)+"\n", &gogit.CommitOptions{})
	switch {
	case errors.Is(err, gogit.ErrEmptyCommit):
		return "", errors.New("nothing to commit: stage a change first")
	case errors.Is(err, gogit.ErrMissingAuthor):
		return "", errors.New("no author to commit as: set user.name and user.email in your Git configuration")
	case err != nil:
		return "", err
	}
	branch, _ := branchHeader(r)
	branch, _, _ = strings.Cut(branch, "...")
	subject, _, _ := strings.Cut(message, "\n")
	return fmt.Sprintf("[%s %s] %s\n", branch, h.String()[:7], strings.TrimSpace(subject)), nil
}

// remoteOpts is what a fetch or a push to a remote goes with: the token
// for its URL, and the proxy the clone's configuration keeps, if any.
// A proxy from the environment needs nothing: go-git goes through it as
// git does.
func remoteOpts(r *gogit.Repository, remote string) (auth githttp.AuthMethod, proxy transport.ProxyOptions, err error) {
	cfg, err := r.Config()
	if err != nil {
		return nil, proxy, err
	}
	rc := cfg.Remotes[remote]
	if rc == nil || len(rc.URLs) == 0 {
		return nil, proxy, fmt.Errorf("there is no remote %q to talk to", remote)
	}
	proxy.URL = cfg.Raw.Section("http").Option("proxy")
	return authFor(rc.URLs[0]), proxy, nil
}

// talk runs a fetch or a push under Timeout, and returns go-git's
// transcript of it, ending with the reason it failed, so that AuthFailed
// and NetworkFailed read it as they read git's. Being up to date already
// is not a failure.
func talk(op func(ctx context.Context, progress io.Writer) error) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var out bytes.Buffer
	err := op(ctx, &out)
	switch {
	case errors.Is(err, gogit.NoErrAlreadyUpToDate):
		return out.String(), nil
	case err != nil && ctx.Err() != nil:
		err = fmt.Errorf("talking to the remote timed out after %s", Timeout)
	}
	if err != nil {
		fmt.Fprintln(&out, err)
	}
	return out.String(), err
}

// pushNoGit is Push without git. A branch that tracks nothing yet goes to
// a branch of its name on origin, which it then tracks.
func pushNoGit(dir string) (string, error) {
	r, _, err := openNoGit(dir)
	if err != nil {
		return "", err
	}
	head, err := r.Storer.Reference(plumbing.HEAD)
	if err != nil || head.Type() != plumbing.SymbolicReference {
		return "", errors.New("HEAD is not on a branch, so there is nothing to push")
	}
	local := head.Target()
	cfg, err := r.Config()
	if err != nil {
		return "", err
	}
	b := cfg.Branches[local.Short()]
	tracks := b != nil && b.Remote != "" && b.Merge != ""
	if !tracks {
		b = &config.Branch{Name: local.Short(), Remote: "origin", Merge: local}
	}
	auth, proxy, err := remoteOpts(r, b.Remote)
	if err != nil {
		return "", err
	}
	out, err := talk(func(ctx context.Context, progress io.Writer) error {
		return r.PushContext(ctx, &gogit.PushOptions{
			RemoteName:   b.Remote,
			RefSpecs:     []config.RefSpec{config.RefSpec(local + ":" + b.Merge)},
			Auth:         auth,
			ProxyOptions: proxy,
			Progress:     progress,
		})
	})
	if err != nil || tracks {
		return out, err
	}
	cfg.Branches[b.Name] = b
	return out, r.SetConfig(cfg)
}

// syncNoGit is Sync without git. It fetches, fast-forwards over what
// arrived, and pushes what the remote lacks. A branch that has diverged
// is refused with ErrDiverged: merging is what the git command is for.
func syncNoGit(dir string) (SyncResult, error) {
	var res SyncResult
	r, wt, err := worktree(dir)
	if err != nil {
		return res, err
	}
	st, err := statusNoGit(dir)
	if err != nil {
		return res, err
	}
	cfg, err := r.Config()
	if err != nil {
		return res, err
	}
	b := cfg.Branches[st.Branch]
	if b == nil || b.Remote == "" || b.Merge == "" {
		return res, ErrNoUpstream
	}
	auth, proxy, err := remoteOpts(r, b.Remote)
	if err != nil {
		return res, err
	}
	res.Output, err = talk(func(ctx context.Context, progress io.Writer) error {
		return r.FetchContext(ctx, &gogit.FetchOptions{
			RemoteName: b.Remote, Auth: auth, ProxyOptions: proxy, Progress: progress,
		})
	})
	if err != nil {
		return res, err
	}
	if st, err = statusNoGit(dir); err != nil {
		return res, err
	}
	if st.Behind > 0 && st.Ahead > 0 {
		return res, ErrDiverged
	}
	if st.Behind > 0 {
		if err := fastForward(r, wt, st.Branch); err != nil {
			return res, err
		}
		res.Pulled = st.Behind
	}
	if st.Ahead > 0 {
		out, err := pushNoGit(dir)
		res.Output += out
		if err != nil {
			return res, err
		}
		res.Pushed = st.Ahead
	}
	return res, nil
}

// fastForward moves branch, which is checked out, up to its upstream, and
// the files the commits in between change with it. Any other file is left
// as it is, edited or not; one of those files that has uncommitted changes
// stops it before anything moves, as git stops.
func fastForward(r *gogit.Repository, wt *gogit.Worktree, branch string) error {
	head, err := r.Head()
	if err != nil {
		return err
	}
	name, err := upstream(r, branch)
	if err != nil {
		return err
	}
	up, err := r.Reference(name, true)
	if err != nil {
		return err
	}
	changes, err := treeChanges(r, head.Hash(), up.Hash())
	if err != nil {
		return err
	}
	fst, err := wt.Status()
	if err != nil {
		return err
	}
	var dirty []string
	for _, name := range changes {
		if f, ok := fst[name]; ok && (f.Staging != gogit.Unmodified || f.Worktree != gogit.Unmodified) {
			dirty = append(dirty, name)
		}
	}
	if len(dirty) > 0 {
		return fmt.Errorf("your uncommitted changes to %s would be overwritten by the sync; commit or undo them, then sync again",
			strings.Join(dirty, ", "))
	}
	// A hard reset of no files at all would be one of every file.
	opts := &gogit.ResetOptions{Commit: up.Hash(), Mode: gogit.HardReset, Files: changes}
	if len(changes) == 0 {
		opts.Mode = gogit.SoftReset
	}
	return wt.Reset(opts)
}

// treeChanges lists, sorted, the paths that differ between the trees of
// the commits from and to.
func treeChanges(r *gogit.Repository, from, to plumbing.Hash) ([]string, error) {
	var trees [2]*object.Tree
	for i, h := range []plumbing.Hash{from, to} {
		c, err := r.CommitObject(h)
		if err != nil {
			return nil, err
		}
		if trees[i], err = c.Tree(); err != nil {
			return nil, err
		}
	}
	changes, err := object.DiffTree(trees[0], trees[1])
	if err != nil {
		return nil, err
	}
	var names []string
	for _, ch := range changes {
		for _, n := range []string{ch.From.Name, ch.To.Name} {
			if n != "" {
				names = append(names, n)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// diffNoGit is Diff without git: HEAD against the index for staged, else
// the index against the working tree, or nothing against the working
// tree for a file the index does not know.
func diffNoGit(dir, path string, staged bool) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(path)) {
		return "", fmt.Errorf("%q is not a path inside the repository", path)
	}
	r, root, err := openNoGit(dir)
	if err != nil {
		return "", err
	}
	idx, err := r.Storer.Index()
	if err != nil {
		return "", err
	}
	var p filePatch
	entry, err := idx.Entry(path)
	switch {
	case staged:
		if p.from, err = headFile(r, path); err != nil {
			return "", err
		}
		if entry != nil {
			p.to, err = blobFile(r, path, entry.Mode, entry.Hash)
		}
	case entry != nil:
		if p.from, err = blobFile(r, path, entry.Mode, entry.Hash); err != nil {
			return "", err
		}
		p.to, err = diskFile(root, path)
	default:
		p.to, err = diskFile(root, path)
	}
	if err != nil {
		return "", err
	}
	if p.from == nil && p.to == nil || p.from != nil && p.to != nil && *p.from == *p.to {
		return "", nil
	}
	var out strings.Builder
	err = fdiff.NewUnifiedEncoder(&out, fdiff.DefaultContextLines).Encode(p)
	return out.String(), err
}

// headFile is path as the last commit has it, nil where it has none.
func headFile(r *gogit.Repository, path string) (*diffFile, error) {
	head, err := r.Head()
	if err != nil {
		return nil, nil
	}
	c, err := r.CommitObject(head.Hash())
	if err != nil {
		return nil, err
	}
	tree, err := c.Tree()
	if err != nil {
		return nil, err
	}
	e, err := tree.FindEntry(path)
	if err != nil {
		return nil, nil
	}
	return blobFile(r, path, e.Mode, e.Hash)
}

// blobFile is path as the object store keeps it under h.
func blobFile(r *gogit.Repository, path string, mode filemode.FileMode, h plumbing.Hash) (*diffFile, error) {
	b, err := r.BlobObject(h)
	if err != nil {
		return nil, err
	}
	rd, err := b.Reader()
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	content, err := io.ReadAll(rd)
	return &diffFile{path: path, mode: mode, hash: h, content: string(content)}, err
}

// diskFile is path as the working tree has it, nil where it has none. A
// symbolic link is its target, as git stores it. The file is read through
// an os.Root, so that a link to a folder elsewhere cannot lead outside
// the working tree.
func diskFile(top, path string) (*diffFile, error) {
	root, err := os.OpenRoot(top)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := filepath.FromSlash(path)
	fi, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	mode, err := filemode.NewFromOSFileMode(fi.Mode())
	if err != nil {
		return nil, err
	}
	var content []byte
	if fi.Mode()&os.ModeSymlink != 0 {
		var target string
		target, err = root.Readlink(name)
		content = []byte(target)
	} else {
		content, err = root.ReadFile(name)
	}
	h := plumbing.ComputeHash(plumbing.BlobObject, content)
	return &diffFile{path: path, mode: mode, hash: h, content: string(content)}, err
}

// diffFile is one side of a diff, as go-git's unified encoder takes it.
type diffFile struct {
	path    string
	mode    filemode.FileMode
	hash    plumbing.Hash
	content string
}

func (f *diffFile) Hash() plumbing.Hash     { return f.hash }
func (f *diffFile) Mode() filemode.FileMode { return f.mode }
func (f *diffFile) Path() string            { return f.path }

// binary says whether git would call the content binary: it has a NUL
// byte in its first 8000.
func (f *diffFile) binary() bool {
	return f != nil && strings.IndexByte(f.content[:min(len(f.content), 8000)], 0) >= 0
}

// text is the content, "" for a side that is not there.
func (f *diffFile) text() string {
	if f == nil {
		return ""
	}
	return f.content
}

// filePatch is the change from one side of a diff to the other, as a
// whole patch of one file, which is what Diff writes.
type filePatch struct{ from, to *diffFile }

func (p filePatch) FilePatches() []fdiff.FilePatch { return []fdiff.FilePatch{p} }
func (p filePatch) Message() string                { return "" }
func (p filePatch) IsBinary() bool                 { return p.from.binary() || p.to.binary() }

// Files returns the two sides, with a side that is not there as a nil
// interface rather than a nil *diffFile, which the encoder would take for
// a file.
func (p filePatch) Files() (from, to fdiff.File) {
	if p.from != nil {
		from = p.from
	}
	if p.to != nil {
		to = p.to
	}
	return from, to
}

func (p filePatch) Chunks() []fdiff.Chunk {
	if p.IsBinary() {
		return nil
	}
	var chunks []fdiff.Chunk
	for _, d := range diff.Do(p.from.text(), p.to.text()) {
		op := fdiff.Equal
		switch d.Type {
		case diffmatchpatch.DiffInsert:
			op = fdiff.Add
		case diffmatchpatch.DiffDelete:
			op = fdiff.Delete
		}
		chunks = append(chunks, chunk{d.Text, op})
	}
	return chunks
}

// chunk is a run of lines a diff keeps, adds, or deletes.
type chunk struct {
	content string
	op      fdiff.Operation
}

func (c chunk) Content() string       { return c.content }
func (c chunk) Type() fdiff.Operation { return c.op }
