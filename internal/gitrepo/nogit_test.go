package gitrepo

import (
	"encoding/base64"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
