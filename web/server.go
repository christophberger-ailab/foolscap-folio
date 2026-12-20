package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"html/template"
	iofs "io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/christophberger-ailab/foolscap-folio/internal/build"
	"github.com/christophberger-ailab/foolscap-folio/internal/config"
	"github.com/christophberger-ailab/foolscap-folio/internal/project"
	"github.com/christophberger-ailab/foolscap-folio/internal/site"
	"github.com/christophberger-ailab/foolscap-folio/internal/svgimage"
)

//go:embed assets
var assets embed.FS

// server holds the currently open project. A mutex serializes all access:
// this is a single-user local tool.
type server struct {
	mux  *http.ServeMux
	tmpl *template.Template

	mu   sync.Mutex
	root string

	// fp is the on-disk fingerprint of the project state that was last
	// rendered; /watch re-renders only when the disk no longer matches.
	fp string

	// mediaFP is the fingerprint of the project's images as /watch last
	// saw them. It is kept apart from fp because nothing the app itself
	// does writes an image: only an outside change -- an image editor
	// saving -- moves it, and when it moves the preview fetches its images
	// again (see watch).
	mediaFP string

	// changedFP is the set of pages changed since the last commit as the
	// tree last showed it (see changedPages). A commit changes no page on
	// disk, and the app's own save is no outside change, yet either moves
	// the tree's modified marks, so /watch compares it on its own.
	changedFP string

	// changed is the project's files changed since the last commit, as git
	// last reported them for statusKey; gitDir is the git directory of
	// gitDirRoot (see changedFiles).
	changed            []string
	statusKey          string
	gitDir, gitDirRoot string

	// configFile is the one file the settings live in; empty keeps them
	// to this run. cfg holds its content: the projects opened before,
	// what is selected per project, the preview's stylesheet, and the
	// copyediting setup (see config.go).
	configFile string
	cfg        storedConfig

	// base is the text the open editor started from. A save is replayed
	// onto the tree's own writes against it (see project.Rebase); it is
	// what makes an autosave posted after a move keep the move.
	base editorBase

	// job is the background render. It has its own lock: a render takes
	// minutes and must not block the tree handlers.
	job job

	// publishing is the background publish, which runs beside a render
	// (see publish.go).
	publishing publishing

	// index is the word index the search field is answered from. Like the
	// render, it is built in the background and locked separately.
	index searchIndex

	// update is what the top bar's Update button knows (see update.go).
	update updateState
	// restart asks Serve to restart on an updated binary; nil when the
	// server was not started by Serve.
	restart chan struct{}

	// signIns are the sign-ins to Git hosts that clone, push, and sync
	// use, by provider (see signin.go).
	signIns map[string]*signIn
	// hostTokens are the access tokens for other hosts (see hosttoken.go).
	hostTokens hostTokens
}

