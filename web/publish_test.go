package web

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// publishServer opens the fixture with destinations in its folio.yml and
// a rendered PDF.
func publishServer(t *testing.T, publish string) (*server, string) {
	t.Helper()
	srv, root := testServer(t)
	os.WriteFile(filepath.Join(root, "folio.yml"), []byte(testConfig+publish), 0o644)
	os.MkdirAll(filepath.Join(root, "_output/pdf"), 0o755)
	os.WriteFile(filepath.Join(root, "_output/pdf/chapter2.pdf"), []byte("%PDF"), 0o644)
	return srv, root
}

// waitForPublish polls the status until the publish no longer runs or
// waits for an answer, and returns the last status.
func waitForPublish(t *testing.T, s *server) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		body := get(t, s, "/publish/status").Body.String()
		if !strings.Contains(body, "Publishing…") || strings.Contains(body, `name="answer"`) {
			return body
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("publish did not finish")
	return ""
}

// UI.14-13: the Publish pane belongs to the project.
func TestPublishPane(t *testing.T) {
	srv, _ := testServer(t)
	if body := get(t, srv, "/").Body.String(); !strings.Contains(body, `id="publish-pane" data-pane="publish"`) {
		t.Error("the page carries no Publish pane")
	}
	if body := get(t, bareServer(t), "/").Body.String(); strings.Contains(body, `id="publish-pane"`) {
		t.Error("the page without a project carries a Publish pane")
	}
	src, _ := assets.ReadFile("assets/static/dock.js")
	if !assetContains("dock.js", string(src), "publish: { label: 'Publish', id: 'publish-pane'") {
		t.Error("dock.js does not know the Publish pane")
	}
}

// spec-publish.yaml WEB 1: the pane lists the destinations, or says how to
// add one.
func TestPublishList(t *testing.T) {
	srv, _ := publishServer(t, "publish:\n  Share: {type: folder, path: ../share, formats: [pdf, docx]}\n  MySite: {type: ssh, host: me@example.com, path: /var/www}\n")
	body := get(t, srv, "/publish").Body.String()
	for _, want := range []string{`name="dest" value="Share"`, `name="dest" value="MySite"`, "me@example.com:/var/www", "../share", "pdf, docx", "all formats", `hx-post="/publish"`} {
		if !strings.Contains(body, want) {
			t.Errorf("list does not carry %s:\n%s", want, body)
		}
	}
	if strings.Index(body, `value="Share"`) > strings.Index(body, `value="MySite"`) {
		t.Error("destinations are not in folio.yml's order")
	}
	srv, _ = testServer(t)
	if body := get(t, srv, "/publish").Body.String(); !strings.Contains(body, "publish:") {
		t.Errorf("a project without destinations does not say how to add one:\n%s", body)
	}
}

// spec-publish.yaml WEB 2: Publish runs in the background and shows the log.
func TestPublishRun(t *testing.T) {
	srv, root := publishServer(t, "publish:\n  Share: {type: folder, path: share}\n")
	if body := post(t, srv, "/publish", nil).Body.String(); !strings.Contains(body, "select at least one destination") {
		t.Errorf("publish with nothing ticked:\n%s", body)
	}
	post(t, srv, "/publish", url.Values{"dest": {"Share"}})
	body := waitForPublish(t, srv)
	if !strings.Contains(body, "Share done") || !strings.Contains(body, "Published") {
		t.Errorf("status:\n%s", body)
	}
	if _, err := os.Stat(filepath.Join(root, "share/pdf/chapter2.pdf")); err != nil {
		t.Error(err)
	}
}

// spec-publish.yaml WEB 3: what ssh asks is shown in the pane, and the
// answer given there goes back to ssh.
func TestPublishAsks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake ssh is a shell script")
	}
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\n[ \"$(\"$SSH_ASKPASS\" \"me@example.com's password:\")\" = secret ] || exit 255\ncat > /dev/null\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	srv, _ := publishServer(t, "publish:\n  MySite: {type: ssh, host: me@example.com, path: /var/www}\n")
	post(t, srv, "/publish", url.Values{"dest": {"MySite"}})
	body := waitForPublish(t, srv)
	for _, want := range []string{"me@example.com&#39;s password:", `type="password" name="answer"`} {
		if !strings.Contains(body, want) {
			t.Errorf("status does not carry %s:\n%s", want, body)
		}
	}
	if strings.Contains(body, "every 1s") {
		t.Error("the status polls while a question waits, which would wipe the answer being typed")
	}
	post(t, srv, "/publish/answer", url.Values{"answer": {"secret"}})
	if body = waitForPublish(t, srv); !strings.Contains(body, "MySite done") || strings.Contains(body, "secret") {
		t.Errorf("status after the answer:\n%s", body)
	}
}
