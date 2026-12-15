package gitrepo

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

// httpsRemote serves a bare copy of a test repository over https, as git's
// own http-backend does, to the GitHub sign-in's way of authenticating
// with token alone: anything else is a 401. It returns the URL to clone.
func httpsRemote(t *testing.T, token string) string {
	t.Helper()
	seed := testRepo(t)
	git(t, seed, "branch", "draft")
	root := t.TempDir()
	git(t, seed, "clone", "--bare", seed, filepath.Join(root, "book.git"))
	// http-backend takes pushes only from a signed-in user, or where the
	// repository says anybody may push; the token check stands in for the
	// sign-in.
	git(t, filepath.Join(root, "book.git"), "config", "http.receivepack", "true")
	bin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	backend := &cgi.Handler{
		Path: bin,
		Args: []string{"http-backend"},
		Env:  []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"},
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token))
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != want {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	client.InstallProtocol("https", githttp.NewClient(ts.Client()))
	t.Cleanup(func() { client.InstallProtocol("https", githttp.DefaultClient) })
	return ts.URL + "/book.git"
}

// noGit hides the git command from the rest of the test.
func noGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if Available() {
		t.Fatal("git still found")
	}
}

// Without git installed, a clone is still made, with the token for its
// host, and is a working tree of the branch asked for, tracking origin.
func TestCloneWithoutGit(t *testing.T) {
	url := httpsRemote(t, "s3cret")
	SetToken(Origin(url), "s3cret")
	t.Cleanup(func() { SetToken(Origin(url), "") })
	noGit(t)

	dest := filepath.Join(t.TempDir(), "book")
	if out, err := Clone(url, dest, "draft", ""); err != nil {
		t.Fatal(err, out)
	}
	if _, err := os.Stat(filepath.Join(dest, "index.qmd")); err != nil {
		t.Errorf("clone has no index.qmd: %v", err)
	}
	if got, err := OriginURL(dest); err != nil || got != url {
		t.Errorf("OriginURL = %q, %v; want %q", got, err, url)
	}
	if got, err := Root(dest); err != nil || got != dest {
		t.Errorf("Root = %q, %v; want %q", got, err, dest)
	}
	if _, err := Root(t.TempDir()); err == nil {
		t.Error("Root of a folder outside any repository")
	}
	cfg, err := os.ReadFile(filepath.Join(dest, ".git", "config"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`[branch "draft"]`, "merge = refs/heads/draft"} {
		if !strings.Contains(string(cfg), want) {
			t.Errorf("clone's config lacks %q:\n%s", want, cfg)
		}
	}
	if strings.Contains(string(cfg), "s3cret") {
		t.Errorf("token kept in the clone's config:\n%s", cfg)
	}
}

// A clone the host refuses says so in the words the sign-in hints look
// for, and leaves no folder behind to be refused next time.
func TestCloneWithoutGitRefused(t *testing.T) {
	url := httpsRemote(t, "s3cret")
	noGit(t)
	dest := filepath.Join(t.TempDir(), "book")
	out, err := Clone(url, dest, "", "")
	if err == nil {
		t.Fatal("cloned without a token")
	}
	if !AuthFailed(out) {
		t.Errorf("AuthFailed(%q) = false", out)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("a failed clone left its folder behind")
	}
}

// Without git, IsRepo and Dir find the repository a project sits in, as
// git does: looking upwards from the project.
func TestIsRepoAndDirWithoutGit(t *testing.T) {
	root, proj := subdirRepo(t)
	noGit(t)
	if !IsRepo(proj) {
		t.Error("IsRepo = false for a project inside a repository")
	}
	if IsRepo(t.TempDir()) {
		t.Error("IsRepo = true for a plain directory")
	}
	got, err := Dir(proj)
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(root, ".git") {
		t.Errorf("Dir = %q, want %q", got, filepath.Join(root, ".git"))
	}
	if _, err := Dir(t.TempDir()); err == nil {
		t.Error("Dir of a folder outside any repository")
	}
}

// statusBothWays is the status of dir as git reports it, and as folio
// reads it once git is gone.
func statusBothWays(t *testing.T, dir string) (withGit, without Status) {
	t.Helper()
	withGit = level(t, dir)
	noGit(t)
	return withGit, level(t, dir)
}

// Without git, the status reads as git's own does: the same files in the
// same lists under the same codes.
func TestStatusWithoutGit(t *testing.T) {
	dir := testRepo(t)
	commitFile(t, dir, "gone.qmd", "gone\n")
	commitFile(t, dir, "unstaged-gone.qmd", "gone\n")
	commitFile(t, dir, "both.qmd", "one\n")
	write(t, dir, "index.qmd", "edited\n")
	write(t, dir, "new.qmd", "new\n")
	write(t, dir, "staged.qmd", "staged\n")
	write(t, dir, "both.qmd", "two\n")
	git(t, dir, "add", "staged.qmd", "both.qmd")
	write(t, dir, "both.qmd", "three\n")
	git(t, dir, "rm", "-q", "gone.qmd")
	if err := os.Remove(filepath.Join(dir, "unstaged-gone.qmd")); err != nil {
		t.Fatal(err)
	}
	write(t, dir, ".gitignore", "*.log\n")
	write(t, dir, "build.log", "ignored\n")

	want, got := statusBothWays(t, dir)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("without git:\n%+v\nwith git:\n%+v", got, want)
	}
}