func newServer(configFile string) (*server, error) {
	funcs := template.FuncMap{
		"group": func(parent string, pages []*project.Page) any {
			return struct {
				Parent string
				Pages  []*project.Page
			}{parent, pages}
		},
		// renamable says whether the editor's heading offers to rename
		// the page: the project's own index.qmd or index.md has no name to change.
		"renamable": func(p string) bool {
			return p != "index.qmd" && p != "index.md"
		},
		"keyHidden": func() string { return keyHidden },
	}
	tmpl, err := template.New("").Funcs(funcs).ParseFS(assets, "assets/templates/*.tmpl")
	if err != nil {
		return nil, err
	}
	s := &server{
		mux:        http.NewServeMux(),
		tmpl:       tmpl,
		configFile: configFile,
	}
	// A settings file that does not check out against its own schema
	// stops the app here, naming the line that is wrong. Carrying on with
	// defaults would mean the next write overwrote settings the user
	// meant to keep — API keys among them.
	cfg, err := openConfig(configFile)
	if err != nil {
		return nil, err
	}
	s.cfg = cfg
	s.loadHostTokens()
	s.newSignIns()
	static, err := iofs.Sub(assets, "assets/static")
	if err != nil {
		return nil, err
	}
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(static))))
	s.mux.HandleFunc("GET /static/lightbox.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(site.LightboxJS())
	})
	s.mux.HandleFunc("GET /{$}", s.page)
	s.mux.HandleFunc("GET /config", s.config)
	s.mux.HandleFunc("GET /config/files", s.configFilesPage)
	s.mux.HandleFunc("GET /config/files/{tab}", s.configFilesPage)
	s.mux.HandleFunc("POST /config/files/css", s.saveCSSFileHandler)
	s.mux.HandleFunc("POST /config/files/css/new", s.newCSSFileHandler)
	s.mux.HandleFunc("POST /config/files/project", s.saveProjectFileHandler)
	s.mux.HandleFunc("POST /config/files/brand", s.saveBrandFileHandler)
	s.mux.HandleFunc("POST /config/files/settings", s.saveSettingsFileHandler)
	s.mux.HandleFunc("GET /config/preview.css", s.previewStylesheet)
	s.mux.HandleFunc("POST /config/active-css", s.setActiveCSSHandler)
	s.mux.HandleFunc("GET /config/copyedit", s.copyeditConfigPage)
	s.mux.HandleFunc("POST /config/copyedit", s.savePromptHandler)
	s.mux.HandleFunc("POST /config/copyedit/delete", s.deletePromptHandler)
	s.mux.HandleFunc("POST /config/copyedit/mode", s.runModeHandler)
	s.mux.HandleFunc("GET /config/connections", s.connectionsPage)
	s.mux.HandleFunc("POST /config/connections", s.saveConnectionHandler)
	s.mux.HandleFunc("POST /config/connections/delete", s.deleteConnectionHandler)
	s.mux.HandleFunc("GET /config/editor", s.editorConfigPage)
	s.mux.HandleFunc("POST /config/editor", s.saveEditorHandler)
	s.mux.HandleFunc("GET /config/user", s.userConfigPage)
	s.mux.HandleFunc("POST /config/user", s.saveUserHandler)
	s.mux.HandleFunc("POST /config/check-update", s.checkUpdateHandler)
	s.mux.HandleFunc("POST /config/install-update", s.installUpdateConfigHandler)
	s.mux.HandleFunc("POST /editor/open", s.openEditorHandler)
	s.mux.HandleFunc("POST /editor/image", s.openImageEditorHandler)
	s.mux.HandleFunc("POST /copyedit/active", s.activeConnectionHandler)
	s.mux.HandleFunc("POST /copyedit/selection", s.selectedTasksHandler)
	s.mux.HandleFunc("GET /copyedit/prompts", s.copyeditPromptsHandler)
	s.mux.HandleFunc("POST /copyedit/run", s.copyeditRunHandler)
	s.mux.HandleFunc("POST /copyedit/chat", s.copyeditChatHandler)
	s.mux.HandleFunc("GET /help", s.helpTopicsHandler)
	s.mux.HandleFunc("GET /help/{lang}/{name}", s.helpPageHandler)
	s.mux.HandleFunc("POST /open", s.open)
	s.mux.HandleFunc("POST /init", s.initHandler)
	s.mux.HandleFunc("GET /browse", s.browse)
	s.mux.HandleFunc("GET /clone", s.cloneForm)
	s.mux.HandleFunc("POST /clone", s.fresh(s.cloneHandler))
	s.mux.HandleFunc("POST /{provider}/login", s.loginHandler)
	s.mux.HandleFunc("POST /{provider}/poll", s.pollHandler)
	s.mux.HandleFunc("POST /{provider}/logout", s.logoutHandler)
	s.mux.HandleFunc("GET /tree", s.treeHandler)
	s.mux.HandleFunc("GET /watch", s.watch)
	s.mux.HandleFunc("POST /move", s.move)
	s.mux.HandleFunc("POST /rename", s.rename)
	s.mux.HandleFunc("POST /create", s.create)
	s.mux.HandleFunc("POST /delete", s.delete)
	s.mux.HandleFunc("GET /content", s.content)
	s.mux.HandleFunc("GET /search", s.search)
	s.mux.HandleFunc("GET /complete", s.complete)
	s.mux.HandleFunc("GET /media/{path...}", s.media)
	s.mux.HandleFunc("GET /images", s.images)
	s.mux.HandleFunc("GET /bookmarks", s.bookmarksHandler)
	s.mux.HandleFunc("GET /lint", s.lintHandler)
	s.mux.HandleFunc("POST /save", s.save)
	s.mux.HandleFunc("POST /xrefs", s.xrefs)
	s.mux.HandleFunc("POST /anchors", s.anchors)
	s.mux.HandleFunc("POST /diagram", s.diagram)
	s.mux.HandleFunc("POST /render", s.startRender)
	s.mux.HandleFunc("POST /render/select", s.selectRender)
	s.mux.HandleFunc("GET /render/status", s.renderStatus)
	s.mux.HandleFunc("GET /publish", s.publishListHandler)
	s.mux.HandleFunc("POST /publish", s.publishHandler)
	s.mux.HandleFunc("POST /publish/render", s.publishRenderHandler)
	s.mux.HandleFunc("GET /publish/status", s.publishStatusHandler)
	s.mux.HandleFunc("POST /publish/answer", s.publishAnswerHandler)
	s.mux.HandleFunc("GET /git", s.gitStatusHandler)
	s.mux.HandleFunc("GET /git/diff", s.gitDiffHandler)
	s.mux.HandleFunc("POST /git/stage", s.gitStageHandler)
	s.mux.HandleFunc("POST /git/unstage", s.gitUnstageHandler)
	s.mux.HandleFunc("POST /git/commit", s.gitCommitHandler)
	s.mux.HandleFunc("POST /git/push", s.fresh(s.gitPushHandler))
	s.mux.HandleFunc("POST /git/sync", s.fresh(s.gitSyncHandler))
	s.mux.HandleFunc("GET /update", s.updateHandler)
	s.mux.HandleFunc("GET /version", s.versionHandler)
	s.mux.HandleFunc("POST /update", s.installUpdateHandler)
	return s, nil
}

// appPolicy lets the app's pages run the app's own scripts alone, so that a
// script smuggled in with a page under edit does not run. Pictures, styles
// and fonts may come from elsewhere, as pages and preview stylesheets have
// them; htmx and the editor set styles inline.
const appPolicy = "default-src 'self'; script-src 'self'; " +
	"style-src 'self' 'unsafe-inline' https:; font-src 'self' data: https:; " +
	"img-src 'self' data: blob: http: https:; media-src 'self' http: https:; " +
	"object-src 'none'; frame-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// mediaPolicy makes a project's SVG a mere picture also when it is opened on
