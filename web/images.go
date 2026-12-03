package web

import (
	"encoding/json"
	iofs "io/fs"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/christophberger-ailab/foolscap-folio/internal/config"
)

// imageEntry is one image the Images pane lists: its path relative to the
// project root, its name relative to the images folder, and when it was
// last modified, in milliseconds since the epoch, as JavaScript counts
// time.
type imageEntry struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Modified int64  `json:"modified"`
}

// images lists the images in the project's images folder, assets/images
// unless folio.yml names another, for the Images pane. The pane sorts them
// itself, so the order here is the walk's. Hidden and draft entries are
// skipped as everywhere else, and so is anything that is not a regular
// file, a symlink above all.
func (s *server) images(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	root := s.root
	var imagesDir string
	if root != "" {
		imagesDir = config.ReadAssets(root).Images
	}
	dir, err := s.resolvePath(imagesDir)
	s.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ig := config.ReadIgnore(root)
	list := []imageEntry{}
	filepath.WalkDir(dir, func(p string, d iofs.DirEntry, err error) error {
		if err != nil {
			return nil // a missing folder lists nothing; unreadable entries drop out
		}
		name := d.Name()
		fromRoot, _ := filepath.Rel(root, p)
		hidden := p != dir && ig.Match(filepath.ToSlash(fromRoot), d.IsDir())
		if d.IsDir() {
			if hidden {
				return filepath.SkipDir
			}
			return nil
		}
		if hidden || !d.Type().IsRegular() || !mediaExts[strings.ToLower(path.Ext(name))] {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		list = append(list, imageEntry{Path: path.Join(imagesDir, rel), Name: rel, Modified: fi.ModTime().UnixMilli()})
		return nil
	})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(struct {
		Images []imageEntry `json:"images"`
	}{list})
}
