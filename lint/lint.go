// Package lint implements the `folio lint [<topic>]` subcommand.
//
// It runs lint checks over the .qmd source files that belong to the
// given topic. The first check verifies that every opening Quarto div
// fence (three-or-more colons followed by a block descriptor) has a
// matching closing fence (three-or-more colons on an otherwise empty
// line). The second reports the h1 headings that are not the page's
// first heading.
package lint

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/christophberger-ailab/foolscap-folio/internal/bookmaker"
	"github.com/christophberger-ailab/foolscap-folio/internal/build"
	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/internal/foliocore"
	"github.com/christophberger-ailab/foolscap-folio/internal/project"
	"github.com/christophberger/start"
	flag "github.com/spf13/pflag"
)

var (
	projectPath  *string
	audienceFlag *string
)

// Register wires the top-level `lint` command into start. Per the spec's
// SUBCOMMANDS.3 constraint, start has no notion of an <object>; because
// `lint` carries no sub-commands, we model it directly as a leaf command.
func Register(projectFlag *string) {
	projectPath = projectFlag
	audienceFlag = flag.String("lint-audience", "",
		"Only lint the files of this audience's _POL/_FW variants")

	start.Add(&start.Command{
		Name:  "lint",
		Short: "Run lint checks on the files of a topic",
		Long: "Run lint checks against every .qmd and .md file that belongs to " +
			"the given topic, or against the whole project when no topic is " +
			"named or the topic is `all`. Usage: folio lint [<topic>].",
		Flags: []string{"lint-audience"},
		Cmd:   cmd,
	})
}

func cmd(c *start.Command) error {
	if projectPath == nil {
		return fmt.Errorf("lint: --project flag not initialised")
	}
	docPath, err := filepath.Abs(*projectPath)
	if err != nil {
		return fmt.Errorf("cannot resolve project path: %w", err)
	}
	topic := ""
	if len(c.Args) >= 1 {
		topic = c.Args[0]
	}
	audience := ""
	if audienceFlag != nil {
		audience = *audienceFlag
	}
	return Run(docPath, topic, audience)
}

// Run performs all lint checks on the files belonging to topicArg,
// resolved against docPath (see Check). It prints one line per finding to
// stderr and returns a non-nil error when at least one finding was
// reported.
func Run(docPath, topicArg, audience string) error {
	r, err := Check(docPath, topicArg, audience)
	if err != nil {
		return err
	}
	for _, f := range r.Findings {
		fmt.Fprintln(os.Stderr, f)
	}
	if len(r.Findings) > 0 {
		return fmt.Errorf("lint: %d finding(s)", len(r.Findings))
	}
	fmt.Printf("lint: %d file(s) checked, no findings\n", r.Files)
	return nil
}

// Report is what a lint run found: how many files it checked, and the
// findings, file by file.
type Report struct {
	Files    int
	Findings []Finding
}

// Check performs all lint checks on the files belonging to topicArg,
// resolved against docPath. When topicArg is empty or names a
// whole-project topic (`all`, `none`), every .qmd and .md file under
// docPath is linted (except those matching the default exclude pattern).
func Check(docPath, topicArg, audience string) (Report, error) {
	var (
		files []string
		err   error
	)
	if topicArg == "" {
		files, err = allDocFiles(docPath)
	} else {
		files, err = topicFiles(docPath, topicArg, audience)
	}
	if err != nil {
		return Report{}, err
	}
	files = slices.DeleteFunc(files, written(docPath))

	r := Report{Files: len(files)}
	for _, rel := range files {
		abs := filepath.Join(docPath, filepath.FromSlash(rel))
		for _, check := range []func(string) ([]Finding, error){CheckFences, CheckH1s} {
			fs, err := check(abs)
			if err != nil {
				return Report{}, fmt.Errorf("lint %s: %w", rel, err)
			}
			for _, f := range fs {
				f.File = rel
				r.Findings = append(r.Findings, f)
			}
		}
	}
	r.Findings = append(r.Findings, referenceFindings(docPath, files)...)
	return r, nil
}

// written reports, for a project-relative file, whether it lies in one
// of the directories folio writes into, which hold no sources (issue
// #254). When folio.yml cannot be read, it leaves out nothing.
func written(docPath string) func(string) bool {
	cfg, err := config.Load(docPath)
	if err != nil {
		return func(string) bool { return false }
	}
	dirs := cfg.OutputDirs()
	return func(rel string) bool {
		abs := filepath.Join(docPath, filepath.FromSlash(rel))
		return slices.ContainsFunc(dirs, func(d string) bool {
			r, err := filepath.Rel(d, abs)
			return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
		})
	}
}

var (
	quotedRef = regexp.MustCompile(`"(#[^"]+)"`)
	quotedFig = regexp.MustCompile(`^figure "([^"]+)"`)
)