// A branch is ahead of and behind its upstream by the same counts git
// gives, once a fetch has brought the upstream's commits in.
func TestStatusAheadBehindWithoutGit(t *testing.T) {
	mine, theirs := clones(t)
	commitFile(t, theirs, "theirs.qmd", "theirs\n")
	git(t, theirs, "push", "-q")
	commitFile(t, mine, "mine.qmd", "mine\n")
	commitFile(t, mine, "more.qmd", "more\n")
	git(t, mine, "fetch", "-q")

	want, got := statusBothWays(t, mine)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("without git:\n%+v\nwith git:\n%+v", got, want)
	}
	if got.Upstream != "origin/main" || got.Ahead != 2 || got.Behind != 1 {
		t.Errorf("upstream %q, ahead %d, behind %d", got.Upstream, got.Ahead, got.Behind)
	}
}

// A repository with no commit yet is on the branch its HEAD names.
func TestStatusWithoutCommitsWithoutGit(t *testing.T) {
	if !Available() {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "index.qmd", "new\n")

	want, got := statusBothWays(t, dir)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("without git:\n%+v\nwith git:\n%+v", got, want)
	}
}

// Changed reads the same files without git as with it.
func TestChangedWithoutGit(t *testing.T) {
	root, proj := subdirRepo(t)
	write(t, proj, "index.qmd", "---\ntitle: Book\n---\n# Edited\n")
	write(t, proj, "new.qmd", "new\n")
	write(t, root, "index.qmd", "elsewhere\n")
	want, err := Changed(proj)
	if err != nil {
		t.Fatal(err)
	}
	noGit(t)
	got, err := Changed(proj)
	if err != nil || !equal(got, want) {
		t.Errorf("Changed = %v, %v; want %v", got, err, want)
	}
}

