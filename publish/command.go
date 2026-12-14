package publish

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/render"
	"github.com/christophberger/start"
)

var projectPath *string

// Register wires the `publish` command into start, as a leaf command.
func Register(projectFlag *string) {
	projectPath = projectFlag
	start.Add(&start.Command{
		Name:  "publish",
		Short: "Copy the rendered output to publishing destinations",
		Long: "Copy what the last renders wrote to the destinations named, as " +
			"folio.yml declares them under `publish`: a local folder, or a " +
			"folder on a host reached by ssh. When nothing is rendered yet " +
			"for a destination, folio offers to render it first and asks " +
			"which formats, topics and audiences. Usage: folio publish <destination>...",
		Cmd: cmd,
	})
}

func cmd(c *start.Command) error {
	cfg, err := config.Load(*projectPath)
	if err != nil {
		return err
	}
	if dests, formats := Unrendered(cfg, c.Args); len(dests) > 0 && isTerminal(os.Stdin) {
		req, ok, err := offerRender(os.Stdin, os.Stderr, cfg, dests, formats)
		if err != nil {
			return err
		}
		if ok {
			if err := render.Run(cfg.Root, req, false, false); err != nil {
				return err
			}
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return Run(ctx, cfg, c.Args, Options{Log: os.Stderr})
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// offerRender asks whether to render what the destinations lack, and
// which formats, topics and audiences, each defaulting to what an empty
// answer stands for: the formats the destinations take, every topic,
// every audience. ok is false when the render is declined.
func offerRender(in io.Reader, out io.Writer, cfg *config.Config, dests, formats []string) (req config.Request, ok bool, err error) {
	r := bufio.NewReader(in)
	closed := false // no one to answer: an empty answer is no yes
	ask := func(q string) string {
		fmt.Fprint(out, q)
		line, err := r.ReadString('\n')
		closed = err != nil && line == ""
		return strings.TrimSpace(line)
	}
	yes := func(q string, def bool) bool {
		switch strings.ToLower(ask(q)) {
		case "y", "yes":
			return true
		case "":
			return def
		}
		return false
	}
	list := func(axis string, have, def []string) []string {
		a := ask(fmt.Sprintf("%s (%s) [%s]: ", axis, strings.Join(have, ", "), strings.Join(def, ", ")))
		if a == "" {
			return def
		}
		var l []string
		for _, s := range strings.Split(a, ",") {
			if s = strings.TrimSpace(s); s != "" {
				l = append(l, s)
			}
		}
		return l
	}
	fmt.Fprintf(out, "Nothing is rendered yet for %s.\n", strings.Join(dests, ", "))
	if !yes("Render it now? [Y/n] ", true) || closed {
		return req, false, nil
	}
	req.Formats = list("Formats", cfg.Formats.Names(), formats)
	if req.Topics = list("Topics", cfg.Topics.Names(), []string{"all"}); len(req.Topics) == 1 && req.Topics[0] == config.AllTopics {
		req.Topics = nil
	}
	if req.Audiences = list("Audiences", cfg.Audiences.Names(), []string{"all"}); len(req.Audiences) == 1 && req.Audiences[0] == "all" {
		req.Audiences = nil
	}
	req.Draft = yes("Draft? [y/N] ", false)
	if _, err := cfg.Expand(req); err != nil {
		return req, false, err
	}
	return req, true, nil
}
