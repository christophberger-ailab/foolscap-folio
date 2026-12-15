package gitrepo

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestValidRemote(t *testing.T) {
	ok := []string{
		"https://github.com/owner/book.git",
		"https://github.com/owner/book",
		"http://example.com/book.git",
		"ssh://git@example.com/owner/book.git",
		"git@github.com:owner/book.git",
	}
	for _, u := range ok {
		if err := ValidRemote(u); err != nil {
			t.Errorf("ValidRemote(%q) = %v, want nil", u, err)
		}
	}
	bad := []string{
		"",
		"-uhttps://github.com/owner/book",
		"--upload-pack=touch /tmp/x",
		"ext::sh -c touch% /tmp/x",
		"file:///etc",
		"/home/user/book",
		"C:\\books\\mine",
		"https://github.com/owner/book name",
		"https://github.com/owner/\nbook",
		"https://",
		"git@github.com:",
		"https://github.com/",
	}
	for _, u := range bad {
		if err := ValidRemote(u); err == nil {
			t.Errorf("ValidRemote(%q) = nil, want an error", u)
		}
	}
}

func TestRepoName(t *testing.T) {
	tests := map[string]string{
		"https://github.com/owner/book.git":   "book",
		"https://github.com/owner/book":       "book",
		"https://github.com/owner/book/":      "book",
		"git@github.com:owner/my-book.git":    "my-book",
		"ssh://git@example.com/a/b/c.git":     "c",
		"https://example.com/owner/..":        "",
		"https://example.com/owner/.git":      "",
		"git@github.com:book.git":             "book",
		"https://github.com/owner/book.git?x": "",
	}
	for in, want := range tests {
		if got := RepoName(in); got != want {
			t.Errorf("RepoName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Clone makes a working tree from a remote, here a local bare repository
// standing in for one.
func TestClone(t *testing.T) {
	seed := testRepo(t)
	bare := filepath.Join(t.TempDir(), "book.git")
	git(t, seed, "clone", "--bare", seed, bare)

	dest := filepath.Join(t.TempDir(), "book")
	if _, err := Clone(bare, dest, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "index.qmd")); err != nil {
		t.Errorf("clone has no index.qmd: %v", err)
	}
	st, err := GetStatus(dest)
	if err != nil {
		t.Fatal(err)
	}
	if st.Upstream != "origin/main" {
		t.Errorf("upstream = %q, want origin/main", st.Upstream)
	}

	// A folder that is already there is not cloned into: git would
	// refuse a non-empty one anyway, and an empty one may be the user's.
	if _, err := Clone(bare, dest, "", ""); err == nil {
		t.Error("cloned into an existing folder")
	}
	if got, err := OriginURL(dest); err != nil || got != bare {
		t.Errorf("OriginURL = %q, %v; want %q", got, err, bare)
	}
}

// A branch named is the one checked out, tracking its remote branch.
func TestCloneBranch(t *testing.T) {
	seed := testRepo(t)
	git(t, seed, "branch", "draft")
	bare := filepath.Join(t.TempDir(), "book.git")
	git(t, seed, "clone", "--bare", seed, bare)

	dest := filepath.Join(t.TempDir(), "book")
	if out, err := Clone(bare, dest, "draft", ""); err != nil {
		t.Fatal(err, out)
	}
	st, err := GetStatus(dest)
	if err != nil {
		t.Fatal(err)
	}
	if st.Branch != "draft" || st.Upstream != "origin/draft" {
		t.Errorf("branch %q tracking %q, want draft tracking origin/draft", st.Branch, st.Upstream)
	}
	if _, err := Clone(bare, filepath.Join(t.TempDir(), "x"), "nope", ""); err == nil {
		t.Error("cloned a branch that is not there")
	}
}

func TestValidBranch(t *testing.T) {
	for b, ok := range map[string]bool{
		"":             true,
		"main":         true,
		"feature/docs": true,
		"v1.2":         true,
		"-x":           false,
		"a b":          false,
		"a\nb":         false,
		"a..b":         false,
		"a~1":          false,
		"refs^":        false,
		"x:y":          false,
		"a?":           false,
		"a[":           false,
		"a\\b":         false,
		"/a":           false,
		"a.lock":       false,
		"a/":           false,
		"@{-1}":        false,
	} {
		if err := ValidBranch(b); (err == nil) != ok {
			t.Errorf("ValidBranch(%q) = %v, want ok=%v", b, err, ok)
		}
	}
}

func TestAuthEnv(t *testing.T) {
	SetGitHubToken("")
	if env := authEnv([]string{"PATH=/bin"}); !slices.Equal(env, []string{"PATH=/bin"}) {
		t.Errorf("no token, env = %v", env)
	}

	SetGitHubToken("tok")
	t.Cleanup(func() { SetGitHubToken("") })
	env := authEnv([]string{"PATH=/bin"})
	header := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:tok"))
	for _, want := range []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.https://github.com/.extraheader", "GIT_CONFIG_VALUE_0=" + header} {
		if !slices.Contains(env, want) {
			t.Errorf("env lacks %q: %v", want, env)
		}
	}

	// Settings the user passes the same way are kept, and the token's
	// entry goes after them.
	env = authEnv([]string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.autocrlf", "GIT_CONFIG_VALUE_0=true"})
	for _, want := range []string{"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=core.autocrlf", "GIT_CONFIG_KEY_1=http.https://github.com/.extraheader"} {
		if !slices.Contains(env, want) {
			t.Errorf("env lacks %q: %v", want, env)
		}
	}
	if slices.Contains(env, "GIT_CONFIG_COUNT=1") {
		t.Errorf("old count kept: %v", env)
	}
}

// A token set for another host goes to that host alone, beside the
// GitHub one; "" takes it back.
func TestAuthEnvPerHost(t *testing.T) {
	SetGitHubToken("gh")
	SetToken("https://dev.azure.com/", "pat")
	t.Cleanup(func() { SetGitHubToken(""); SetToken("https://dev.azure.com/", "") })
	basic := func(t string) string {
		return "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+t))
	}
	env := authEnv(nil)
	want := []string{
		"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=http.https://dev.azure.com/.extraheader", "GIT_CONFIG_VALUE_0=" + basic("pat"),
		"GIT_CONFIG_KEY_1=http.https://github.com/.extraheader", "GIT_CONFIG_VALUE_1=" + basic("gh"),
	}
	if !slices.Equal(env, want) {
		t.Errorf("env = %v\nwant %v", env, want)
	}
	SetToken("https://dev.azure.com/", "")
	if env := authEnv(nil); !slices.Contains(env, "GIT_CONFIG_COUNT=1") || slices.Contains(env, want[1]) {
		t.Errorf("token not taken back: %v", env)
	}
}

// A token is only ever sent over https, to the host the URL names, with
// whatever user the URL carries left out: git matches a header without one
// to every user.
func TestOrigin(t *testing.T) {
	for url, want := range map[string]string{
		"https://dev.azure.com/org/proj/_git/repo":     "https://dev.azure.com/",
		"https://org@dev.azure.com/org/proj/_git/repo": "https://dev.azure.com/",
		"https://u:pw@GitLab.example.com:8443/g/r.git": "https://gitlab.example.com:8443/",
		"http://example.com/r.git":                     "",
		"git@github.com:o/r.git":                       "",
		"ssh://git@example.com/r.git":                  "",
		"https:///r":                                   "",
	} {
		if got := Origin(url); got != want {
			t.Errorf("Origin(%q) = %q, want %q", url, got, want)
		}
	}
}

// What git says when it could not reach a remote, or lost it on the way,
// is told apart from a remote that answered.
func TestNetworkFailed(t *testing.T) {
	for out, want := range map[string]bool{
		"fatal: unable to access 'https://dev.azure.com/o/_git/r/': Recv failure: Connection was reset":                   true,
		"fatal: unable to access 'https://x/r/': Recv failure: Connection reset by peer":                                  true,
		"fatal: unable to access 'https://x/r/': Failed to connect to x port 443 after 21 ms: Couldn't connect to server": true,
		"fatal: unable to access 'https://x/r/': Could not resolve host: x":                                               true,
		"fatal: unable to access 'https://x/r/': Connection timed out after 300000 milliseconds":                          true,
		"fatal: unable to access 'https://x/r/': The requested URL returned error: 401":                                   false,
		"fatal: repository 'https://x/r/' not found":                                                                      false,
		// go-git's words, for a clone made without git.
		`Get "https://x/r/info/refs?service=git-upload-pack": dial tcp: lookup x: no such host`:   true,
		`Get "https://x/r/info/refs?service=git-upload-pack": dial tcp 10.0.0.1:443: i/o timeout`: true,
		"authentication required: unauthorized":                                                   false,
	} {
		if got := NetworkFailed(out); got != want {
			t.Errorf("NetworkFailed(%q) = %v, want %v", out, got, want)
		}
	}
}

// What git says when a remote wants a sign-in it could not give is told
// apart from other failures.
func TestAuthFailed(t *testing.T) {
	for out, want := range map[string]bool{
		"fatal: could not read Username for 'https://dev.azure.com': terminal prompts disabled":                                                                                                                                    true,
		"remote: TF401019: ...\nfatal: Authentication failed for 'https://dev.azure.com/o/p/_git/r/'":                                                                                                                              true,
		"fatal: unable to update url base from redirection:\n  asked for: https://dev.azure.com/o/p/_git/r/info/refs?service=git-upload-pack\n   redirect: https://spsprodweu5.vssps.visualstudio.com/_signin?realm=dev.azure.com": true,
		"fatal: unable to access 'https://x/r/': The requested URL returned error: 401":                                                                                                                                            true,
		"fatal: unable to access 'https://x/r/': The requested URL returned error: 403":                                                                                                                                            true,
		"fatal: repository 'https://x/r/' not found":                                                                                                                                                                               false,
		"fatal: unable to access 'https://x/r/': Could not resolve host: x":                                                                                                                                                        false,
		// go-git's words, for a clone made without git.
		"authentication required: unauthorized": true,
		"authorization failed":                  true,
	} {
		if got := AuthFailed(out); got != want {
			t.Errorf("AuthFailed(%q) = %v, want %v", out, got, want)
		}
	}
}

// The token reaches git in its environment, never on its command line,
// where any process on the machine could read it.
func TestTokenStaysOffTheCommandLine(t *testing.T) {
	if !Available() {
		t.Skip("git not installed")
	}
	SetGitHubToken("s3cret")
	t.Cleanup(func() { SetGitHubToken("") })
	out, err := run(t.TempDir(), "config", "--get", "http.https://github.com/.extraheader")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(strings.TrimSpace(out), "Authorization: Basic ") {
		t.Errorf("git does not see the header: %q", out)
	}
}

// A clone through a proxy keeps it in the clone's own configuration, so
// that pull and push go through it too.
func TestCloneThroughProxy(t *testing.T) {
	seed := testRepo(t)
	dest := filepath.Join(t.TempDir(), "book")
	if out, err := Clone(seed, dest, "", "http://proxy.corp:8080"); err != nil {
		t.Fatal(err, out)
	}
	if got, err := run(dest, "config", "--local", "--get", "http.proxy"); strings.TrimSpace(got) != "http://proxy.corp:8080" {
		t.Errorf("http.proxy = %q, %v; want http://proxy.corp:8080", got, err)
	}
	if _, err := Clone(seed, filepath.Join(t.TempDir(), "x"), "", "http://proxy corp"); err == nil {
		t.Error("cloned through a proxy with a space in it")
	}
}

// ProxyConfigured tells whether git has a proxy for https of its own: in
// its configuration or in the environment.
func TestProxyConfigured(t *testing.T) {
	for _, v := range []string{"https_proxy", "HTTPS_PROXY", "all_proxy", "ALL_PROXY"} {
		t.Setenv(v, "")
	}
	global := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if ProxyConfigured() {
		t.Error("a proxy is configured, with none set")
	}
	t.Setenv("HTTPS_PROXY", "http://p:1")
	if !ProxyConfigured() {
		t.Error("HTTPS_PROXY not seen")
	}
	t.Setenv("HTTPS_PROXY", "")
	os.WriteFile(global, []byte("[http]\n\tproxy = http://p:1\n"), 0o644)
	if !ProxyConfigured() {
		t.Error("http.proxy not seen")
	}
}

// A sign-in that hands out OAuth tokens is sent the way its host takes
// them: Entra ID's as a bearer token, GitLab's as the password of the
// user oauth2.
func TestAuthEnvSchemes(t *testing.T) {
	SetBearerToken("https://dev.azure.com/", "entra")
	SetUserToken("https://gitlab.com/", "oauth2", "gl")
	t.Cleanup(func() { SetToken("https://dev.azure.com/", ""); SetToken("https://gitlab.com/", "") })
	env := authEnv(nil)
	want := []string{
		"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=http.https://dev.azure.com/.extraheader", "GIT_CONFIG_VALUE_0=Authorization: Bearer entra",
		"GIT_CONFIG_KEY_1=http.https://gitlab.com/.extraheader",
		"GIT_CONFIG_VALUE_1=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("oauth2:gl")),
	}
	if !slices.Equal(env, want) {
		t.Errorf("env = %v\nwant %v", env, want)
	}
	// go-git sends the same header.
	req, _ := http.NewRequest(http.MethodGet, "https://dev.azure.com/org/_git/book", nil)
	authFor("https://dev.azure.com/org/_git/book").SetAuth(req)
	if got := req.Header.Get("Authorization"); got != "Bearer entra" {
		t.Errorf("go-git header = %q", got)
	}
	if authFor("https://example.com/x.git") != nil {
		t.Error("auth for a host without a token")
	}
}
