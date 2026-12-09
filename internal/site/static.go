package site

import (
	"os"
	"path/filepath"
)

// LightboxJS is the script of the lightbox, which folio web shares.
func LightboxJS() []byte {
	b, _ := assetFS.ReadFile("assets/lightbox.js")
	return b
}

// writeStatic writes the stylesheet, the scripts and the search index to
// OutDir/_site, and copies the extra stylesheets.
func (b *builder) writeStatic() error {
	dir := filepath.Join(b.outAbs, "_site")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range []string{"style.css", "lightbox.js", "site.js", "fuse-worker.mjs", "fuse.worker.mjs"} {
		data, err := assetFS.ReadFile("assets/" + name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	if err := b.writeSearch(dir); err != nil {
		return err
	}
	if b.o.BrandCSS != "" {
		if err := os.WriteFile(filepath.Join(dir, "brand.css"), []byte(b.o.BrandCSS), 0o644); err != nil {
			return err
		}
	}
	for _, f := range [][2]string{{b.o.Logo.Light, b.logo.Light}, {b.o.Logo.Dark, b.logo.Dark},
		{b.o.SidebarLogo.Light, b.sideLogo.Light}, {b.o.SidebarLogo.Dark, b.sideLogo.Dark}} {
		src, dst := f[0], f[1]
		if dst == "" {
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(b.outAbs, filepath.FromSlash(dst)), data, 0o644); err != nil {
			return err
		}
	}
	for name, src := range b.o.BrandFonts {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, "fonts", filepath.Base(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	for i, src := range b.o.CSS {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		dst := filepath.Join(b.outAbs, filepath.FromSlash(b.css[i]))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
