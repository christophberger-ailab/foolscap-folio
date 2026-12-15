package web

// signin.go — signing in to a Git host, so that folio can clone, push, and
// sync a user's repositories without the user setting up git credentials
// first. GitHub, GitLab, and Microsoft (for Azure DevOps) are the hosts;
// providers.go says how each is reached.
//
// The sign-in is the OAuth device flow, the one the GitHub CLI uses: folio
// asks the host for a code, the user enters it on the host's page in their
// own browser, and folio polls until the host hands over a token. It needs
// no client secret and no redirect back to folio, which is what a program
// on the user's machine, listening on localhost, can do with neither. What
// it does need is an OAuth app registered with the host with the device
// flow enabled; each provider's client ID names it.
//
// The token is handed to git (see gitrepo.SetToken), which sends it to the
// host's origin only. It is kept beside the settings file, in a file of
// its own that only its owner can read, rather than in the settings, which
// the Config page shows and the user edits. A token that runs out, as
// GitLab's and Microsoft's do within hours, is renewed with the refresh
// token the host gave with it, before anything that needs it runs.

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/christophberger-ailab/foolscap-folio/internal/gitrepo"
)

var signInHTTP = &http.Client{Timeout: 30 * time.Second}

// pollUnit is what the poll interval a host names is counted in; tests
// make it nothing so as not to wait.
var pollUnit = time.Second

// refreshAhead is how long before it runs out a token is renewed: long
// enough for a push or a clone to start with a token that still works.
const refreshAhead = 5 * time.Minute

// signIn is one provider's sign-in, and the one under way. It has a lock
// of its own: a poll talks to the host, and the tree handlers must not
// wait on it.
type signIn struct {
	*provider
	mu      sync.Mutex
	token   string
	refresh string
	expires time.Time // zero for a token that does not run out
	login   string
	// device is the sign-in waiting for the user to enter its code. Its
	// device code is what the token is asked for with, and stays here:
	// the page only ever sees the code the user types.
	device *deviceCode
	// repos are the signed-in user's repositories, asked for once per
	// sign-in; nil until then.
	repos []repo
}

// repo is one of the user's repositories, as the clone form offers it: by
// its name, for its https URL.
type repo struct {
	Name string
	URL  string
}

type deviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`

	expires time.Time
	next    time.Time
}

// tokenAnswer is a host's answer to a request for a token: the token, or
// why there is none yet.
type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
	Description  string `json:"error_description"`
	Interval     int    `json:"interval"`
}

// storedToken is a sign-in as it is kept on disk.
type storedToken struct {
	Token   string    `json:"token"`
	Login   string    `json:"login"`
	Refresh string    `json:"refresh,omitempty"`
	Expires time.Time `json:"expires,omitzero"`
}

// signInView is one provider's line of the clone form.
type signInView struct {
	Key, Name string
	// Offered says sign-in is possible at all: folio has a client ID.
	Offered bool
	Login   string
	// UserCode, VerifyURL, and Interval are the sign-in under way: the
	// code to enter, where, and how many seconds to wait between polls.
	UserCode  string
	VerifyURL string
	Interval  int
	Repos     []repo
	Error     string

	origin string
}

// signInAnswer is what a sign-in route answers with: the provider's line,
// and every signed-in user's repositories for the URL field to offer.
type signInAnswer struct {
	View  signInView
	Repos []repo
}

// newSignIns sets up a sign-in for each provider and picks up the ones
// kept from an earlier run.
func (s *server) newSignIns() {
	s.signIns = map[string]*signIn{}
	for _, p := range providers {
		si := &signIn{provider: p}
		s.signIns[p.key] = si
		s.loadSignIn(si)
	}
}

// view reports the sign-in as it stands. Signed in, it brings the user's
// repositories, asking the host for them the first time; a list that
// cannot be had is not offered, since the URL can still be typed.
func (si *signIn) view() signInView {
	si.mu.Lock()
	v := signInView{Key: si.key, Name: si.name, Login: si.login, origin: si.gitOrigin()}
	v.Offered = si.id() != "" || v.Login != ""
	if d := si.device; d != nil && v.Login == "" {
		v.UserCode, v.VerifyURL, v.Interval = d.UserCode, d.VerificationURI, d.Interval
	}
	token, repos := si.token, si.repos
	si.mu.Unlock()
	if token == "" || repos != nil {
		v.Repos = repos
		return v
	}
	repos, err := si.list(si.provider, token)
	if err != nil {
		fmt.Fprintf(os.Stderr, "folio web: listing your %s repositories: %v\n", si.name, err)
		return v
	}
	si.mu.Lock()
	if si.token == token {
		si.repos = repos
	}
	si.mu.Unlock()
	v.Repos = repos
	return v
}

// signInViews are the clone form's sign-in lines, in the providers' order,
// for the providers on offer, and the repositories of all of them.
func (s *server) signInViews() ([]signInView, []repo) {
	var views []signInView
	var all []repo
	for _, p := range providers {
		if v := s.signIns[p.key].view(); v.Offered {
			views = append(views, v)
			all = append(all, v.Repos...)
		}
	}
	return views, all
}

func (s *server) renderSignIn(w http.ResponseWriter, si *signIn, errMsg string) {
	v := si.view()
	v.Error = errMsg
	_, all := s.signInViews()
	s.render(w, "signin-answer", signInAnswer{v, all})
}

// signInPath is the file a sign-in is kept in, "" when settings are kept
// to this run.
func (s *server) signInPath(si *signIn) string {
	if s.configFile == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(s.configFile), si.key+"-token.json")
}

// loadSignIn picks up the sign-in kept from an earlier run. A file that
// cannot be read is a sign-in that is not there: the user signs in again,
// which is all there is to lose.
func (s *server) loadSignIn(si *signIn) {
	p := s.signInPath(si)
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var t storedToken
	if json.Unmarshal(b, &t) != nil || t.Token == "" {
		return
	}
	si.token, si.login, si.refresh, si.expires = t.Token, t.Login, t.Refresh, t.Expires
	si.setGit(si.gitOrigin(), t.Token)
}

// setToken signs in (or, with "", out): in memory, in git, and on disk.
// Signing out hands git back the access token the user gave for the host,
// if there is one. The caller must hold si.mu.
func (s *server) setToken(si *signIn, t tokenAnswer, login string) error {
	si.token, si.refresh, si.login, si.device, si.repos = t.AccessToken, t.RefreshToken, login, nil, nil
	si.expires = time.Time{}
	if t.ExpiresIn > 0 {
		si.expires = time.Now().Add(time.Duration(t.ExpiresIn) * time.Second)
	}
	origin := si.gitOrigin()
	si.setGit(origin, t.AccessToken)
	if t.AccessToken == "" {
		s.hostTokens.mu.Lock()
		gitrepo.SetToken(origin, s.hostTokens.m[origin])
		s.hostTokens.mu.Unlock()
	}
	return s.saveSignIn(si)
}

// saveSignIn writes the sign-in to its file, readable by its owner alone,
// or removes the file when signed out. The caller must hold si.mu.
func (s *server) saveSignIn(si *signIn) error {
	p := s.signInPath(si)
	if p == "" {
		return nil
	}
	if si.token == "" {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(storedToken{si.token, si.login, si.refresh, si.expires})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// refreshSignIns renews every token that runs out within refreshAhead. A
// renewal the host refuses leaves the sign-in as it is: git's refusal of
// the token then asks the user to sign in again.
func (s *server) refreshSignIns() {
	for _, si := range s.signIns {
		si.mu.Lock()
		if si.refresh != "" && !si.expires.IsZero() && time.Until(si.expires) < refreshAhead {
			if err := s.renew(si); err != nil {
				fmt.Fprintf(os.Stderr, "folio web: renewing the %s sign-in: %v\n", si.name, err)
			}
		}
		si.mu.Unlock()
	}
}

// renew trades the refresh token for a new access token. The caller must
// hold si.mu.
func (s *server) renew(si *signIn) error {
	form := url.Values{"client_id": {si.id()}, "grant_type": {"refresh_token"}, "refresh_token": {si.refresh}}
	if si.refreshScope {
		form.Set("scope", si.scope)
	}
	var t tokenAnswer
	if err := si.postToken(form, &t); err != nil {
		return err
	}
	if t.AccessToken == "" {
		return fmt.Errorf("%s gave no token: %s", si.name, cmp.Or(t.Description, t.Error))
	}
	// A host that rotates refresh tokens sends a new one; one that does
	// not leaves the old one in use.
	t.RefreshToken = cmp.Or(t.RefreshToken, si.refresh)
	repos := si.repos
	err := s.setToken(si, t, si.login)
	si.repos = repos
	return err
}

// fresh renews the sign-ins before h runs: h talks to a host.
func (s *server) fresh(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.refreshSignIns()
		h(w, r)
	}
}

// signInFor is the sign-in a route names.
func (s *server) signInFor(w http.ResponseWriter, r *http.Request) *signIn {
	si := s.signIns[r.PathValue("provider")]
	if si == nil {
		http.NotFound(w, r)
	}
	return si
}

// loginHandler starts a sign-in: it asks the host for a code and shows it,
// with where to enter it.
func (s *server) loginHandler(w http.ResponseWriter, r *http.Request) {
	si := s.signInFor(w, r)
	if si == nil {
		return
	}
	id := si.id()
	if id == "" {
		s.renderSignIn(w, si, si.name+" sign-in is not set up in this build of folio; git uses your own credentials")
		return
	}
	var d deviceCode
	if err := si.post(si.devicePath, url.Values{"client_id": {id}, "scope": {si.scope}}, &d); err != nil {
		s.renderSignIn(w, si, err.Error())
		return
	}
	if d.DeviceCode == "" || d.UserCode == "" {
		s.renderSignIn(w, si, si.name+" answered without a code to enter")
		return
	}
	d.Interval = max(d.Interval, 5)
	now := time.Now()
	d.expires = now.Add(time.Duration(max(d.ExpiresIn, 60)) * time.Second)
	d.next = now.Add(time.Duration(d.Interval) * pollUnit)
	si.mu.Lock()
	si.device = &d
	si.mu.Unlock()
	s.renderSignIn(w, si, "")
}

// pollHandler asks the host whether the user has entered the code yet.
// The page asks every few seconds while it shows the code; a poll that
// comes sooner than the host allows is answered "still waiting" without
// asking, since asking too often is what a host slows a client down for.
func (s *server) pollHandler(w http.ResponseWriter, r *http.Request) {
	si := s.signInFor(w, r)
	if si == nil {
		return
	}
	now := time.Now()
	si.mu.Lock()
	d := si.device
	var early, expired bool
	if d != nil {
		early, expired = now.Before(d.next), now.After(d.expires)
	}
	si.mu.Unlock()
	switch {
	case d == nil || early:
		s.renderSignIn(w, si, "")
		return
	case expired:
		si.endDevice(d)
		s.renderSignIn(w, si, "the code has expired; sign in again")
		return
	}
	var tok tokenAnswer
	err := si.postToken(url.Values{
		"client_id":   {si.id()},
		"device_code": {d.DeviceCode},
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
	}, &tok)
	si.mu.Lock()
	d.next = time.Now().Add(time.Duration(d.Interval) * pollUnit)
	si.mu.Unlock()
	switch {
	case err != nil:
		s.renderSignIn(w, si, err.Error())
		return
	case tok.Error == "authorization_pending":
		s.renderSignIn(w, si, "")
		return
	case tok.Error == "slow_down":
		si.mu.Lock()
		d.Interval = max(tok.Interval, d.Interval+5)
		si.mu.Unlock()
		s.renderSignIn(w, si, "")
		return
	case tok.Error == "access_denied" || tok.Error == "authorization_declined":
		si.endDevice(d)
		s.renderSignIn(w, si, "the sign-in was declined on "+si.name)
		return
	case tok.Error == "expired_token":
		si.endDevice(d)
		s.renderSignIn(w, si, "the code has expired; sign in again")
		return
	case tok.Error != "" || tok.AccessToken == "":
		si.endDevice(d)
		s.renderSignIn(w, si, cmp.Or(tok.Description, si.name+" gave no token: "+tok.Error))
		return
	}
	login, err := si.user(si.provider, tok.AccessToken)
	if err != nil {
		si.endDevice(d)
		s.renderSignIn(w, si, err.Error())
		return
	}
	si.mu.Lock()
	err = s.setToken(si, tok, login)
	si.mu.Unlock()
	msg := ""
	if err != nil {
		msg = "signed in, but the sign-in could not be kept for the next start: " + err.Error()
	}
	s.renderSignIn(w, si, msg)
}

// endDevice drops the sign-in under way, if it is still d.
func (si *signIn) endDevice(d *deviceCode) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.device == d {
		si.device = nil
	}
}

// logoutHandler signs out, or cancels the sign-in under way. The token
// stays valid at the host until the user revokes it there, or it runs
// out; folio forgets it.
func (s *server) logoutHandler(w http.ResponseWriter, r *http.Request) {
	si := s.signInFor(w, r)
	if si == nil {
		return
	}
	si.mu.Lock()
	err := s.setToken(si, tokenAnswer{}, "")
	si.mu.Unlock()
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	s.renderSignIn(w, si, msg)
}

// postToken asks for a token. Entra ID and GitLab answer "not yet" and
// every other refusal with a 400 and the reason in the body, GitHub with
// a 200; both come back as tokenAnswer.Error.
func (p *provider) postToken(form url.Values, into *tokenAnswer) error {
	err := p.post(p.tokenPath, form, into)
	if oe, ok := errors.AsType[*hostError](err); ok && oe.Code != "" {
		into.Error, into.Description = oe.Code, oe.Description
		return nil
	}
	return err
}

// post posts a form to the provider's sign-in endpoint and decodes the
// JSON answer.
func (p *provider) post(path string, form url.Values, into any) error {
	req, err := http.NewRequest(http.MethodPost, p.baseURL()+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	return p.do(req, into)
}

// get asks the host's API for u with the token and decodes the JSON
// answer.
func (p *provider) get(token, u string, into any) error {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	return p.do(req, into)
}

// hostError is a host's refusal, with the reason it gave.
type hostError struct {
	Host, Status string
	Code         string `json:"error"`
	Description  string `json:"error_description"`
	Message      string `json:"message"`
}

func (e *hostError) Error() string {
	// The host says why in the body -- "device_flow_disabled" on a GitHub
	// app that has not turned the device flow on, for one -- and that is
	// worth more to the user than the status alone.
	if msg := cmp.Or(e.Description, e.Message, e.Code); msg != "" {
		return fmt.Sprintf("%s answered %s: %s", e.Host, e.Status, msg)
	}
	return fmt.Sprintf("%s answered %s", e.Host, e.Status)
}

func (p *provider) do(req *http.Request, into any) error {
	resp, err := signInHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("reaching %s: %w", p.name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		e := &hostError{Host: p.name, Status: resp.Status}
		json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(e)
		return e
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(into); err != nil {
		return fmt.Errorf("reading %s's answer: %w", p.name, err)
	}
	return nil
}
