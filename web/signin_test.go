package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/christophberger-ailab/foolscap-folio/internal/gitrepo"
)

// oauthError answers a poll the way Entra ID and GitLab do: 400 with the
// error in the body.
func oauthError(w http.ResponseWriter, code string) {
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{"error": code})
}

// bearer is a handler that answers only to the token given.
func bearer(t *testing.T, token string, answer any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(answer)
	}
}

// fakeGitLab stands in for gitlab.com: a device code, "pending" on the
// first poll and a token on the next, the user, and their projects. A
// refresh hands out the token "glat2".
func fakeGitLab(t *testing.T) *atomic.Int32 {
	t.Helper()
	var polls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth/authorize_device", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.FormValue("client_id") != "gid" || !strings.Contains(r.FormValue("scope"), "write_repository") {
			t.Errorf("device code asked for with %v", r.Form)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"device_code": "gdev", "user_code": "GLAB-0001",
			"verification_uri": "https://gitlab.com/oauth/device", "interval": 5, "expires_in": 300,
		})
	})
	mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.FormValue("grant_type") == "refresh_token" {
			if r.FormValue("refresh_token") != "glrt" {
				oauthError(w, "invalid_grant")
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "glat2", "refresh_token": "glrt2", "expires_in": 7200})
			return
		}
		if r.FormValue("device_code") != "gdev" || r.FormValue("client_id") != "gid" {
			t.Errorf("token asked for with %v", r.Form)
		}
		if polls.Add(1) == 1 {
			oauthError(w, "authorization_pending")
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"access_token": "glat", "refresh_token": "glrt", "expires_in": 7200})
	})
	mux.HandleFunc("GET /api/v4/user", bearer(t, "glat", map[string]string{"username": "tanuki"}))
	mux.HandleFunc("GET /api/v4/projects", func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Get("membership") != "true" || q.Get("page") != "1" {
			json.NewEncoder(w).Encode([]any{})
			return
		}
		bearer(t, "glat", []map[string]string{
			{"path_with_namespace": "tanuki/book", "http_url_to_repo": "https://gitlab.com/tanuki/book.git"},
		})(w, r)
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	// git sends the token to gitlab.com, not to the stand-in.
	prevBase, prevOrigin, prevID, prevUnit := gitlab.base, gitlab.origin, gitlab.clientID, pollUnit
	gitlab.base, gitlab.origin, gitlab.clientID, pollUnit = ts.URL, "https://gitlab.com/", "gid", 0
	t.Setenv("FOLIO_GITLAB_CLIENT_ID", "")
	t.Setenv("FOLIO_GITLAB_URL", "")
	t.Cleanup(func() {
		gitlab.base, gitlab.origin, gitlab.clientID, pollUnit = prevBase, prevOrigin, prevID, prevUnit
		gitrepo.SetToken("https://gitlab.com/", "")
	})
	return &polls
}

// fakeMicrosoft stands in for Entra ID and Azure DevOps: the device flow,
// the user's profile, the organizations they belong to, and the
// repositories in them. A refresh hands out the token "ey2".
func fakeMicrosoft(t *testing.T, declined bool) {
	t.Helper()
	var polls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /organizations/oauth2/v2.0/devicecode", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.FormValue("client_id") != "mid" || !strings.Contains(r.FormValue("scope"), "499b84ac-1321-427f-aa17-267ca6975798/.default") ||
			!strings.Contains(r.FormValue("scope"), "offline_access") {
			t.Errorf("device code asked for with %v", r.Form)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"device_code": "mdev", "user_code": "MSFT1234",
			"verification_uri": "https://microsoft.com/devicelogin", "interval": 5, "expires_in": 900,
		})
	})
	mux.HandleFunc("POST /organizations/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.FormValue("grant_type") == "refresh_token" {
			if r.FormValue("refresh_token") != "r1" {
				oauthError(w, "invalid_grant")
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "ey2", "refresh_token": "r2", "expires_in": 3600})
			return
		}
		switch {
		case polls.Add(1) == 1:
			oauthError(w, "authorization_pending")
		case declined:
			oauthError(w, "authorization_declined")
		default:
			json.NewEncoder(w).Encode(map[string]any{"access_token": "ey1", "refresh_token": "r1", "expires_in": 3600})
		}
	})
	mux.HandleFunc("GET /_apis/profile/profiles/me", func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		bearer(t, tok, map[string]string{"id": "m1", "emailAddress": "ada@contoso.com"})(w, r)
	})
	mux.HandleFunc("GET /_apis/accounts", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("memberId") != "m1" {
			t.Errorf("accounts asked for with %v", r.URL.Query())
		}
		bearer(t, "ey1", map[string]any{"value": []map[string]string{{"accountName": "contoso"}}})(w, r)
	})
	mux.HandleFunc("GET /contoso/_apis/git/repositories", bearer(t, "ey1", map[string]any{"value": []map[string]any{
		{"name": "book", "remoteUrl": "https://contoso@dev.azure.com/contoso/Docs/_git/book", "project": map[string]string{"name": "Docs"}},
	}}))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	prevLogin, prevProfile, prevDevOps, prevID, prevUnit := microsoft.base, azureProfiles, azureDevOps, microsoft.clientID, pollUnit
	microsoft.base, azureProfiles, azureDevOps, microsoft.clientID, pollUnit = ts.URL+"/organizations", ts.URL, ts.URL, "mid", 0
	t.Setenv("FOLIO_MICROSOFT_CLIENT_ID", "")
	t.Cleanup(func() {
		microsoft.base, azureProfiles, azureDevOps, microsoft.clientID, pollUnit = prevLogin, prevProfile, prevDevOps, prevID, prevUnit
		gitrepo.SetToken("https://dev.azure.com/", "")
	})
}