// referenceFindings lists the cross-references of files that cannot be
// linked and the figures that cannot be referenced (see
// build.CheckReferences), with the line of the reference or the figure
// where it can be found. A project without a folio.yml that folio can read
// has none.
func referenceFindings(docPath string, files []string) []Finding {
	cfg, err := config.Load(docPath)
	if err != nil {
		return nil
	}
	in := map[string]bool{}
	for _, f := range files {
		in[f] = true
	}
	var out []Finding
	for _, p := range build.CheckReferences(cfg) {
		if !in[p.File] {
			continue
		}
		file := filepath.Join(docPath, filepath.FromSlash(p.File))
		line := 0
		if m := quotedRef.FindStringSubmatch(p.Message); m != nil {
			line = lineOf(file, "("+m[1])
		} else if m := quotedFig.FindStringSubmatch(p.Message); m != nil {
			line = lineOf(file, "!["+m[1])
		}
		out = append(out, Finding{File: p.File, Line: line, Message: "references: " + p.Message})
	}
	return out
}

// lineOf is the number of the first line of a file that holds s, 0 for
// none.
func lineOf(file, s string) int {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	for i, l := range strings.Split(string(data), "\n") {
		if strings.Contains(l, s) {
			return i + 1
		}
	}
	return 0
}

// topicFiles returns the sorted list of doc-root-relative file paths that
// belong to the given topic.
//
// The argument is a topic — `calltaker` or `topic-calltaker` — not a whole
// profile selection: linting looks at the source files, and those are the
// same for every format and audience. The audience only decides which of a
// folder's `_POL`/`_FW` variant files are in play, so it is an optional
// narrowing, not part of the address.
func topicFiles(docPath, topicArg, audience string) ([]string, error) {
	topic := strings.TrimPrefix(topicArg, "topic-")
	// `all` names no folder: it is the whole project, which is what linting
	// without a topic already covers.
	if topic == "all" {
		return allDocFiles(docPath)
	}
	folder := topic
	if cfg, err := config.Load(docPath); err == nil {
		if t, ok := cfg.Topics.Get(topic); ok {
			folder = t.Folder
		}
	}

	baseFolderPath := filepath.Join(docPath, folder)
	if _, err := os.Stat(baseFolderPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("content folder %q not found in document tree %q", folder, docPath)
	}

	excludePattern, err := regexp.Compile(foliocore.DefaultExcludePattern)
	if err != nil {
		return nil, err
	}
	entries, err := foliocore.ScanFiles(docPath, baseFolderPath, audience, excludePattern)
	if err != nil {
		return nil, fmt.Errorf("scanning files: %w", err)
	}
	out := make([]string, 0, len(entries))
	for rel := range entries {
		if !config.IsContentFile(rel) {
			continue
		}
		out = append(out, rel)
	}
	sort.Strings(out)
	return out, nil
}

// allDocFiles returns every .qmd and .md file under docPath (recursively),
// relative to docPath, in sorted order. Files whose basename matches the
// default exclude pattern are skipped.
func allDocFiles(docPath string) ([]string, error) {
	excludePattern, err := regexp.Compile(foliocore.DefaultExcludePattern)
	if err != nil {
		return nil, err
	}
	var out []string
	err = filepath.WalkDir(docPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !config.IsContentFile(d.Name()) {
			return nil
		}
		rel, err := filepath.Rel(docPath, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if foliocore.ShouldExcludeChapter(rel, excludePattern) {
			return nil
		}
		out = append(out, rel)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scanning %s: %w", docPath, err)
	}
	sort.Strings(out)
	return out, nil
}

// Finding is a single lint result: the file, relative to the project, the
// line, 0 for none, and what is wrong.
type Finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// String is the finding as folio lint prints it: "file:line: message".
func (f Finding) String() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Message)
	}
	return fmt.Sprintf("%s: %s", f.File, f.Message)
}

var (
	// openFenceRE matches a Quarto div opening fence: three or more colons
	// at the start of a line, followed by a non-empty block descriptor.
	openFenceRE = regexp.MustCompile(`^:{3,}\s*\S.*$`)
	// closeFenceRE matches a closing fence: three or more colons on an
	// otherwise empty line (trailing whitespace tolerated).
	closeFenceRE = regexp.MustCompile(`^:{3,}\s*$`)
)

// CheckFences scans path and returns findings for every opening Quarto
// div fence that lacks a matching closing fence. Nested fences are
// tracked with a stack; each surplus opener is reported on its own line.
// Fences inside HTML comments are skipped.
func CheckFences(path string) ([]Finding, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var findings []Finding
	var openLines []int // stack of line numbers for still-open fences

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	lineNo, inComment := 0, false
	for scanner.Scan() {
		lineNo++
		var line string
		line, inComment = project.Uncomment(scanner.Text(), inComment)
		switch {
		case closeFenceRE.MatchString(line):
			if len(openLines) > 0 {
				openLines = openLines[:len(openLines)-1]
			}
			// A closing fence without a matching opener is silently
			// ignored here; it is not the concern of this check.
		case openFenceRE.MatchString(line):
			openLines = append(openLines, lineNo)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	for _, ln := range openLines {
		findings = append(findings, Finding{
			Line:    ln,
			Message: "unclosed Quarto block fence (no matching `:::` close)",
		})
	}
	return findings, nil
}

// CheckH1s scans path and returns a finding for every h1 heading that is
// not the page's title (see bookmaker.StrayH1s).
func CheckH1s(path string) ([]Finding, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, ln := range bookmaker.StrayH1s(string(src)) {
		findings = append(findings, Finding{
			Line:    ln,
			Message: "stray h1 heading (a page has one h1, its first heading; make this one h2 or lower)",
		})
	}
	return findings, nil
}
