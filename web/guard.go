package web

import (
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
)

// guard lets only the user's own browser through to the app, which edits
// files and runs the commands its settings name. A request needs a Host
// that is this machine, so that no other site can pass for the app by
// pointing its name here (DNS rebinding), and the cookie that the link
// folio web prints at start sets.
type guard struct {
	next   http.Handler
	host   string // the host listened on
	token  string
	cookie string
}

// newGuard guards next, served on addr, with token.
func newGuard(next http.Handler, addr, token string) *guard {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	return &guard{next: next, host: host, token: token, cookie: "folio-" + port}
}

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !g.knows(r.Host) {
		http.Error(w, fmt.Sprintf("folio web does not answer to the host %q. Open the link it printed at start, or name the host with --addr.", r.Host), http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/" && g.valid(r.URL.Query().Get("token")) {
		g.signIn(w)
		return
	}
	if c, err := r.Cookie(g.cookie); err != nil || !g.valid(c.Value) {
		http.Error(w, "This browser is not signed in to this run of folio web. Open the link it printed at start, the one with ?token= in it; this tab then works too. Started from the Start menu? Start Foolscap Folio there again: it opens a new tab that is signed in.", http.StatusUnauthorized)
		return
	}
	g.next.ServeHTTP(w, r)
}

// signIn sets the cookie and moves on to the app, which takes the token
// out of the address bar. The page does that rather than a redirect: one
// that began with a link on another site would arrive without the cookie,
// which is SameSite=Strict.
func (g *guard) signIn(w http.ResponseWriter) {
	// Not Secure: the app is served over plain HTTP.
	http.SetCookie(w, &http.Cookie{ // #nosec G124
		Name: g.cookie, Value: g.token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	fmt.Fprint(w, `<!doctype html><meta http-equiv="refresh" content="0; url=/"><title>Foolscap Folio</title><a href="/">Open Foolscap Folio</a>`)
}

func (g *guard) valid(token string) bool {
	return subtle.ConstantTimeCompare([]byte(token), []byte(g.token)) == 1
}

// knows reports whether hostport, a request's Host, names this machine. The
// port does not matter: it is another one through an SSH tunnel.
func (g *guard) knows(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.Trim(hostport, "[]")
	}
	if config.IsLoopback(host) {
		return true
	}
	ip := net.ParseIP(g.host)
	if g.host != "" && (ip == nil || !ip.IsUnspecified()) {
		return strings.EqualFold(host, g.host)
	}
	// Listening on every interface: an address cannot be rebound, only a
	// name can, and of those just the machine's own is known to be good.
	name, err := os.Hostname()
	return net.ParseIP(host) != nil || err == nil && strings.EqualFold(host, name)
}