// its own, where its scripts would otherwise run as the app's.
const mediaPolicy = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; sandbox"

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", appPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// A page in another tab must not post to the app: the posts write the
	// project's files and the settings, which name the commands it runs.
	if err := crossOrigin.Check(r); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	s.mux.ServeHTTP(w, r)
}

// crossOrigin refuses requests that change something when the browser says
// they come from another site.
var crossOrigin = http.NewCrossOriginProtection()

// state bundles everything the page templates need.
type state struct {
	Root string
	// Open is the top bar's title of the open project.
	Open openView
	Tree *project.Tree
	// Page is the page the editor opens with — the one this project last
	// had open — or nil when there is none to restore.
	Page   *contentView
	Render renderView
	Error  string
	// CSSFiles are the custom preview stylesheets available; ActiveCSS is
	// the one currently shown by the preview. A dropdown to switch between
	// them appears above the preview only when there is more than one.
	CSSFiles  []string
	ActiveCSS string
	// User is the name new comments and replies are signed with (see
	// user.go); the editor reads it off the page.
	User string
	// Init offers to start a project in an open folder without folio.yml.
	Init *initView
	// LintInterval is how many seconds the Lint pane waits between two
	// runs; 0 for none.
	LintInterval int
}

// openView is the top bar's part about the open folio: its title, shown
// left of the Open button, and its full path, the title's tooltip.
type openView struct {
	// Path is the full path of the open project, "" when none is open.
	Path string
	// Title is the folio's title from its folio.yml, else its folder name.
	Title string
}

// recentPath is one entry of the folder dialog's recent list: the folder
// name it shows, and the full path it opens.
type recentPath struct {
	Path  string
	Label string
}

// pathLabel is the last element of a path. A path that has no last element
// to speak of — the root directory, an empty path — is shown as it is.
func pathLabel(p string) string {
	if p == "" {
		return ""
	}
	base := filepath.Base(p)
	if base == "." || base == string(filepath.Separator) {
		return p
	}
	return base
}

// openViewFor assembles the top bar's view of the open project. The caller
// must hold s.mu.
func (s *server) openViewFor() openView {
	v := openView{Path: s.root, Title: pathLabel(s.root)}
	if s.root != "" {
		if cfg, err := config.Load(s.root); err == nil && cfg.Title != "" {
			v.Title = cfg.Title
		}
	}
	return v
}

// recentPaths are the projects opened before, most recent first. The
// caller must hold s.mu.
func (s *server) recentPaths() []recentPath {
	var r []recentPath
	for _, p := range s.cfg.Recent {
		r = append(r, recentPath{Path: p, Label: pathLabel(p)})
	}
	return r
}

// contentView is the editor pane: a page's title, its project-relative
// path, and its text, plus the custom stylesheet choices the preview
// dropdown above it needs.
type contentView struct {
	Title     string
	Path      string
	Body      string
	CSSFiles  []string
	ActiveCSS string
	// CalloutTitles are every callout type's title in the project's
	// language, as JSON, for the preview to title callouts by.
	CalloutTitles string
	// TodoPattern finds the marks of a todo, for the editor and the
	// preview to paint them by (see markdown.TodoPattern).
	TodoPattern string
	// Variables are what the preview resolves the page's variables
	// against, as JSON.
	Variables string
	// Lang is the project's language, which the editor tells the browser
	// so that its spellchecker picks the matching dictionary.
	Lang string
	// Copyedit is the second tab of the preview column: the editing
	// tasks it lists and the models they can be run on.
	Copyedit copyeditPane
}

// editorBase is the text the browser's editor is working from: the page it
// holds, and the bytes it started with. "Started with" means the last text
// that passed between the two — what the server served, or what the editor
// last posted — because that is the text the user's next edit is built on,
// and so the one a save has to be replayed against.
//
// The tool is single-user and local (one editor, one project at a time), so
// one of these describes the whole client. An empty path means there is
// nothing to replay against, and a save then writes straight through, the
// way it always did.
type editorBase struct {
	path string
	body []byte
}

// rebaseOn records the text the editor is now working from. The caller must
// hold s.mu.
func (s *server) rebaseOn(rel string, body []byte) {
	s.base = editorBase{path: rel, body: bytes.Clone(body)}
}

// rebaseOnState records the editor pane a whole-page response carries, if
// it carries one. Only the two handlers that send the pane to the browser
// call this: load() runs on every tree re-render as well, and recording
// there would replace the text the editor is really holding with whatever
// the tree op just wrote — which is precisely the text a save has to be
// replayed against. The caller must hold s.mu.
func (s *server) rebaseOnState(st state) {
	if st.Page != nil {
		s.rebaseOn(st.Page.Path, []byte(st.Page.Body))
	}
}

// forgetBase drops the recorded text, so the next save writes through
// rather than replay against a page the editor no longer holds. The caller
// must hold s.mu.
func (s *server) forgetBase() {
	s.base = editorBase{}
}

// configView is the list of configuration entries shown by /config.
type configView struct {
	Release releaseView
	Entries []configEntry
}

// configEntry is one link from the config overview to a concrete editor.
type configEntry struct {
	Title       string
	Description string
	Href        string
}

// renderView is what the render panel shows: the project's topics with the
// audiences each of them takes part in, and the project's output formats.
type renderView struct {
	Books   []bookView
	Formats []checkbox
	Draft   bool
	// Error is why the panel cannot be built, e.g. a broken folio.yml.
	Error string
}