// Without git, staging and unstaging move files between the lists — one
// file or all of them, deletions included — and a commit takes what is
// staged, under the author git's configuration names.
func TestStageUnstageCommitWithoutGit(t *testing.T) {
	dir := testRepo(t)
	commitFile(t, dir, "gone.qmd", "gone\n")
	noGit(t)
	write(t, dir, "new.qmd", "new\n")
	write(t, dir, "index.qmd", "edited\n")
	if err := os.Remove(filepath.Join(dir, "gone.qmd")); err != nil {
		t.Fatal(err)
	}

	if _, err := Stage(dir, "new.qmd"); err != nil {
		t.Fatal(err)
	}
	if got := paths(level(t, dir).Staged); !equal(got, []string{"new.qmd"}) {
		t.Errorf("staged = %v, want [new.qmd]", got)
	}
	if _, err := Unstage(dir, "new.qmd"); err != nil {
		t.Fatal(err)
	}
	if got := level(t, dir).Staged; len(got) != 0 {
		t.Errorf("staged after unstaging = %v", paths(got))
	}
	if _, err := Stage(dir, ""); err != nil {
		t.Fatal(err)
	}
	st := level(t, dir)
	if got := paths(st.Staged); !equal(got, []string{"gone.qmd", "index.qmd", "new.qmd"}) || len(st.Unstaged) != 0 {
		t.Errorf("staged = %v, unstaged = %v after staging everything", got, paths(st.Unstaged))
	}
	if _, err := Unstage(dir, ""); err != nil {
		t.Fatal(err)
	}
	if got := level(t, dir).Staged; len(got) != 0 {
		t.Errorf("staged after unstaging everything = %v", paths(got))
	}

	if _, err := Stage(dir, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := Commit(dir, "second\r\n\r\nwith a body"); err != nil {
		t.Fatal(err)
	}
	if st := level(t, dir); len(st.Staged)+len(st.Unstaged) != 0 {
		t.Errorf("tree not clean after commit: %+v", st)
	}
	r, err := gogit.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	head, _ := r.Head()
	c, err := r.CommitObject(head.Hash())
	if err != nil {
		t.Fatal(err)
	}
	if c.Message != "second\n\nwith a body\n" || c.Author.Name != "QM Test" || c.Author.Email != "folio@example.com" {
		t.Errorf("commit by %s <%s>: %q", c.Author.Name, c.Author.Email, c.Message)
	}
	if _, err := Commit(dir, "empty"); err == nil || !strings.Contains(err.Error(), "nothing") {
		t.Errorf("commit with nothing staged: %v", err)
	}
}

// Unstaging works before the first commit too, when there is no HEAD to
// restore the index from.
func TestUnstageWithoutCommitsWithoutGit(t *testing.T) {
	if !Available() {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	noGit(t)
	write(t, dir, "a.qmd", "a\n")
	write(t, dir, "b.qmd", "b\n")
	if _, err := Stage(dir, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := Unstage(dir, "a.qmd"); err != nil {
		t.Fatal(err)
	}
	if got := paths(level(t, dir).Staged); !equal(got, []string{"b.qmd"}) {
		t.Errorf("staged = %v, want [b.qmd]", got)
	}
	if _, err := Unstage(dir, ""); err != nil {
		t.Fatal(err)
	}
	if st := level(t, dir); len(st.Staged) != 0 || len(st.Unstaged) != 2 {
		t.Errorf("after unstaging everything: %+v", st)
	}
}

// hunks is a diff from its first hunk on: the headers above it name
// blobs by hashes git abbreviates and go-git does not. The text after a
// hunk's "@@" goes too: it is the line above the hunk, which go-git
// always repeats there and git only when the line looks like a heading.
func hunks(diff string) string {
	if i := strings.Index(diff, "@@"); i >= 0 {
		diff = diff[i:]
	}
	return hunkTail.ReplaceAllString(diff, "$1")
}

var hunkTail = regexp.MustCompile(`(?m)^(@@ [^@]* @@).*$`)

// Without git, a diff's hunks are git's own: the working tree's change,
// the index's, an untracked file's whole content, and a note for a binary
// file instead of its bytes.
func TestDiffWithoutGit(t *testing.T) {
	dir := testRepo(t)
	long := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n"
	commitFile(t, dir, "long.qmd", long)
	commitFile(t, dir, "image.png", "PNG\x00\x01")
	write(t, dir, "long.qmd", strings.Replace(strings.Replace(long, "2\n", "two\n", 1), "14\n", "", 1))
	write(t, dir, "index.qmd", "staged\n")
	git(t, dir, "add", "index.qmd")
	write(t, dir, "new.qmd", "new\nfile\n")
	write(t, dir, "image.png", "PNG\x00\x02")
	write(t, dir, "plain.qmd", "no newline")

	cases := []struct {
		path   string
		staged bool
	}{
		{"long.qmd", false}, {"long.qmd", true}, {"index.qmd", true}, {"index.qmd", false},
		{"new.qmd", false}, {"plain.qmd", false},
	}
	want := make([]string, len(cases))
	for i, c := range cases {
		out, err := Diff(dir, c.path, c.staged)
		if err != nil {
			t.Fatal(err)
		}
		want[i] = hunks(out)
	}
	noGit(t)
	for i, c := range cases {
		out, err := Diff(dir, c.path, c.staged)
		if err != nil {
			t.Fatalf("Diff(%s, %v): %v", c.path, c.staged, err)
		}
		if got := hunks(out); got != want[i] {
			t.Errorf("Diff(%s, %v) without git:\n%s\nwith git:\n%s", c.path, c.staged, got, want[i])
		}
	}
	out, err := Diff(dir, "image.png", false)
	if err != nil || !strings.Contains(out, "Binary files ") {
		t.Errorf("binary diff = %q, %v", out, err)
	}
	out, err = Diff(dir, "long.qmd", false)
	if err != nil || !strings.HasPrefix(out, "diff --git a/long.qmd b/long.qmd\n") || !strings.Contains(out, "\n--- a/long.qmd\n+++ b/long.qmd\n@@") {
		t.Errorf("diff headers = %q, %v", out, err)
	}
}

// remoteClones are two clones, made without git, of a remote that wants
// a token: one the user works in, and one standing for a collaborator.
func remoteClones(t *testing.T) (url, mine, theirs string) {
	t.Helper()
	url = httpsRemote(t, "s3cret")
	SetToken(Origin(url), "s3cret")
	t.Cleanup(func() { SetToken(Origin(url), "") })
	noGit(t)
	for _, dir := range []*string{&mine, &theirs} {
		*dir = filepath.Join(t.TempDir(), "book")
		if out, err := Clone(url, *dir, "", ""); err != nil {
			t.Fatal(err, out)
		}
		f, err := os.OpenFile(filepath.Join(*dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(f, "[user]\n\tname = QM Test\n\temail = folio@example.com\n")
		f.Close()
	}
	return url, mine, theirs
}

// commitWithoutGit writes a file and commits it, as the panel would.
func commitWithoutGit(t *testing.T, dir, name, content string) {
	t.Helper()
	write(t, dir, name, content)
	if _, err := Stage(dir, name); err != nil {
		t.Fatal(err)
	}
	if _, err := Commit(dir, "edit "+name); err != nil {
		t.Fatal(err)
	}
}

// Without git, Push sends the branch, Sync brings in what the remote has
// and sends what it lacks, and an uncommitted edit to a file the pull
// leaves alone survives it.
func TestPushAndSyncWithoutGit(t *testing.T) {
	_, mine, theirs := remoteClones(t)
	commitWithoutGit(t, theirs, "theirs.qmd", "theirs\n")
	if out, err := Push(theirs); err != nil {
		t.Fatal(err, out)
	}
	if st := level(t, theirs); st.Upstream != "origin/main" || st.Ahead != 0 {
		t.Errorf("after push: upstream %q, ahead %d", st.Upstream, st.Ahead)
	}

	write(t, mine, "index.qmd", "my unsaved edit\n")
	res, err := Sync(mine)
	if err != nil {
		t.Fatalf("Sync: %v\n%s", err, res.Output)
	}
	if res.Pulled != 1 || res.Pushed != 0 {
		t.Errorf("pulled %d, pushed %d; want 1, 0", res.Pulled, res.Pushed)
	}
	if got := read(t, mine, "theirs.qmd"); got != "theirs\n" {
		t.Errorf("pulled file = %q", got)
	}
	if got := read(t, mine, "index.qmd"); got != "my unsaved edit\n" {
		t.Errorf("local edit = %q", got)
	}
	if got := paths(level(t, mine).Unstaged); !equal(got, []string{"index.qmd"}) {
		t.Errorf("unstaged after the pull = %v", got)
	}

	commitWithoutGit(t, mine, "mine.qmd", "mine\n")
	if res, err = Sync(mine); err != nil {
		t.Fatalf("Sync: %v\n%s", err, res.Output)
	}
	if res.Pulled != 0 || res.Pushed != 1 {
		t.Errorf("pulled %d, pushed %d; want 0, 1", res.Pulled, res.Pushed)
	}
	if st := level(t, mine); st.Ahead != 0 || st.Behind != 0 {
		t.Errorf("after sync: ahead %d, behind %d", st.Ahead, st.Behind)
	}
	if res, err = Sync(theirs); err != nil || res.Pulled != 1 {
		t.Fatalf("Sync: %v, pulled %d\n%s", err, res.Pulled, res.Output)
	}
	if got := read(t, theirs, "mine.qmd"); got != "mine\n" {
		t.Errorf("pulled file = %q", got)
	}
}

// Without git, Sync refuses to pull over an uncommitted edit, naming the
// file, and refuses a branch that has diverged from its upstream, which
// only git can merge.
func TestSyncRefusesWithoutGit(t *testing.T) {
	_, mine, theirs := remoteClones(t)
	commitWithoutGit(t, theirs, "index.qmd", "theirs\n")
	if out, err := Push(theirs); err != nil {
		t.Fatal(err, out)
	}
	write(t, mine, "index.qmd", "my unsaved edit\n")
	_, err := Sync(mine)
	if err == nil || !strings.Contains(err.Error(), "index.qmd") {
		t.Fatalf("Sync over an uncommitted edit: %v", err)
	}
	if got := read(t, mine, "index.qmd"); got != "my unsaved edit\n" {
		t.Errorf("local edit = %q", got)
	}

	commitWithoutGit(t, mine, "mine.qmd", "mine\n")
	if _, err := Sync(mine); !errors.Is(err, ErrDiverged) {
		t.Errorf("Sync of a diverged branch: %v", err)
	}
}

// A branch that tracks nothing is pushed with its upstream set, which
// Sync then follows.
func TestPushSetsTheUpstreamWithoutGit(t *testing.T) {
	_, mine, _ := remoteClones(t)
	r, err := gogit.PlainOpen(mine)
	if err != nil {
		t.Fatal(err)
	}
	head, _ := r.Head()
	topic := plumbing.NewBranchReferenceName("topic")
	if err := r.Storer.SetReference(plumbing.NewHashReference(topic, head.Hash())); err != nil {
		t.Fatal(err)
	}
	if err := r.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, topic)); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(mine); !errors.Is(err, ErrNoUpstream) {
		t.Errorf("Sync without an upstream: %v", err)
	}
	commitWithoutGit(t, mine, "topic.qmd", "topic\n")
	if out, err := Push(mine); err != nil {
		t.Fatal(err, out)
	}
	if st := level(t, mine); st.Branch != "topic" || st.Upstream != "origin/topic" || st.Ahead != 0 {
		t.Errorf("after push: %+v", st)
	}
	if _, err := Sync(mine); err != nil {
		t.Errorf("Sync after the push: %v", err)
	}
}

// A push the host refuses says so in the words the sign-in hints look
// for.
func TestPushRefusedWithoutGit(t *testing.T) {
	url, mine, _ := remoteClones(t)
	commitWithoutGit(t, mine, "mine.qmd", "mine\n")
	SetToken(Origin(url), "")
	out, err := Push(mine)
	if err == nil {
		t.Fatal("pushed without a token")
	}
	if !AuthFailed(out + err.Error()) {
		t.Errorf("AuthFailed(%q) = false", out+err.Error())
	}
}

// connectProxy is an https proxy that counts the connections it tunnels.
func connectProxy(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	n := new(atomic.Int32)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT only", http.StatusMethodNotAllowed)
			return
		}
		n.Add(1)
		up, err := net.Dial("tcp", r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			up.Close()
			return
		}
		fmt.Fprint(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
		go func() { io.Copy(up, conn); up.Close() }()
		io.Copy(conn, up)
		conn.Close()
	}))
	t.Cleanup(ts.Close)
	return ts.URL, n
}

// A clone made through a proxy without git keeps the proxy in its
// configuration, as git's does, and goes through it again to sync.
func TestCloneWithoutGitKeepsTheProxy(t *testing.T) {
	url := httpsRemote(t, "s3cret")
	SetToken(Origin(url), "s3cret")
	t.Cleanup(func() { SetToken(Origin(url), "") })
	proxy, used := connectProxy(t)
	noGit(t)
	dest := filepath.Join(t.TempDir(), "book")
	if out, err := Clone(url, dest, "", proxy); err != nil {
		t.Fatal(err, out)
	}
	if used.Load() == 0 {
		t.Error("the clone did not go through the proxy")
	}
	if cfg := read(t, dest, ".git/config"); !strings.Contains(cfg, "proxy = "+proxy) {
		t.Errorf("clone's config lacks the proxy:\n%s", cfg)
	}
	used.Store(0)
	if res, err := Sync(dest); err != nil {
		t.Fatal(err, res.Output)
	}
	if used.Load() == 0 {
		t.Error("the sync did not go through the proxy")
	}
}
