// Package publish implements the `folio publish` command: it copies the
// rendered output to the destinations folio.yml names under `publish`.
//
// Spec: spec-publish.yaml.
//
//	folio publish MyLocalFolder MySite
package publish

import (
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
)

// Options says where a publish reports to and how ssh's questions are
// answered.
type Options struct {
	// Log receives the progress and what ssh says.
	Log io.Writer
	// Ask answers what ssh asks -- a password, a passphrase, whether to
	// trust a host -- or refuses with false. Nil leaves ssh to ask on the
	// terminal.
	Ask func(prompt string) (answer string, ok bool)
}

// Run publishes the project to the destinations named, one after the
// other. An unknown name publishes nothing; a failing destination does not
// stop the others.
func Run(ctx context.Context, cfg *config.Config, names []string, o Options) error {
	if len(names) == 0 {
		return fmt.Errorf("name a destination to publish to (%s)", known(cfg))
	}
	dests := make([]config.Destination, len(names))
	for i, n := range names {
		d, ok := cfg.Publish.Get(n)
		if !ok {
			return fmt.Errorf("folio.yml defines no destination %q (%s)", n, known(cfg))
		}
		dests[i] = d
	}
	var errs []error
	for i, d := range dests {
		fmt.Fprintf(o.Log, "Publishing to %s (%s)\n", names[i], Where(d))
		if err := publish(ctx, cfg, d, o); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", names[i], err))
			continue
		}
		fmt.Fprintf(o.Log, "%s done\n", names[i])
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d of %d destinations failed:\n%w", len(errs), len(dests), errors.Join(errs...))
	}
	return nil
}

func known(cfg *config.Config) string {
	if len(cfg.Publish) == 0 {
		return "folio.yml defines none under publish"
	}
	return "defined: " + strings.Join(cfg.Publish.Names(), ", ")
}

// Where says where a destination goes, for a person to read.
func Where(d config.Destination) string {
	if d.Type == config.DestSSH {
		return d.Host + ":" + d.Path
	}
	return d.Path
}

func publish(ctx context.Context, cfg *config.Config, d config.Destination, o Options) error {
	out := filepath.Join(cfg.Root, cfg.Output)
	dirs, err := sources(cfg, d.Formats)
	if err != nil {
		return err
	}
	if d.Type == config.DestSSH {
		return toSSH(ctx, out, dirs, d, o)
	}
	dst := d.Path
	if !filepath.IsAbs(dst) {
		dst = filepath.Join(cfg.Root, dst)
	}
	for _, dir := range dirs {
		if err := toFolder(filepath.Join(out, dir), filepath.Join(dst, dir)); err != nil {
			return err
		}
	}
	return nil
}

// sources returns the output folders the formats were rendered into, as
// they stand below the output directory: every one a render of the
// formats writes to, of those that exist. None at all is an error.
func sources(cfg *config.Config, formats []string) ([]string, error) {
	dirs, err := rendered(cfg, formats)
	if err == nil && len(dirs) == 0 {
		hint := "folio render"
		if len(formats) > 0 {
			hint += " --format " + strings.Join(formats, ",")
		}
		err = fmt.Errorf("nothing rendered below %s for %s; render first: %s", filepath.Join(cfg.Root, cfg.Output), cmp.Or(strings.Join(formats, ", "), "any format"), hint)
	}
	return dirs, err
}

func rendered(cfg *config.Config, formats []string) ([]string, error) {
	sels, err := cfg.Expand(config.Request{Formats: formats})
	if err != nil {
		return nil, err
	}
	out := filepath.Join(cfg.Root, cfg.Output)
	var dirs []string
	for _, s := range sels {
		dir, err := s.OutputDir()
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(out, dir)
		if err != nil || !filepath.IsLocal(rel) || slices.Contains(dirs, rel) {
			continue
		}
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			dirs = append(dirs, rel)
		}
	}
	return dirs, nil
}

// Unrendered returns those of the named destinations nothing is rendered
// for yet, and the formats they take, in folio.yml's order: what a render
// must produce before they can be published. Names folio.yml does not
// define are left to Run to report.
func Unrendered(cfg *config.Config, names []string) (dests, formats []string) {
	var takes []config.Destination
	for _, n := range names {
		d, ok := cfg.Publish.Get(n)
		if !ok {
			continue
		}
		if dirs, err := rendered(cfg, d.Formats); err == nil && len(dirs) == 0 {
			dests, takes = append(dests, n), append(takes, d)
		}
	}
	for _, f := range cfg.Formats.Names() {
		if slices.ContainsFunc(takes, func(d config.Destination) bool { return len(d.Formats) == 0 || slices.Contains(d.Formats, f) }) {
			formats = append(formats, f)
		}
	}
	return dests, formats
}

// toFolder copies the regular files and folders below src into dst.
func toFolder(src, dst string) error {
	if rel, err := filepath.Rel(src, dst); err == nil && filepath.IsLocal(rel) {
		return fmt.Errorf("%s is inside %s, which it would copy", dst, src)
	}
	return filepath.WalkDir(src, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		to := filepath.Join(dst, rel)
		switch {
		case e.IsDir():
			return os.MkdirAll(to, 0o755)
		case e.Type().IsRegular():
			return copyFile(path, to)
		}
		return nil
	})
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// toSSH streams a tar archive of the folders below out to the host, which
// unpacks it into the destination's path.
func toSSH(ctx context.Context, out string, dirs []string, d config.Destination, o Options) error {
	path := shellQuote(d.Path)
	cmd := exec.CommandContext(ctx, "ssh", "-T", "--", d.Host, "mkdir -p "+path+" && tar -xf - -C "+path)
	cmd.Stdout, cmd.Stderr = o.Log, o.Log
	if o.Ask != nil {
		env, stop, err := askpass(o.Ask)
		if err != nil {
			return err
		}
		defer stop()
		cmd.Env = append(os.Environ(), env...)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	tw := tar.NewWriter(stdin)
	var sent error
	for _, dir := range dirs {
		sent = errors.Join(sent, addTree(tw, os.DirFS(out), filepath.ToSlash(dir)))
	}
	sent = errors.Join(sent, tw.Close(), stdin.Close())
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("ssh %s: %w", d.Host, err)
	}
	return sent
}

// addTree writes the folders and regular files below root in fsys to tw,
// named by their path in fsys.
func addTree(tw *tar.Writer, fsys fs.FS, root string) error {
	return fs.WalkDir(fsys, root, func(name string, e fs.DirEntry, err error) error {
		if err != nil || name == "." || !e.IsDir() && !e.Type().IsRegular() {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		h, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		h.Name = name
		if e.IsDir() {
			h.Name += "/"
		}
		if err := tw.WriteHeader(h); err != nil || e.IsDir() {
			return err
		}
		f, err := fsys.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	})
}

// shellQuote quotes s for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
