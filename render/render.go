// Package render implements the `qm render` command.
//
// Spec: spec-render.yaml.
//
//	qm render                          -> every combination the project declares
//	qm render onboarding operations     -> those two topics, all their formats
//	qm render --format handout         -> handouts only
//	qm render --audience admin --clean -> the admin variants, from scratch
//
// The matrix is the one folio.yml declares (see internal/config); every
// combination is built by qm itself, without Quarto or Pandoc (see
// internal/build).
package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/christophberger-ailab/foolscap-folio/internal/build"
	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger/start"
	flag "github.com/spf13/pflag"
)

var (
	projectPath   *string
	topicFlag     *string
	formatFlag    *string
	audienceFlag  *string
	cleanFlag     *bool
	dryRunFlag    *bool
	updateTOCFlag *bool
	draftFlag     *bool
)

// calloutTitles returns the user's callout titles by language and type,
// which folio's settings file (config.cue) holds. Register sets it.
var calloutTitles = func() (map[string]map[string]string, error) { return nil, nil }

// userStrings returns the user's strings by language and key, which
// folio's settings file (config.cue) holds. Register sets it.
var userStrings = func() (map[string]map[string]string, error) { return nil, nil }

// todoMarks returns the user's marks of a todo, which folio's settings
// file (config.cue) holds. Register sets it.
var todoMarks = func() ([]string, error) { return nil, nil }

// userBrand returns the path of the user's brand file, beside folio's
// settings file. Register sets it.
var userBrand = func() string { return "" }

// Register wires the `render` command into start. `render` has no
// sub-commands, so — as with `lint` — it is registered as a leaf. titles
// returns the user's callout titles, strs their strings, todos their todo
// marks, brand the path of their brand file.
func Register(projectFlag *string, titles, strs func() (map[string]map[string]string, error), todos func() ([]string, error), brand func() string) {
	projectPath = projectFlag
	calloutTitles, userStrings, todoMarks = titles, strs, todos
	userBrand = brand
	topicFlag = flag.String("topic", "",
		"Comma-separated topics to render (default: all)")
	formatFlag = flag.String("format", "",
		"Comma-separated output formats to render (default: all)")
	audienceFlag = flag.String("audience", "",
		"Comma-separated audiences to render (default: all)")
	cleanFlag = flag.Bool("clean", false,
		"Empty the output directories of the selected formats first")
	dryRunFlag = flag.Bool("dry-run", false,
		"Print the render pipeline without running it")

	updateTOCFlag = flag.Bool("update-toc", false,
		"Fill the page numbers into the contents of each DOCX, using LibreOffice")
	draftFlag = flag.Bool("draft", false,
		"Render a draft: show todos, comments, reviews and new pages, and keep pages marked draft")

	start.Add(&start.Command{
		Name:  "render",
		Short: "Render the project's topic/format/audience matrix",
		Long: "Render every topic × format × audience combination the project " +
			"declares in folio.yml, or the subset selected by the flags. Usage: " +
			"folio render [<topic>...]. A website covers all selected topics at " +
			"once; a document (DOCX, PDF) is written per topic and audience. " +
			"Which formats and audiences a topic takes part in is declared " +
			"under the topic in folio.yml, as `formats:` and `audiences:`.",
		Flags: []string{"topic", "format", "audience", "draft", "clean", "dry-run", "update-toc"},
		Cmd:   cmd,
	})
}

func cmd(c *start.Command) error {
	if projectPath == nil {
		return fmt.Errorf("render: --project flag not initialised")
	}
	docPath, err := filepath.Abs(*projectPath)
	if err != nil {
		return fmt.Errorf("cannot resolve project path: %w", err)
	}
	// Positional arguments name topics, the axis one usually varies.
	topics := append(splitList(deref(topicFlag)), c.Args...)
	req := config.Request{
		Topics:    topics,
		Formats:   splitList(deref(formatFlag)),
		Audiences: splitList(deref(audienceFlag)),
		Draft:     derefBool(draftFlag),
	}
	return Run(docPath, req, derefBool(cleanFlag), derefBool(dryRunFlag))
}

// Run renders the requested part of the project's matrix. Progress is
// written to stdout.
func Run(docPath string, req config.Request, clean, dryRun bool) error {
	opts, err := BuildOptions(docPath, req, clean, dryRun)
	if err != nil {
		return err
	}
	log := func(format string, args ...any) {
		fmt.Fprintf(os.Stdout, format+"\n", args...)
	}
	log("%d render(s) selected", len(opts.Selections))
	if err := build.Run(opts, log); err != nil {
		return fmt.Errorf("render: %w", err)
	}
	return nil
}

// BuildOptions turns the command line into a render request. Exposed for
// tests. docPath must be absolute.
func BuildOptions(docPath string, req config.Request, clean, dryRun bool) (build.Options, error) {
	cfg, err := config.Load(docPath)
	if err != nil {
		return build.Options{}, fmt.Errorf("render: %w", err)
	}
	if cfg.CalloutTitles, err = calloutTitles(); err != nil {
		return build.Options{}, fmt.Errorf("render: %w", err)
	}
	if cfg.Strings, err = userStrings(); err != nil {
		return build.Options{}, fmt.Errorf("render: %w", err)
	}
	if cfg.TodoMarks, err = todoMarks(); err != nil {
		return build.Options{}, fmt.Errorf("render: %w", err)
	}
	cfg.UserBrand = userBrand()
	sels, err := cfg.Expand(req)
	if err != nil {
		return build.Options{}, fmt.Errorf("render: %w", err)
	}
	return build.Options{
		Selections: sels,
		Clean:      clean,
		DryRun:     dryRun,
		UpdateTOC:  derefBool(updateTOCFlag),
	}, nil
}

// splitList parses a comma-separated flag value, discarding empty entries so
// that `--format ""` or a trailing comma does not produce phantom items.
func splitList(arg string) []string {
	var out []string
	for _, p := range strings.Split(arg, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefBool(b *bool) bool { return b != nil && *b }