// The GitLab sign-in end to end: the code, a pending poll, the sign-in,
// the user's projects offered in the URL field, and the token kept for
// the next start, readable by its owner alone.
func TestGitLabDeviceFlow(t *testing.T) {
	fakeGitLab(t)
	dir := t.TempDir()
	srv, err := newServer(filepath.Join(dir, "settings.cue"))
	if err != nil {
		t.Fatal(err)
	}
	if body := get(t, srv, "/clone").Body.String(); !strings.Contains(body, `hx-post="/gitlab/login"`) {
		t.Fatalf("no GitLab sign-in offered:\n%s", body)
	}
	body := post(t, srv, "/gitlab/login", nil).Body.String()
	for _, want := range []string{"GLAB-0001", "https://gitlab.com/oauth/device", `hx-post="/gitlab/poll"`} {
		if !strings.Contains(body, want) {
			t.Errorf("device step lacks %q:\n%s", want, body)
		}
	}
	if body = post(t, srv, "/gitlab/poll", nil).Body.String(); !strings.Contains(body, `hx-post="/gitlab/poll"`) {
		t.Errorf("pending poll stopped polling:\n%s", body)
	}
	body = post(t, srv, "/gitlab/poll", nil).Body.String()
	for _, want := range []string{"Signed in to GitLab as <strong>tanuki</strong>",
		`<option value="https://gitlab.com/tanuki/book.git">tanuki/book</option>`, `hx-swap-oob="true"`} {
		if !strings.Contains(body, want) {
			t.Errorf("signed-in answer lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "glat") || strings.Contains(body, "glrt") {
		t.Errorf("token shown in the page:\n%s", body)
	}
	fi, err := os.Stat(filepath.Join(dir, "gitlab-token.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("token file mode %v, want owner only", fi.Mode().Perm())
	}
	srv2, err := newServer(filepath.Join(dir, "settings.cue"))
	if err != nil {
		t.Fatal(err)
	}
	form := get(t, srv2, "/clone").Body.String()
	if !strings.Contains(form, "tanuki") || !strings.Contains(form, `list="repos"`) ||
		!strings.Contains(form, `<option value="https://gitlab.com/tanuki/book.git">`) {
		t.Errorf("sign-in or list not kept:\n%s", form)
	}
	if body := post(t, srv2, "/gitlab/logout", nil).Body.String(); strings.Contains(body, "tanuki") {
		t.Errorf("still signed in after sign-out:\n%s", body)
	}
}

// The Microsoft sign-in reaches Azure DevOps: the user's repositories in
// every organization they belong to are offered, by a URL with no user
// in it.
func TestMicrosoftDeviceFlow(t *testing.T) {
	fakeMicrosoft(t, false)
	srv := bareServer(t)
	body := post(t, srv, "/microsoft/login", nil).Body.String()
	for _, want := range []string{"MSFT1234", "https://microsoft.com/devicelogin"} {
		if !strings.Contains(body, want) {
			t.Errorf("device step lacks %q:\n%s", want, body)
		}
	}
	post(t, srv, "/microsoft/poll", nil)
	body = post(t, srv, "/microsoft/poll", nil).Body.String()
	for _, want := range []string{"Signed in to Microsoft as <strong>ada@contoso.com</strong>",
		`<option value="https://dev.azure.com/contoso/Docs/_git/book">contoso/Docs/book</option>`} {
		if !strings.Contains(body, want) {
			t.Errorf("signed-in answer lacks %q:\n%s", want, body)
		}
	}
}

func TestMicrosoftSignInDeclined(t *testing.T) {
	fakeMicrosoft(t, true)
	srv := bareServer(t)
	post(t, srv, "/microsoft/login", nil)
	post(t, srv, "/microsoft/poll", nil)
	body := post(t, srv, "/microsoft/poll", nil).Body.String()
	if !strings.Contains(body, "declined") || strings.Contains(body, `hx-post="/microsoft/poll"`) {
		t.Errorf("declined sign-in not reported:\n%s", body)
	}
}

// An access token that is about to run out is swapped for a new one, with
// the refresh token, before git or the clone form needs it; the new pair
// is what is kept.
func TestSignInRefresh(t *testing.T) {
	fakeMicrosoft(t, false)
	dir := t.TempDir()
	stale, _ := json.Marshal(storedToken{Token: "ey0", Login: "ada@contoso.com", Refresh: "r1", Expires: time.Now().Add(time.Minute)})
	if err := os.WriteFile(filepath.Join(dir, "microsoft-token.json"), stale, 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := newServer(filepath.Join(dir, "settings.cue"))
	if err != nil {
		t.Fatal(err)
	}
	srv.refreshSignIns()
	b, err := os.ReadFile(filepath.Join(dir, "microsoft-token.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kept storedToken
	json.Unmarshal(b, &kept)
	if kept.Token != "ey2" || kept.Refresh != "r2" || time.Until(kept.Expires) < 30*time.Minute {
		t.Errorf("kept %+v after refresh", kept)
	}
	// A refresh the host refuses leaves the sign-in as it is: git's own
	// refusal then asks the user to sign in again.
	srv.signIns["microsoft"].refresh = "bad"
	srv.signIns["microsoft"].expires = time.Now()
	srv.refreshSignIns()
	if got := srv.signIns["microsoft"].token; got != "ey2" {
		t.Errorf("token after a refused refresh = %q", got)
	}
}

// Pushing and syncing are what need a fresh token most; the routes
// refresh one before they run.
func TestPushRefreshesTheSignIn(t *testing.T) {
	fakeGitLab(t)
	srv := bareServer(t)
	srv.signIns["gitlab"].token, srv.signIns["gitlab"].refresh = "old", "glrt"
	srv.signIns["gitlab"].expires = time.Now()
	post(t, srv, "/git/push", nil)
	if got := srv.signIns["gitlab"].token; got != "glat2" {
		t.Errorf("token after push = %q, want glat2", got)
	}
}

// A token typed into the clone form is refused for a host the user is
// signed in to: the sign-in is what git uses there.
func TestCloneRefusesATokenWhileSignedIn(t *testing.T) {
	fakeGitLab(t)
	srv := bareServer(t)
	post(t, srv, "/gitlab/login", nil)
	post(t, srv, "/gitlab/poll", nil)
	post(t, srv, "/gitlab/poll", nil)
	body := post(t, srv, "/clone", url.Values{"url": {"https://gitlab.com/tanuki/book.git"}, "dir": {t.TempDir()}, "token": {"pat"}}).Body.String()
	if !strings.Contains(body, "signed in to GitLab") {
		t.Errorf("token not refused:\n%s", body)
	}
}

// Every provider is offered only with a client ID.
func TestSignInsNeedAClientID(t *testing.T) {
	prevG, prevM := gitlab.clientID, microsoft.clientID
	gitlab.clientID, microsoft.clientID = "", ""
	t.Cleanup(func() { gitlab.clientID, microsoft.clientID = prevG, prevM })
	t.Setenv("FOLIO_GITLAB_CLIENT_ID", "")
	t.Setenv("FOLIO_MICROSOFT_CLIENT_ID", "")
	srv := bareServer(t)
	body := get(t, srv, "/clone").Body.String()
	if strings.Contains(body, "/gitlab/login") || strings.Contains(body, "/microsoft/login") {
		t.Errorf("sign-in offered without a client ID:\n%s", body)
	}
	if body := post(t, srv, "/microsoft/login", nil).Body.String(); !strings.Contains(body, "not set up") {
		t.Errorf("login without a client ID: %s", body)
	}
}

// FOLIO_GITLAB_URL points the GitLab sign-in at a GitLab of its own, and
// git sends its token there.
func TestGitLabURL(t *testing.T) {
	t.Setenv("FOLIO_GITLAB_URL", "https://git.example.com/")
	if got := gitlab.baseURL(); got != "https://git.example.com" {
		t.Errorf("base = %q", got)
	}
	if got := gitlab.gitOrigin(); got != "https://git.example.com/" {
		t.Errorf("origin = %q", got)
	}
}
