package web

import (
	"bytes"
	"cmp"
	"context"
	"net/http"
	"strings"
	"sync"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/publish"
)

// publishing is the Publish pane's background job and the question ssh
// waits on an answer to, if any (spec-publish.yaml WEB).
type publishing struct {
	job
	mu     sync.Mutex
	prompt string
	answer chan string // nil while no question waits; closed for a refusal
}

// ask shows prompt in the pane and waits for the answer given there.
func (p *publishing) ask(prompt string) (string, bool) {
	ch := make(chan string, 1)
	p.mu.Lock()
	p.prompt, p.answer = prompt, ch
	p.mu.Unlock()
	answer, ok := <-ch
	return answer, ok
}

// reply answers the question waiting, if one is; ok false refuses it.
func (p *publishing) reply(answer string, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.answer == nil {
		return
	}
	if ok {
		p.answer <- answer
	}
	close(p.answer)
	p.prompt, p.answer = "", nil
}

// publishView is what the Publish pane's log shows.
type publishView struct {
	jobState
	Prompt string
	Secret bool // the answer is a password, not a yes or no
}

func (p *publishing) view() publishView {
	p.mu.Lock()
	defer p.mu.Unlock()
	return publishView{jobState: p.state(), Prompt: p.prompt, Secret: !strings.Contains(p.prompt, "yes/no")}
}

// destView is a destination as the Publish pane lists it.
type destView struct{ Name, Where, Formats string }

func (s *server) publishListHandler(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	root := s.root
	s.mu.Unlock()
	v := struct {
		Error string
		Dests []destView
		Log   publishView
	}{Log: s.publishing.view()}
	cfg, err := config.Load(root)
	if err != nil {
		v.Error = err.Error()
	} else {
		for _, d := range cfg.Publish {
			v.Dests = append(v.Dests, destView{d.Name, publish.Where(d.Value), cmp.Or(strings.Join(d.Value.Formats, ", "), "all formats")})
		}
	}
	s.render(w, "publish-list", v)
}

// publishHandler starts publishing to the ticked destinations.
func (s *server) publishHandler(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	root := s.root
	s.mu.Unlock()
	r.ParseForm()
	names := r.Form["dest"]
	fail := func(msg string) {
		s.render(w, "publish-log", publishView{jobState: jobState{Lines: []string{msg}, Failed: true}})
	}
	if root == "" {
		fail("no project open")
		return
	}
	if len(names) == 0 {
		fail("select at least one destination")
		return
	}
	cfg, err := config.Load(root)
	if err != nil {
		fail(err.Error())
		return
	}
	s.publishing.start(func(logf func(string, ...any)) error {
		var out bytes.Buffer
		err := publish.Run(context.Background(), cfg, names, publish.Options{Log: lineLog{&out, logf}, Ask: s.publishing.ask})
		s.publishing.reply("", false) // a question ssh no longer waits on
		if out.Len() > 0 {
			logf("%s", out.String())
		}
		if err != nil {
			logf("%s", err)
		}
		return err
	})
	s.render(w, "publish-log", s.publishing.view())
}

func (s *server) publishStatusHandler(w http.ResponseWriter, r *http.Request) {
	s.render(w, "publish-log", s.publishing.view())
}

// publishAnswerHandler passes the answer typed in the pane to ssh, or
// refuses the question.
func (s *server) publishAnswerHandler(w http.ResponseWriter, r *http.Request) {
	s.publishing.reply(r.FormValue("answer"), r.FormValue("cancel") == "")
	s.render(w, "publish-log", s.publishing.view())
}

// lineLog passes what is written to it on to logf, a line at a time.
type lineLog struct {
	buf  *bytes.Buffer
	logf func(string, ...any)
}

func (l lineLog) Write(p []byte) (int, error) {
	l.buf.Write(p)
	for {
		line, err := l.buf.ReadString('\n')
		if err != nil {
			l.buf.WriteString(line) // no newline yet: wait for the rest
			return len(p), nil
		}
		l.logf("%s", strings.TrimRight(line, "\r\n"))
	}
}