// bookView is one topic in the render panel. Profiles holds the audiences
// the topic declares, which is what varies per topic; the formats are a
// project-wide choice and live beside the list.
type bookView struct {
	Name     string
	Selected bool
	Profiles []checkbox
}

// checkbox is a named on/off choice in the render panel.
type checkbox struct {
	Name     string
	Selected bool
}

// load builds the current template state; the caller must hold s.mu.
func (s *server) load() (state, error) {
	st := state{Root: s.root, Open: s.openViewFor(), CSSFiles: s.cssFiles(), ActiveCSS: s.activeCSS(), User: s.commentAuthor(), LintInterval: s.cfg.Lint.every()}
	if s.root == "" {
		return st, nil
	}
	st.Render = s.renderView()
	st.Page = s.lastPage()
	st.Init = s.initOffer()
	tree, err := project.Load(s.root)
	if tree != nil {
		flattenTreeSpans(tree.Pages, spanSymbols(s.loadCSS(st.ActiveCSS)))
		changed := s.changedFiles()
		markModified(tree.Pages, changed)
		cfg, _ := config.Load(s.root)
		numberTree(tree.Pages, cfg)
		s.changedFP = strings.Join(changed, "\x00")
	}
	st.Tree = tree
	return st, err
}

// lastPage is the editor pane the app page starts with: the page this
// project last had open. It returns nil when the project never had one, or
// when the page has since been deleted, moved, or renamed — the app then
// opens with an empty editor instead of an error. The caller must hold
// s.mu.
func (s *server) lastPage() *contentView {
	rel := s.prefsFor(s.root).Page
	if rel == "" {
		return nil
	}
	abs, err := s.resolvePath(rel)
	if err != nil {
		return nil
	}
	body, err := os.ReadFile(abs)
	if err != nil {
		return nil
	}
	return &contentView{
		Title:         project.ParseFrontmatter(body).Title,
		Path:          rel,
		Body:          string(body),
		CSSFiles:      s.cssFiles(),
		ActiveCSS:     s.activeCSS(),
		CalloutTitles: s.calloutTitlesJSON(),
		TodoPattern:   s.todoPattern(),
		Variables:     s.variablesJSON(rel),
		Lang:          s.projectLang(),
		Copyedit:      s.copyeditPaneView(),
	}
}

// renderView assembles the render panel from the project's topics and the
// axes each of them declares. The caller must hold s.mu.
func (s *server) renderView() renderView {
	prefs := s.prefsFor(s.root)
	v := renderView{Draft: prefs.Draft}
	cfg, err := config.Load(s.root)
	if err != nil {
		v.Error = err.Error()
		return v
	}
	for _, name := range cfg.Books() {
		b := bookView{Name: name, Selected: slices.Contains(prefs.Topics, name)}
		on := prefs.audiencesFor(name, cfg.AudiencesOf(name))
		for _, a := range cfg.AudiencesOf(name) {
			b.Profiles = append(b.Profiles, checkbox{a, slices.Contains(on, a)})
		}
		v.Books = append(v.Books, b)
	}
	for _, f := range cfg.Formats.Names() {
		v.Formats = append(v.Formats, checkbox{f, slices.Contains(prefs.Formats, f)})
	}
	return v
}

// audiencesOf returns the audiences a topic takes part in: what folio.yml
// declares under the topic's `audiences:`, or every audience the project
// offers.
func (s *server) audiencesOf(topic string) []string {
	cfg, err := config.Load(s.root)
	if err != nil {
		return nil
	}
	return cfg.AudiencesOf(topic)
}

func (s *server) render(w http.ResponseWriter, name string, data any) {
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// fingerprint hashes everything the tree pane is rendered from: the paths,
// sizes, and mtimes of the project's .qmd and .md files and its folio.yml.
// Equal fingerprints mean no refresh is needed.
func fingerprint(root string) string {
	tree, _ := fingerprints(root)
	return tree
}

// fingerprints hashes, in one walk, what the tree pane is rendered from
// (see fingerprint) and the images the preview can show: the paths, sizes,
// and mtimes of the files /media serves. The images are looked for where
// the pages are, so the output folders the renders write copies into stay
// out of it.
func fingerprints(root string) (tree, media string) {
	h := fnv.New64a()
	m := fnv.New64a()
	ig := config.ReadIgnore(root)
	filepath.WalkDir(root, func(p string, d iofs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries just drop out of the hash
		}
		name := d.Name()
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if p != root && ig.Match(rel, true) {
				return filepath.SkipDir
			}
			return nil
		}
		page := project.IsPage(rel, ig)
		cfg := filepath.Dir(p) == root && config.IsFileName(name)
		img := mediaExts[strings.ToLower(filepath.Ext(name))]
		if !page && !cfg && !img {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if img {
			fmt.Fprintf(m, "%s|%d|%d;", p, fi.Size(), fi.ModTime().UnixNano())
		} else {
			fmt.Fprintf(h, "%s|%d|%d;", p, fi.Size(), fi.ModTime().UnixNano())
		}
		return nil
	})
	return strconv.FormatUint(h.Sum64(), 16), strconv.FormatUint(m.Sum64(), 16)
}

// rememberFP records the current on-disk fingerprint as rendered, so
// /watch stays quiet until something changes outside the responses we
// produce ourselves. It is also where the search index learns that the
// project moved on: the fingerprint is exactly the state both are built
// from. The caller must hold s.mu.
func (s *server) rememberFP() {
	if s.root != "" {
		s.fp = fingerprint(s.root)
		s.index.rebuild(s.root, s.fp)
	}
}

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rememberFP()
	st, err := s.load()
	if err != nil {
		st.Error = err.Error()
	}
	s.rebaseOnState(st)
	s.render(w, "page", st)
}

