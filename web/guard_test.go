package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// request sends a GET or POST for target to h as a browser on host would,
// with the cookies given.
func request(h http.Handler, method, host, target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	r.Host = host
	for _, c := range cookies {
		r.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func testGuard(listen string) *guard {
	return newGuard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("in"))
	}), listen, "s3cret")
}

// The link folio web prints signs the browser in; nothing is served, read
// or changed without it.
func TestGuardAsksForTheSession(t *testing.T) {
	g := testGuard("localhost:8199")
	const host = "localhost:8199"
	for _, target := range []string{"/", "/content?path=a.md", "/?token=wrong", "/?token=", "/static/app.js", "/content?token=s3cret"} {
		if rec := request(g, "GET", host, target); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without a session: status %d, want 401", target, rec.Code)
		}
	}
	for _, target := range []string{"/save", "/?token=s3cret"} {
		if rec := request(g, "POST", host, target); rec.Code != http.StatusUnauthorized {
			t.Errorf("POST %s without a session: status %d, want 401", target, rec.Code)
		}
	}

	rec := request(g, "GET", host, "/?token=s3cret")
	cookies := rec.Result().Cookies()
	if rec.Code != http.StatusOK || len(cookies) != 1 {
		t.Fatalf("the printed link: status %d, %d cookies", rec.Code, len(cookies))
	}
	// A redirect would not do: followed from a link on another site, it
	// would arrive without the SameSite=Strict cookie.
	if body := rec.Body.String(); body == "in" || !strings.Contains(body, `http-equiv="refresh"`) {
		t.Errorf("the printed link does not move on to the app: %s", body)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", got)
	}
	c := cookies[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Errorf("cookie %v is not HttpOnly, SameSite=Strict, for /", c)
	}
	for _, method := range []string{"GET", "POST"} {
		if rec := request(g, method, host, "/save", c); rec.Body.String() != "in" {
			t.Errorf("%s with the session: status %d", method, rec.Code)
		}
	}
	if rec := request(g, "GET", host, "/", &http.Cookie{Name: c.Name, Value: "other"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("a stale session: status %d, want 401", rec.Code)
	}
}

// Cookies do not tell ports apart, so two folio webs side by side need
// cookies of different names.
func TestGuardCookiesDifferByPort(t *testing.T) {
	if a, b := testGuard("localhost:8199").cookie, testGuard("localhost:8200").cookie; a == b {
		t.Errorf("both cookies are called %s", a)
	}
}

// A site that rebinds its name to this machine is refused by the Host it
// sends, session or not. The port is free: it changes through a tunnel.
func TestGuardChecksTheHost(t *testing.T) {
	name, err := os.Hostname()
	if err != nil {
		t.Skip(err)
	}
	for _, c := range []struct {
		listen, host string
		ok           bool
	}{
		{"localhost:8199", "localhost:8199", true},
		{"localhost:8199", "LOCALHOST:8199", true},
		{"localhost:8199", "127.0.0.1:8199", true},
		{"localhost:8199", "[::1]:8199", true},
		{"localhost:8199", "localhost:9999", true},
		{"localhost:80", "localhost", true},
		{"localhost:80", "[::1]", true},
		{"localhost:8199", "evil.example:8199", false},
		{"localhost:8199", "localhost.evil.example:8199", false},
		{"localhost:8199", "192.168.1.5:8199", false},
		{"localhost:8199", "", false},
		{"192.168.1.5:9000", "192.168.1.5:9000", true},
		{"192.168.1.5:9000", "192.168.1.6:9000", false},
		{"docs.lan:9000", "Docs.lan:9000", true},
		{"docs.lan:9000", "evil.example:9000", false},
		// Every interface: any address, which no rebinding can send, and
		// the machine's own name.
		{"[::]:9000", "192.168.1.5:9000", true},
		{"0.0.0.0:9000", "[fe80::1]:9000", true},
		{"[::]:9000", name + ":9000", true},
		{"[::]:9000", "evil.example:9000", false},
	} {
		g := testGuard(c.listen)
		rec := request(g, "GET", c.host, "/", &http.Cookie{Name: g.cookie, Value: "s3cret"})
		if ok := rec.Code == http.StatusOK; ok != c.ok {
			t.Errorf("listening on %s, Host %q: status %d, want served %v", c.listen, c.host, rec.Code, c.ok)
		}
	}
}

// The app's pages run the app's own scripts alone, and no other site may
// frame them.
func TestTheAppSendsAContentSecurityPolicy(t *testing.T) {
	srv, _ := testServer(t)
	for _, target := range []string{"/", "/config", "/tree", "/static/app.js"} {
		h := get(t, srv, target).Header()
		csp := h.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "script-src 'self';", "object-src 'none'", "base-uri 'none'", "frame-ancestors 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("GET %s: policy %q lacks %s", target, csp, want)
			}
		}
		if h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("GET %s: content type may be sniffed", target)
		}
	}
}

// An SVG of the project, its placeholder included, is a picture, not a
// page of the app: opened on its own it runs nothing.
func TestMediaIsSandboxed(t *testing.T) {
	srv, root := testServer(t)
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if err := os.WriteFile(root+"/x.svg", svg, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/media/x.svg", "/media/missing"} {
		csp := get(t, srv, target).Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "sandbox") || strings.Contains(csp, "script-src") {
			t.Errorf("GET %s: policy %q", target, csp)
		}
	}
}

// The policy forbids inline scripts, so the templates must do without.
func TestTemplatesHaveNoInlineScript(t *testing.T) {
	b, err := assets.ReadFile("assets/templates/app.html.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if m := regexp.MustCompile(`(?i)\son[a-z]+=|<script>|javascript:`).FindAllString(string(b), -1); m != nil {
		t.Errorf("inline script: %q", m)
	}
}

// What a page under edit says in hx- attributes must not become requests
// of the app. Both layers are in the browser, so this looks for them in
// the sources.
func TestThePreviewIsOutOfHtmxsReach(t *testing.T) {
	for name, wants := range map[string][]string{
		"assets/templates/app.html.tmpl": {`id="preview" hx-disable`, `name="htmx-config" content='{"allowEval":false,"allowScriptTags":false}'`},
		"assets/static/preview.js":       {`/^(on|hx-|data-hx-|form)/`},
	} {
		b, err := assets.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s lacks %s", name, want)
			}
		}
	}
}

// Who started folio web from the Start menu never saw the printed link, so
// the refusal names the way back that needs no terminal as well.
func TestTheRefusalShowsTheWayBackIn(t *testing.T) {
	body := request(testGuard("localhost:8199"), "GET", "localhost:8199", "/").Body.String()
	for _, want := range []string{"?token=", "Start menu"} {
		if !strings.Contains(body, want) {
			t.Errorf("401 body %q lacks %q", body, want)
		}
	}
}
