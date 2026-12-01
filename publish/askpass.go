package publish

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// The environment ssh passes on to its askpass program, folio itself:
// where to send the question and the token that proves the helper was
// started by this publish.
const (
	askpassURL   = "FOLIO_ASKPASS_URL"
	askpassToken = "FOLIO_ASKPASS_TOKEN"
)

// AskpassHelper is folio's part as ssh's SSH_ASKPASS program. Run as
// that, with the prompt as its argument, it sends the prompt to the
// publish that started ssh, prints the answer for ssh, and exits; a refusal
// exits 1. Otherwise it returns at once. main calls it first.
func AskpassHelper() {
	url, token := os.Getenv(askpassURL), os.Getenv(askpassToken)
	if url == "" || token == "" {
		return
	}
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		fmt.Fprintln(os.Stderr, "folio askpass: asks the loopback only, not", url)
		os.Exit(1)
	}
	prompt := strings.Join(os.Args[1:], " ")
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(prompt))
	if err != nil {
		os.Exit(1)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "folio askpass:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
	fmt.Println(string(answer))
	os.Exit(0)
}

// askpass serves ask on a listener on the loopback for as long as the
// publish needs it, and returns the environment that makes ssh ask
// through it.
func askpass(ask func(string) (string, bool)) (env []string, stop func(), err error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	token := rand.Text()
	var one sync.Mutex // ssh asks one question at a time; so does the user
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		prompt, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		one.Lock()
		defer one.Unlock()
		answer, ok := ask(strings.TrimSpace(string(prompt)))
		if !ok {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		io.WriteString(w, answer)
	})}
	go srv.Serve(ln)
	return []string{
		"SSH_ASKPASS=" + exe,
		"SSH_ASKPASS_REQUIRE=force",
		askpassURL + "=http://" + ln.Addr().String() + "/",
		askpassToken + "=" + token,
	}, func() { srv.Close() }, nil
}