func (s *server) config(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.render(w, "config-page", s.configView())
}

// configView is the Config overview. The caller must hold s.mu.
func (s *server) configView() configView {
	return configView{Release: s.releaseView(), Entries: []configEntry{{
		Title:       "Configuration files",
		Description: "Edit the open project's folio.yml, its _brand.yml and its preview stylesheets, and folio's own config.cue.",
		Href:        "/config/files",
	}, {
		Title:       "Copyedit: Editing tasks",
		Description: "Write the prompts the copyedit tab offers.",
		Href:        "/config/copyedit",
	}, {
		Title:       "Copyedit: API connections",
		Description: "Name the models the editing tasks are run on.",
		Href:        "/config/connections",
	}, {
		Title:       "External editor",
		Description: "Choose the editor the top bar's Editor button opens the project in, and the one images open in.",
		Href:        "/config/editor",
	}, {
		Title:       "Comments: Your name",
		Description: "Set the name the comments and replies you write are signed with.",
		Href:        "/config/user",
	}}}
}

// cssFileParam validates a requested stylesheet name against the ones that
// exist, falling back to the active stylesheet when the request names none
// or an unknown one. The caller must hold s.mu.
func (s *server) cssFileParam(name string) string {
	if name != "" && slices.Contains(s.cssFiles(), name) {
		return name
	}
	return s.activeCSS()
}

// setActiveCSSHandler remembers which stylesheet the live preview shows.
// It is posted by the dropdown above the preview whenever the user
// switches stylesheets.
func (s *server) setActiveCSSHandler(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.ParseForm()
	if err := s.setActiveCSS(r.FormValue("file")); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) previewStylesheet(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "text/css")
	// The stylesheet changes underfoot, so a stale browser copy reads like a lost save.
	w.Header().Set("Cache-Control", "no-store")
	file := s.cssFileParam(r.URL.Query().Get("file"))
	fmt.Fprint(w, s.loadCSS(file))
}

func (s *server) open(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.openProject(w, strings.TrimSpace(r.FormValue("path"))); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

// openProject switches to the project at dir and renders it for the #main
// swap. Nothing is written when it fails, so the caller can still answer
// with the error. The caller must hold s.mu.
func (s *server) openProject(w http.ResponseWriter, dir string) error {
	if err := s.setRoot(dir); err != nil {
		return err
	}
	s.rememberFP()
	st, err := s.load()
	if err != nil {
		return err
	}
	s.rebaseOnState(st)
	s.render(w, "main", st)
	// The top bar is not reached by the #main swap, so the parts of it
	// that describe the project just opened are sent out of band: the
	// external editor button and the title beside the Open button. The
	// render and Git panes stand in the dock, which comes with #main.
	fmt.Fprint(w, `<div hx-swap-oob="innerHTML:#editor-panel">`)
	s.render(w, "external-editor", st)
	fmt.Fprint(w, `</div>`)
	fmt.Fprint(w, `<div hx-swap-oob="innerHTML:#open-panel">`)
	s.render(w, "open-form", st)
	fmt.Fprint(w, `</div>`)
	return nil
}

// setRoot switches to the project at dir, which must name an existing
// directory. The caller must hold s.mu (or not be serving yet).
func (s *server) setRoot(dir string) error {
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	fi, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", root)
	}
	s.root = root
	s.mediaFP = "" // the page that opens it fetches its images anyway
	s.rememberRoot(root)
	// The editor pane is replaced along with the project, so whatever text
	// it held belongs to the project being left.
	s.forgetBase()
	return nil
}

func (s *server) treeHandler(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renderTree(w, "")
}

// renderTree renders the tree fragment, prefixed with an error banner if
// msg is non-empty. The caller must hold s.mu.
func (s *server) renderTree(w http.ResponseWriter, msg string) {
	s.rememberFP()
	st, err := s.load()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if st.Tree == nil {
		http.Error(w, "no project open", http.StatusBadRequest)
		return
	}
	st.Error = msg
	s.render(w, "treewrap", st)
}

// watch is polled by the client. It re-renders the tree only when the
// project changed on disk outside the sorter; 204 tells htmx to leave the
// page alone.
//
// An image that changed on disk -- saved by the image editor the preview
// opens it in, most likely -- is announced with the mediaChangedEvent
// header, which htmx raises as an event whether or not the tree is
// swapped; app.js answers it by fetching the preview's images again. The
// first poll after the app starts only takes note of the images as they
// are: the page load has just fetched them.
func (s *server) watch(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	tree, media := fingerprints(s.root)
	if media != s.mediaFP {
		if s.mediaFP != "" {
			w.Header().Set("HX-Trigger", mediaChangedEvent)
		}
		s.mediaFP = media
	}
	if tree == s.fp && strings.Join(s.changedFiles(), "\x00") == s.changedFP {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.renderTree(w, "")
}

// mediaChangedEvent is the event /watch raises in the browser when an
// image in the project changed on disk.
const mediaChangedEvent = "folio-media-changed"

// apply runs op on a freshly loaded tree and responds with the updated
// tree. Errors from op appear as a banner above the (reverted) tree.
func (s *server) apply(w http.ResponseWriter, op func(*project.Tree) error) {
	tree, err := project.Load(s.root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := op(tree); err != nil {
		s.renderTree(w, err.Error())
		return
	}
	s.renderTree(w, "")
}

// move drags a page to another place in the tree — including into another
// book, which renames its file on disk.
//
// The editor keeps the page it has open under the path the file had when
// it was opened, and that path is what autosave posts to. A move that
// renames the file out from under an open editor therefore has to tell the
// editor where its page went; otherwise every autosave from then on lands
// on a path that no longer exists, every edit made after the move is lost
// with the pane, and the only sign of it is the small "Save failed" beside
// the heading. The renames Move reports are what the new path is followed
// through — the moved page itself, and any page below it when a whole
// section moved.
func (s *server) move(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pos, err := strconv.Atoi(r.FormValue("pos"))
	if err != nil {
		http.Error(w, "bad pos", http.StatusBadRequest)
		return
	}
	// The page the editor has open, as it stands before the move. The
	// browser sends it along; the page this project last opened is the
	// fallback for a client that does not.
	open := r.FormValue("open")
	if open == "" {
		open = s.prefsFor(s.root).Page
	}

	var renames []project.Rename
	s.apply(w, func(t *project.Tree) error {
		var err error
		renames, err = t.Move(r.FormValue("src"), r.FormValue("parent"), pos)
		return err
	})

	// Renames may have happened even when Move then failed part-way, so
	// the editor is re-pointed on what actually moved rather than on
	// whether the whole move succeeded.
	s.repoint(w, open, renames)
}

// repoint follows the page the editor has open, open, through renames and,
// if it moved, re-points the editor at its new path. The caller must hold
// s.mu.
func (s *server) repoint(w http.ResponseWriter, open string, renames []project.Rename) {
	if open == "" || len(renames) == 0 {
		return
	}
	moved := project.Remap(renames, open)
	if moved == open {
		return
	}
	s.rememberPage(moved)
	// The editor's text did not change with the rename, only where it
	// belongs, so the text a save is replayed against follows the file.
	if s.base.path == open {
		s.base.path = moved
	}
	s.renderPathOOB(w, moved)
}

// rename gives a page a new file name in the directory it is in. The
// editor's heading offers it for the page the editor has open, so the
// editor is re-pointed at the new path the same way a move re-points it.
func (s *server) rename(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel := r.FormValue("path")
	open := r.FormValue("open")
	if open == "" {
		open = s.prefsFor(s.root).Page
	}
	var renames []project.Rename
	s.apply(w, func(t *project.Tree) error {
		var err error
		renames, err = t.RenamePage(rel, r.FormValue("name"))
		return err
	})
	s.repoint(w, open, renames)
}

// renderPathOOB re-points the open editor at rel: the hidden field
// autosave posts and the Reload button reads, and the heading above it. The editor's text is deliberately left alone — it
// holds edits that are not on disk yet, and this response exists to get
// them saved, not to discard them. The caller must hold s.mu.
func (s *server) renderPathOOB(w http.ResponseWriter, rel string) {
	title := rel
	if abs, err := s.resolvePath(rel); err == nil {
		if body, err := os.ReadFile(abs); err == nil {
			title = project.ParseFrontmatter(body).Title
		}
	}
	s.render(w, "content-path-oob", struct{ Title, Path string }{title, rel})
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := r.FormValue("name")
	if name == "" {
		name = r.Header.Get("HX-Prompt") // per-node ＋ button
	}
	// The top-bar form inserts after the page selected in the tree (its
	// path travels as "after"); the per-node ＋ button appends a child to
	// its parent instead.
	parent, after := r.FormValue("parent"), r.FormValue("after")
	s.apply(w, func(t *project.Tree) error {
		var err error
		if parent == "" && after != "" {
			_, err = t.CreatePageAfter(after, name)
		} else {
			_, err = t.CreatePage(parent, name)
		}
		return err
	})
}

func (s *server) delete(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel := r.FormValue("path")
	s.apply(w, func(t *project.Tree) error {
		if err := t.DeletePage(rel); err != nil {
			return err
		}
		s.forgetPage(rel)
		// A page in the trash is no longer the one the editor holds.
		if s.base.path == rel {
			s.forgetBase()
		}
		return nil
	})
}

// resolvePath validates rel as a page path relative to the open project and
// returns its absolute location on disk. The caller must hold s.mu.
func (s *server) resolvePath(rel string) (string, error) {
	if s.root == "" {
		return "", fmt.Errorf("no project open")
	}
	if !safeRel(rel) {
		return "", fmt.Errorf("invalid path")
	}
	return filepath.Join(s.root, filepath.FromSlash(rel)), nil
}

// safeRel reports whether a path that came from the browser is one the app
// may resolve: relative, written the one way it cleans to, and not reaching
// above the directory it is joined to.
func safeRel(rel string) bool {
	clean := path.Clean(rel)
	return clean == rel && !path.IsAbs(rel) && !strings.HasPrefix(rel, "..")
}

// mediaExts are the file types /media serves. The route exists so that the
// preview can show a page's images; keeping it to what an <img> displays
// stops it from becoming a reader for the rest of the project.
var mediaExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".webp": true, ".avif": true, ".svg": true,
}

// media serves an image out of the open project. The preview rewrites the
// image paths of a page to this route: the pages address their media
// website-absolute (`/assets/images/x.png`, relative to the project root,
// which is what makes the flattened book render), and the browser has no
// other way to reach a file on disk.
func (s *server) media(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", mediaPolicy)
	s.mu.Lock()
	defer s.mu.Unlock()
	rel := r.PathValue("path")
	abs, err := s.resolvePath(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !mediaExts[strings.ToLower(path.Ext(rel))] || !isRegularFile(abs) {
		s.servePlaceholder(w, r)
		return
	}
	http.ServeFile(w, r, abs)
}

// servePlaceholder answers a /media request whose path names no image file
// of the project -- a link to a file that is missing, or to a file that is
// not an image -- with the project's placeholder image,
// /assets/static/_placeholder.svg, so that the preview shows where the
// image goes instead of the browser's broken-image icon. A project without
// a placeholder gets the one built into the app. It is never cached: the
// preview asks again once the image turns up (the watch's media
// fingerprint moves), and the answer then must be the image.
// The caller must hold s.mu.
func (s *server) servePlaceholder(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Qm-Placeholder", "true")
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write(svgimage.Placeholder(s.root))
}

// isRegularFile reports whether abs is a file, not a directory or nothing.
func isRegularFile(abs string) bool {
	info, err := os.Stat(abs)
	return err == nil && info.Mode().IsRegular()
}

func (s *server) content(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel := r.URL.Query().Get("path")
	abs, err := s.resolvePath(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	body, err := os.ReadFile(abs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	title := project.ParseFrontmatter(body).Title
	// Opening a page is what makes it the one to come back to, and its
	// text on disk is what the editor now works from.
	s.rememberPage(rel)
	s.rebaseOn(rel, body)
	s.render(w, "content", contentView{
		Title:         title,
		Path:          rel,
		Body:          string(body),
		CSSFiles:      s.cssFiles(),
		ActiveCSS:     s.activeCSS(),
		CalloutTitles: s.calloutTitlesJSON(),
		TodoPattern:   s.todoPattern(),
		Variables:     s.variablesJSON(rel),
		Lang:          s.projectLang(),
		Copyedit:      s.copyeditPaneView(),
	})
	// The reload button also refreshes the tree: outside edits may have
	// changed titles or the chapter order.
	if r.URL.Query().Get("reload") != "" {
		s.renderTreeOOB(w)
	}
}

// save writes the edited body back to an existing page. The editor pane is
// left untouched so autosave never steals the cursor; only the heading is
// updated out of band, plus the tree if the title changed.
//
// The text arriving here was typed on top of the page as it stood when the
// editor opened it, and the tree may have written to the same file since:
// every move and create renumbers a sibling group's `order:`. Writing the
// editor's text out as it stands would undo that — drag a chapter into another book, type one
// character, and the move is back where it started. So the edit is replayed
// onto what the tree wrote rather than laid over it (see project.Rebase),
// and a change to the file that the tree cannot account for is answered as
// a conflict instead of being overwritten.
func (s *server) save(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rel := r.FormValue("path")
	abs, err := s.resolvePath(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	old, err := os.ReadFile(abs)
	if err != nil {
		http.Error(w, "no such page", http.StatusBadRequest)
		return
	}
	// The editor hands back LF whatever the file had; a page checked out
	// with CRLF keeps it, or Git sees every line as changed (issue #129).
	posted := project.MatchNewlines([]byte(r.FormValue("body")), old)
	body := posted
	// force is the user answering a conflict with "mine wins". It is the
	// only way past the check, and it has to be asked for.
	if r.FormValue("force") == "" && s.base.path == rel && s.base.body != nil {
		res, ok := project.Rebase(posted, s.base.body, old)
		if !ok {
			http.Error(w, "the file changed on disk since this page was opened", http.StatusConflict)
			return
		}
		body = res.Body
		// The editor still shows the text from before the replay. Telling
		// it what was put back is what lets it say so, rather than leave
		// the user looking at an order the file no longer has.
		if res.OrderChanged {
			w.Header().Set("HX-Trigger", rebaseEvent(res))
		}
	}
	if err := os.WriteFile(abs, body, 0o644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// The editor keeps the text it posted, not the text that was written,
	// so that is what the next save is replayed against. A replay that had
	// to put something back therefore does so again on every save, which
	// costs nothing and keeps the file right until the pane is reloaded.
	s.rebaseOn(rel, posted)
	// The page just changed under the search index, which the fingerprint
	// alone may not show: an edit that keeps the page's size within one
	// mtime tick hashes to what it replaced.
	s.index.expire()
	title := project.ParseFrontmatter(body).Title
	fmt.Fprint(w, `<h2 class="content-title" id="content-title" hx-swap-oob="true">`)
	s.render(w, "content-heading", struct{ Title, Path string }{title, rel})
	fmt.Fprint(w, `</h2>`)
	// The tree shows the title, the page's status flags and what is wrong
	// with its source, and leaves hidden pages out, so a save that changes
	// any of them has to refresh it.
	if title != project.ParseFrontmatter(old).Title ||
		project.IsHidden(body) != project.IsHidden(old) ||
		project.SourceProblem(body) != project.SourceProblem(old) ||
		!slices.Equal(project.PageFlags(body), project.PageFlags(old)) {
		s.renderTreeOOB(w)
	}
	// Our own write must not look like an outside change to /watch.
	s.rememberFP()
}

// rebaseEvent spells a replay out as the htmx event the editor listens
// for, so that the pane can report what the save had to put back.
func rebaseEvent(res project.Rebased) string {
	b, err := json.Marshal(map[string]any{
		"folio:rebased": map[string]any{
			"order": res.OrderChanged,
		},
	})
	if err != nil {
		return ""
	}
	return string(b)
}

// formValues reads the render panel's form into the given preferences,
// replacing their render selection and leaving everything else the project
// remembers — the open page — alone. The audience boxes of a topic are
// named "profile.<topic>" so that each topic keeps its own set.
func formValues(p projectPrefs, form map[string][]string, root string) projectPrefs {
	p.Topics = form["book"]
	p.Formats = form["format"]
	p.Draft = len(form["draft"]) > 0
	p.Audiences = map[string][]string{}
	var topics []string
	if cfg, err := config.Load(root); err == nil {
		topics = cfg.Books()
	}
	for _, t := range topics {
		if sel := form["profile."+t]; len(sel) > 0 {
			p.Audiences[t] = sel
		} else {
			// An empty entry is a real choice and must not fall back to
			// "every audience the topic declares".
			p.Audiences[t] = []string{}
		}
	}
	return p
}

// selectRender remembers the render selection without starting anything.
// The panel posts here on every change, so the choice survives a restart
// even if the user never presses Render.
func (s *server) selectRender(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == "" {
		http.Error(w, "no project open", http.StatusBadRequest)
		return
	}
	r.ParseForm()
	s.cfg.Projects[s.root] = formValues(s.prefsFor(s.root), r.Form, s.root)
	s.saveConfig()
	w.WriteHeader(http.StatusNoContent)
}

// startRender saves the selection and kicks off the background render,
// answering with the log panel that polls /render/status for progress.
func (s *server) startRender(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == "" {
		http.Error(w, "no project open", http.StatusBadRequest)
		return
	}
	r.ParseForm()
	prefs := formValues(s.prefsFor(s.root), r.Form, s.root)
	s.cfg.Projects[s.root] = prefs
	s.saveConfig()

	switch {
	case len(prefs.Topics) == 0:
		s.renderLog(w, jobState{Lines: []string{"select at least one topic to render"}, Failed: true})
		return
	case len(prefs.Formats) == 0:
		s.renderLog(w, jobState{Lines: []string{"select at least one output format"}, Failed: true})
		return
	}

	sels, err := s.selections(prefs)
	if err != nil {
		s.renderLog(w, jobState{Lines: []string{err.Error()}, Failed: true})
		return
	}
	opts := build.Options{Selections: sels}
	if !s.job.start(func(logf func(string, ...any)) error { return build.Run(opts, logf) }) {
		s.renderLog(w, s.job.state())
		return
	}
	s.renderLog(w, s.job.state())
}

// selections turns the panel's choice into the renders to run.
//
// The panel's per-topic audiences cannot go into one matrix request — that
// would apply every topic's audiences to every other topic — so documents
// are expanded per topic. A website covers every selected topic at once,
// so it is expanded once, for the audiences any selected topic has ticked.
func (s *server) selections(prefs projectPrefs) ([]config.Selection, error) {
	cfg, err := config.Load(s.root)
	if err != nil {
		return nil, err
	}
	cfg.CalloutTitles, cfg.Strings, cfg.TodoMarks = s.cfg.Callouts, s.cfg.Strings, s.cfg.Todos
	cfg.UserBrand = userBrandIn(s.configFile)
	var docs, webs []string
	for _, f := range prefs.Formats {
		if fm, ok := cfg.Formats.Get(f); ok && fm.IsWeb() {
			webs = append(webs, f)
		} else {
			docs = append(docs, f)
		}
	}
	var sels []config.Selection
	var webAudiences []string
	for _, t := range prefs.Topics {
		auds := prefs.audiencesFor(t, cfg.AudiencesOf(t))
		for _, a := range auds {
			if !slices.Contains(webAudiences, a) {
				webAudiences = append(webAudiences, a)
			}
		}
		if len(docs) == 0 || len(auds) == 0 {
			continue
		}
		part, err := cfg.Expand(config.Request{Topics: []string{t}, Formats: docs, Audiences: auds, Draft: prefs.Draft})
		if err != nil {
			continue // this topic takes no part in the ticked formats
		}
		sels = append(sels, part...)
	}
	if len(webs) > 0 && len(webAudiences) > 0 {
		part, err := cfg.Expand(config.Request{Topics: prefs.Topics, Formats: webs, Audiences: webAudiences, Draft: prefs.Draft})
		if err == nil {
			sels = append(part, sels...)
		}
	}
	if len(sels) == 0 {
		return nil, fmt.Errorf("the selection matches no topic × format × audience combination")
	}
	return sels, nil
}

// renderStatus is polled by the log panel while a render runs.
func (s *server) renderStatus(w http.ResponseWriter, r *http.Request) {
	s.renderLog(w, s.job.state())
}

func (s *server) renderLog(w http.ResponseWriter, st jobState) {
	s.render(w, "render-log", st)
}

// renderTreeOOB appends an out-of-band refresh of the tree pane to the
// response. The caller must hold s.mu.
func (s *server) renderTreeOOB(w http.ResponseWriter) {
	s.rememberFP()
	if st, err := s.load(); err == nil && st.Tree != nil {
		fmt.Fprint(w, `<div hx-swap-oob="innerHTML:#tree">`)
		s.render(w, "treewrap", st)
		fmt.Fprint(w, `</div>`)
	}
}
