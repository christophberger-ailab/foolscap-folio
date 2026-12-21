# Foolscap Folio: Build and Manage Technical Documentation

Foolscap Folio turns a tree of pages in extended Markdown into a website, Word documents and PDFs. 

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/images/folio_web_dark.png">
  <img alt="folio web" src="./docs/images/folio_web.png">
</picture>

## The longer description

- **One tree, many outputs.** The folder structure and the `order:` front matter of the pages decide the order and the nesting of every output. A website, a DOCX and a PDF all come from the same pages, with the headings kept as you wrote them.

- **A three-axis render matrix.** A render is addressed by *topic* (what), *format* (how) and *audience* (for whom). One file, `folio.yml`, declares them; `folio render` builds any part of the matrix, and `folio web` does the same from a panel.
- **Conditional content.** A block or span can be marked for a format (`explanation`) or an audience (`admin`); a render keeps only what the selection shows.
- **Editing helpers.** A linter for unclosed block fences, stray h1 headings and cross-references that cannot work, also as a pane of the web UI, and a local web UI for reordering pages by drag and drop, editing them, copyediting them with an LLM, and rendering.
- **Migration.** `folio migrate` writes `folio.yml` from an older Quarto setup (`_quarto.yml` and its profiles).

## Install

On Windows, the easiest way is the setup program: download `folio_<version>_windows_setup.exe` from the latest [release](../../releases/latest), double-click it and follow the steps. It needs no administrator rights, puts `folio` on your `PATH`, and adds **Foolscap Folio** to the Start menu, which starts `folio web --browser`: the app opens in your browser, and the console window beside it, minimized to the taskbar, stops folio web when you close it. 

Or, in a terminal, with winget, which comes with Windows 10 and 11:

```sh
winget install ChristophBerger.FoolscapFolio
```

**NOTE: winget does not work right now, as the project has not been signed and submitted to Windows Package Manager yet.**

[packaging/windows](packaging/windows/README.md) has the details.

With a package manager:

```sh
brew install christophberger-ailab/tap/folio          # macOS and Linux (Homebrew)
scoop bucket add folio https://github.com/christophberger-ailab/scoop-bucket
scoop install folio                                   # Windows (Scoop)
```

On Linux, each [release](../../releases) also carries `.deb`, `.rpm`, `.apk` and Arch (`.pkg.tar.zst`) packages for amd64 and arm64; install the one for your system with `apt install ./folio_….deb`, `dnf install ./folio_….rpm`, `apk add --allow-untrusted ./folio_….apk` or `pacman -U ./folio_….pkg.tar.zst`. A folio installed this way is updated by its package manager (`brew upgrade folio`, `scoop update folio`, `winget upgrade --id ChristophBerger.FoolscapFolio`, …); `folio upgrade` points there rather than replacing a file the package manager owns.

Or by hand: pre-built binaries for Linux, macOS and Windows (amd64 and arm64) are attached to each release. Download, unpack, put `folio` on your `PATH`.

On macOS, a binary downloaded with a browser is quarantined, and Gatekeeper refuses to start it because it is not notarized. Clear the flag once after unpacking:

```sh
xattr -d com.apple.quarantine folio
```

Archives fetched with `curl` and updates installed by `folio upgrade` are not quarantined.

To build from source, with Go 1.27 or newer:

```sh
go install github.com/christophberger-ailab/foolscap-folio/cmd/folio@latest
```

or, from a repo clone:

```sh
go build ./cmd/folio
```

The binary is self-contained: the web UI's templates and assets, the website's stylesheet and script, and the PDF's default fonts are embedded. No external tool is needed. Optionally, `trash` is preferred by the deleting commands over permanent removal.

## Usage

```
folio <object> <subcommand> [flags] [args]
```

Global flags apply to every command:

| flag              | env          | default | meaning                   |
| ----------------- | ------------ | ------- | ------------------------- |
| `--project`, `-p` | `QM_PROJECT` | `.`     | path to the document tree |

### Commands

| command                                    | what it does                                                                                        |
| ------------------------------------------ | --------------------------------------------------------------------------------------------------- |
| `folio render [<topic>…]`                  | render the project's topic × format × audience matrix                                               |
| `folio publish <destination>…`            | copy the rendered output to the named destinations of `folio.yml` (a folder, or a folder over SSH) |
| `folio init`                               | write a starter `folio.yml` and `_brand.yml` into a Markdown tree, or start a new project (`--demo`: the demo project) in an empty folder |
| `folio migrate`                            | write `folio.yml` from the project's old `_quarto*.yml` files                                       |
| `folio lint [<topic>]`                     | check the sources: unclosed `:::` fences, stray h1 headings, references to nothing                 |
| `folio web [<path>]`                       | serve the local sorting, editing and rendering UI                                                   |
| `folio preview [<path>]`                   | serve the website and update it live as pages change                                                |
| `folio upgrade` (alias `folio update`)     | install the newest release of folio in place of the running binary                                  |

Every command takes `--help`.

#### `folio render`

```sh
folio render                              # every combination the project declares
folio render onboarding operations         # those two topics, all their formats
folio render --format handout             # handouts only
folio render --audience admin --clean     # the admin variants, from scratch
folio render --dry-run                    # print what would be written, write nothing
folio render --draft                      # a draft for review: todos, comments, reviews shown
```

Positional arguments name topics and are added to `--topic`. `--topic`, `--format` and `--audience` take comma-separated lists; a name `folio.yml` does not define is an error. Without them every topic, format and audience the project offers is rendered, cut down to what each topic and format declares (see [`folio.yml`](#folioyml)).

A **website** format covers all selected topics in one site, one site per selected audience. A **document** format (DOCX, PDF) is written per topic and audience. The topic `all` has no folder: `--topic=all` selects every topic, and a topic `all` declared in `folio.yml` puts every topic into the websites it takes part in (with `formats` listing `website`), whatever the topics restrict themselves to. A **bundle** (`bundles:` in `folio.yml`) renders several topics as one: a DOCX or PDF with each topic as a volume, and a website of those topics alone. It is named like a topic, so `folio render superguide` renders the bundle `superguide` alone, and a render of everything renders the bundles too. A failing combination does not stop the others; the command reports how many failed and exits non-zero. `--clean` empties each selected format's output directory once, before the first render; it refuses a directory that is not below the output directory. `--dry-run` prints the files that would be written.

A page whose front matter says `draft: true` is left out of a render. `--draft` renders a draft for the people who review the text instead, in every format. It keeps the draft pages and shows what the pages still need:

- Every `==TODO==` is a TODO marker. One inside an HTML comment is an outlined marker, with the comment as its tooltip on the website and as a Word comment in DOCX.
- A comment (`<!-- << The comment -->passage<!-- >> -->`) highlights its passage and shows the comment and its replies, each with its author and date, beside it. On the website and in the PDF they stand in the right margin, and the PDF's text column is narrower for them. In DOCX each comment is a Word comment on its passage.
- Below a page's title, `new: true` (or `status: new`) shows 🆕, and `review:` shows a box with "Review: " and its text, or "Needs review" for `review: true`.
- A page with `bookmarked: true` (the 🔖 button in `folio web`) shows 🔖 in the top right corner of the page its title is on.
- A stray h1 heading gets a warning box right above it.

A page has one h1, its first heading. A second h1 would sit beside the page's title and throw the numbering of what follows off, so every render (and `folio preview`) warns about each stray h1, and `folio lint` reports it with its line. A content div (`::: explanation`, `::: tutorial`) may repeat the page's h1, since a render keeps only one of them.

#### `folio web`

```sh
folio web                    # serve the project at --project on localhost:8199,
                          # or the next free port up if that one is taken
folio web ../handbook        # serve that project instead
folio web --addr localhost:9000  # listen elsewhere
folio web --browser          # and open it in the default browser
```

A project can name its own address in its `folio.yml` (`baseurl` and `port` under `web:`, see [`folio.yml`](#folioyml)); `--addr` still wins over it. Only `--addr` can make it reachable from other machines: a `baseurl` other than `localhost` or a loopback address is ignored with a warning, for `folio preview` too.

The link `folio web` prints at start carries a token that signs the browser in to this run; requests without it, or for a host name that is not this machine's, are refused. Started from the Windows Start menu, the browser is signed in by itself; if it later says it is not, starting Foolscap Folio there again opens a signed-in tab. With `--addr :9000`, whoever has the link can edit files and run commands on your machine, over an unencrypted connection.

The UI shows the project's page tree, reorders pages by drag and drop (which rewrites the `order:` front matter and renames files, and leaves the page's headings alone), creates (from a template marked `status: new`), edits and deletes pages with a live Markdown preview, searches the whole project, and runs renders in the background from the same flow `folio render` uses. The render selection and the page last open are remembered per project in the settings file (below).

A ```` ```{mermaid} ```` block is drawn in the preview as it is in a render: the server draws it with the same renderer and the preview shows the diagram, so it looks as it does on the website. A plain ```` ```mermaid ```` block stays code, as in a render.

A page marked `draft: true` in its front matter is greyed out in the tree: it is there, but it is not part of what a render publishes yet. A few front matter keys of folio's own mark a page in the tree: `status: new` shows 🆕, `status: deprecated` (or `obsolete`, or `old`) shows 🗑️, `status: wip` shows ✒️ (work in progress), `review: "what to review"` shows 👀 with the text as its tooltip, and `hide: true` leaves the page out of the tree. A `==TODO==` anywhere in the page, `<!-- ==TODO== -->` included, shows 🚧. In a Git working tree, a page changed since the last commit shows an asterisk after its title. A page with unclosed `:::` fences or a stray h1 heading has its title in orange; hovering it says what is wrong. The tree updates as soon as the page is saved. The 🔖 button above the editor bookmarks the open page (`bookmarked: true` in its front matter): the tree shows 🔖 beside it, and the Bookmarks pane, which joins the dock with the first bookmark, lists every bookmarked page for opening with a click. The Lint pane, which joins the dock with the first finding, lists what `folio lint` finds in the whole project; a click on a finding opens its page at its line. It lints again every 10 seconds (`lint: interval:` in config.cue; `0` lints only when the pane comes into view), and while there are findings its tab carries a red bullet, as the Comments tab does. The Publish pane copies the output to the destinations of `folio.yml` (see [`folio publish`](#folio-publish)). The Scratchpad pane collects text pasted into it, one editable entry per paste, each removed with its 🗑️; the entries live in the browser tab alone, outlive a trip to the Config page, and go when the tab is closed. A new page is created as `name/index.md`, its folder name being the typed name in lower case with dashes for spaces, and starts with `status: new` and an `::: explanation` div headed by the name as typed, as a level-1 heading (`# Map view` in `map-view/index.md`). A page written for one audience — a built-in target-group suffix on its name or on a folder above it — is previewed inside that audience's div, the way the flattener wraps it, so the custom preview stylesheet tints and marks the whole page just as it marks such a block written into the page by hand. The preview shows `{{name}}` and `{{< var name >}}` with their values, from folio.yml (for the page's topic) and `_variables.yml`, as a render resolves them.

Beside the editor sit the Markdown preview and a copyedit pane. The *Preview* and *Copyedit* buttons show and hide each on its own; with both shown they stand side by side, a pane's head dragged onto the other swaps them, and every divider can be dragged to resize. The copyedit pane lists the editing tasks configured under *Config → Copyedit: Editing tasks* — each one a prompt with a title, "Passive voice", "Shorten sentences". Clicking one sends the text the editor holds, unsaved edits and all, to the model selected in the pane's dropdown, and answers with a list of suggestions: what to change, what to put there instead, and why. Each suggestion's passage is highlighted in the editor, and clicking the suggestion scrolls to it; a Back button returns to the task list and takes the highlights off the text.

Several tasks can be ticked and run together, with a *Select all* box above the list for the whole set or none of it. The ticks are a setting, not something the browser holds, so a selection stays as you move from page to page and across restarts. By default the ticked tasks go to the model in one call, which sends the page once instead of once per task — the page is the bulk of what a run costs — and the findings come back grouped by task, with a chip per task to narrow the list. Only the tasks you tick are ever sent.

*Config → Copyedit: Editing tasks* can switch that to one call per ticked task instead. The page sits in the cached part of a request, so from the second call on a provider that caches serves it rather than charging for it again; what the two ways really differ in is the answer, since a model given one task at a time attends to it fully where several in one call are answered in one list. Which reads better depends on the model and the tasks, so the setting is there to be tried both ways — each list of suggestions says which way produced it.

Each suggestion carries two buttons. **Apply** writes the replacement into the page at the highlight, so a passage that moved under an edit made since the run is still the one replaced; it is written through the editor like a typed change, so the autosave takes it to disk, the preview follows, and the editor's own undo takes it back. **Done** is for a suggestion carried out by hand: it takes the entry out of use and the highlight off the text. Suggestions with no replacement, and those whose passage could not be found, offer Done alone.

The models are configured under *Config → Copyedit: API connections*: any number of them, each naming how the model is reached. Two of the three kinds are endpoints — Anthropic (`<base URL>/messages`) or OpenAI-compatible (`<base URL>/chat/completions`, which is what OpenAI, Ollama, LM Studio and OpenRouter all speak) — and take a base URL, the model, and the key. A local model usually needs no key.

The third is **GitHub Copilot**, which is not an endpoint at all: folio runs the GitHub Copilot CLI as a child process and talks to it over its own protocol. It must be installed and on your `PATH` (or named by `COPILOT_CLI_PATH`) and signed in — running `copilot` once is enough to check. A connection of this kind is therefore a name and a model and nothing else: no base URL, since the CLI knows where GitHub is, and no key, since a run is made as whoever the CLI is signed in as. The form hides the base URL and key fields while GitHub Copilot is the API chosen, and shows them again for the other two. The model is one the CLI offers, `gpt-5.4` or `claude-sonnet-5`; `copilot --help` lists them. Copilot is an agent that reads files and edits repositories, and a copyedit run wants none of that, so the session folio opens has no tools at all, a system message that replaces the CLI's coding persona with the copyediting instruction, and an empty scratch directory to sit in: it can read the page it is sent and nothing else on the machine. The price is the process — a second or so of startup per call, which in per-task mode is per task.

The tasks and the connections are stored in the settings file (below), readable by its owner alone since it holds the keys, and a stored key is never sent back to the browser.

The top bar names the open project by the `title` in its folio.yml, or by its folder name. The Open button beside it shows a folder dialog that starts where the last project was opened from (the current directory the first time), marks the folders that are projects, offers the ten projects opened before, and takes a typed or pasted path. Its From a repository button clones a Git repository and opens it, on the branch and at the folder in it you name if the book is not at the top of the default branch; the clone goes into folio's data folder (`%LOCALAPPDATA%\folio\repositories`, `~/Library/Application Support/folio/repositories`, or `~/.local/share/folio/repositories`) unless you name another, and cloning the same repository again opens the clone already there; signing in to GitHub, GitLab or Microsoft (for Azure DevOps) there, with a code entered on the host's own sign-in page, lets folio clone private repositories and push and sync without git credentials set up beforehand. Signed in, the URL field offers your repositories to pick from: on GitHub your own, your collaborations and your organizations', on GitLab the projects you are a member of, on Azure DevOps those of every organization you belong to. GitLab's and Microsoft's tokens run out within hours; folio renews them with the refresh token they came with before a clone, push or sync, so you stay signed in. `FOLIO_GITLAB_URL` points the GitLab sign-in at a GitLab of your own (it needs an OAuth app there, named by `FOLIO_GITLAB_CLIENT_ID`). On a computer without git, folio clones by itself, so a book can be loaded from a repository without installing anything first, and the Git pane works too. For Azure DevOps, GitLab and other hosts, the form takes a personal access token instead, which folio sends to that host alone and keeps for push and sync. Started in a folder without a folio.yml, as from the Start menu, folio web opens no project until you pick one. Reload, to the right of Open, reads the open page and the tree from disk again. Beside the editor, a dock holds the panes as tabs: Preview, Copyedit, Comments, Render, Git, and Help. Drag a tab onto another group's tabs to move it, or onto a group's edge to put the panes side by side or stacked, as with editor tabs in VS Code; a tab's ✕ closes a pane and the Panes menu in the top bar brings it back. The layout is remembered. The Comments pane lists the page's comments with their replies and jumps to each in the editor; your own comments and replies are edited right in the pane, and new replies written there, without touching the markers in the page. The Git pane lists the changes since the last commit, stages and unstages them file by file or all at once, commits them, and pushes the branch; the commit message you type stays in its field through staging, pushing and the rest until a commit goes through. Sync fetches from the remote, takes in its new commits, and pushes the branch's own; when both sides have new commits it merges them, as `git pull` would, but a merge with conflicts is never started: Sync names the conflicting files and leaves the branch for a terminal. It never overwrites an uncommitted edit. Refresh only reads the working tree again and does not contact the remote. Clicking a path shows that file's diff, coloured line by line, with a button that opens the file in the editor. The pane covers the whole repository, so a project kept in a subdirectory of a larger one is managed just the same. It runs the `git` command, so the repository's hooks, credential helpers and config apply as they do in a terminal. Without git installed, folio does the same through go-git: status, diffs, staging, commits under the author in Git's configuration, push and sync, with the sign-in or token for the host and the proxy the clone was made through; hooks, signing and credential helpers do not apply then, and Sync does not merge a branch that has diverged but leaves it to git.

The Editor button opens the project, and the page open in the app, in an external editor — for `folio.yml`, stylesheets, and whatever else the app does not edit. *Config → External editor* sets the command line it runs, with `{root}` for the project directory and `{file}` for the page; the default is VS Code's `code {root} --goto {file}`, and the page offers ready-made lines for VSCodium and a few others. With no page open, the `{file}` argument and an option right before it are left out.

Clicking an image in the preview shows it at full size, as on the website. An SVG image or a Mermaid diagram opens at the size it has on the page and can be zoomed and panned, on the website and in the preview: with the buttons in the top right corner, with a pinch on the trackpad (or Ctrl/⌘ and the mouse wheel), with two fingers on the trackpad or the wheel to pan, by dragging, or with `+`, `-`, `0` and the arrow keys. A click beside it or Escape closes it.

Double-clicking an image in the preview opens the image's file in an image editor, which the same config page sets: by default the program the system opens the file with, or GIMP, Krita, Inkscape, or any other command with `{file}` for the image. When the editor saves, the preview shows the new version within a couple of seconds, without a reload.

A table in the preview is edited where it is seen: a right-click on a cell opens a menu that inserts, moves and deletes rows and columns, and a double-click edits the cell's Markdown in a field over it. Each edit rewrites the table's source in the editor, columns lined up and alignments kept, as one change the editor's undo takes back.

#### `folio publish`

```sh
folio publish MyLocalFolder MySite        # publish to those two destinations
```

`folio.yml` names the destinations under `publish`, each by a name you pick:

```yaml
publish:
  MyLocalFolder:
    type: folder
    path: /mnt/share/handbook
    formats:
      - pdf
      - docx
  MySite:
    type: ssh
    host: me@example.com
    path: /var/www/handbook
    formats:
      - web
```

A `folder` destination is a local folder; a relative `path` is relative to the project. An `ssh` destination is a folder on a host that `ssh` reaches: `host` is what you would type after `ssh` (`me@example.com`, or an alias from `~/.ssh/config`). `formats` names the formats of `folio.yml` the destination takes, so the website goes to the web server and the documents to the shared folder; without it, every format. Each format's output folder lands at the same place below `path` as below the output directory: `_output/web` becomes `/var/www/handbook/web`, so point `dir` of the format, or `path`, where the files belong. A format whose `dir` lies outside the output directory is not published.

Publishing copies what the last renders wrote; it does not render on its own. When nothing is rendered yet for a destination, `folio publish` asks on the terminal whether to render it first, and which formats (those the destination takes, by default), topics and audiences; without a terminal it fails with the `folio render` command to run. Files are added and overwritten, and files at the destination that the output lacks are left alone. An SSH destination is written in one connection that unpacks a tar stream (`ssh <host> "mkdir -p <path> && tar -xf - -C <path>"`), so the host needs a POSIX shell and `tar`. folio runs the system's own `ssh`, so its configuration, keys, agent and known hosts apply; a password or a key's passphrase is asked for on the terminal. A failing destination does not stop the others; the command reports how many failed and exits non-zero.

folio web's Publish pane lists the same destinations with a checkbox each and publishes the ticked ones. If nothing is rendered yet for one of them, the pane shows the Render pane's choices instead, the destination's formats ticked, and `Render and publish` renders them and then publishes. When ssh asks for something there — a password, a passphrase, whether to trust a new host — the question shows in the pane with a field for the answer. folio is then ssh's `SSH_ASKPASS` program and hands the question to the pane over a listener on 127.0.0.1 that only the publish's own random token unlocks; the answer goes to ssh and is never logged or stored.

#### `folio preview`

```sh
folio preview                       # serve the website on localhost:8198,
                                    # or the next free port up if that one is taken
folio preview ../handbook           # preview that project instead
folio preview --audience admin      # the admin variant of the site
folio preview --addr localhost:9000  # listen elsewhere
folio preview --draft               # the site as `folio render --draft` renders it
```

A project can name its own preview address in its `folio.yml` (`baseurl` and `port` under `preview:`, see [`folio.yml`](#folioyml)); `--addr` still wins over it, and a taken port is searched up from as with the default.

`folio preview` renders the website the way `folio render` does, serves it, and watches the project folder. When a page, an image, a stylesheet or `folio.yml` changes, the whole site is rendered again and every open page reloads itself. A render that fails leaves the last good site in place and shows the error as a banner at the bottom of the page, which goes away with the next good render. Pages answer to pretty URLs too, as on most web hosts: `/guide/page` serves `guide/page.html`, and `/guide` redirects to `/guide/`, the folder's `index.html`.

The site is rendered into a temporary directory, never into the project's output directory, and that directory is removed when the preview stops. `--topic`, `--format` and `--audience` pick the site as they do for `folio render`; when they leave more than one website (several website formats, or several audiences), the first is served and the console names the flags that pick the others.

Every render is a full one, on purpose: the navigation, the previous/next links and the search index of every page depend on all the other pages, so a page rendered on its own would be stale as soon as a page is added, moved or retitled. A full site render takes milliseconds for a typical project. Watching is done by polling, about three times a second, so it works on every file system and with editors that save by renaming; hidden files and folders, `_build` and the output directory are ignored.

### Updates

`folio upgrade` (or `folio update`) looks for a newer release and asks before it installs one:

```sh
folio upgrade           # ask, then install
folio upgrade --check   # only report
folio upgrade --yes     # install without asking
```

Before anything is installed, `SHA256SUMS.txt` is checked against its [Sigstore](https://www.sigstore.dev) signature, which must come from folio's release workflow on `main`, and the archive for your platform is then checked against the SHA-256 the signed list gives for it. Every download goes over HTTPS, and the new binary is renamed over the old one, so a failed update leaves the old one in place. `folio web` looks for a new release once a day and shows an **Update** button at the right end of the top bar when it finds one; after the update `folio web` restarts itself on the new binary, at the same address with the same project open, and the page reloads.

An update shows what it brings: `folio upgrade` prints the release notes of every release between the running one and the new one, newest first, before it asks, and the Config page lists them under the Update button. After `folio web` has restarted with an update, a **What's new** button in the top bar leads to the notes of everything the update brought.

To check a release you downloaded by hand, verify the checksums with [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) and the archive against them:

```sh
cosign verify-blob SHA256SUMS.txt \
  --bundle SHA256SUMS.txt.sigstore.json \
  --certificate-identity https://github.com/christophberger-ailab/foolscap-folio/.github/workflows/release.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --check --ignore-missing SHA256SUMS.txt
```

Every release is also attested with [GitHub artifact attestations](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations): a signed [SLSA build provenance](https://slsa.dev/spec/v1.0/provenance) statement that names the repository, the workflow, the commit and the run that built each file. The [GitHub CLI](https://cli.github.com) checks it, with no cosign and no checksum file needed, for any download (archive, deb/rpm/apk/Arch package, SBOM, Windows setup program) and for the installed binary itself, whether it came from Homebrew, Scoop, winget, an archive or `folio upgrade`:

```sh
gh attestation verify folio_<version>_linux_amd64.tar.gz \
  --repo christophberger-ailab/foolscap-folio \
  --signer-workflow christophberger-ailab/foolscap-folio/.github/workflows/release.yml

gh attestation verify "$(command -v folio)" \
  --repo christophberger-ailab/foolscap-folio \
  --signer-workflow christophberger-ailab/foolscap-folio/.github/workflows/release.yml
```

On Windows, give the path of `folio.exe` instead (`(Get-Command folio).Source` in PowerShell). A file that was not built by folio's release workflow, or was changed afterwards, fails the check. `gh` needs to be signed in (`gh auth login`); to verify without the network, download the attestations once with `gh attestation download` and pass `--bundle`. The attestations are signed through Sigstore's public-good instance, like the cosign signature above, and are listed on the repository's [Attestations](https://github.com/christophberger-ailab/foolscap-folio/attestations) page.

Every release also carries a software bill of materials for each platform, `folio_<version>_<os>_<arch>.cdx.json`, in [CycloneDX](https://cyclonedx.org) JSON. It lists everything compiled into that binary: the Go modules (read from the binary itself, so only the ones linked in), the Rust crates of the embedded SVG renderer, resvg, and the embedded Fuse.js. The SBOMs are listed in `SHA256SUMS.txt`, so the commands above check them too. Each SBOM is also attested as describing its platform's archive and the binary in it, so `gh` hands back the SBOM that belongs to a file you have:

```sh
gh attestation verify "$(command -v folio)" \
  --repo christophberger-ailab/foolscap-folio \
  --predicate-type https://cyclonedx.org/bom \
  --format json --jq '.[0].verificationResult.statement.predicate'
```

Any tool that reads CycloneDX takes them, such as [Grype](https://github.com/anchore/grype) (`grype sbom:folio_<version>_linux_amd64.cdx.json`) or Dependency-Track.

Where releases come from and how often `folio web` looks is the `update` section of the settings file (below):

```cue
update: {
    source: "https://api.github.com/repos/christophberger-ailab/foolscap-folio/releases/latest"
    check:  "daily" // or "hourly", "weekly" or "never"
}
```

`source` is any https URL that describes a release the way GitHub's REST API does, so a Gitea or Forgejo instance (`/api/v1/repos/<owner>/<repo>/releases/latest`) or a static JSON file works too. A development build (`folio version` says `dev`) is offered the newest release, whatever it is, by `folio upgrade` and by `folio web` alike. The Config page's Release box has an Update button of its own besides the top bar's.

### Settings

Everything the UI remembers between runs lives in one file, `<user config dir>/folio/config.cue`: the projects opened before, the render selection and last open page per project, which preview stylesheet is active, the copyediting setup, the external editors' command lines, and where to look for updates, and the `strings` (per language) that prefix section and chapter titles. The preview stylesheets themselves belong to the project, in `assets/styles/folio/` (the `folio/` folder of the project's `styles` folder; see `assets` in folio.yml): they mark the project's own topics and audiences, and a website of every topic links `all.css` (or `all.scss`) from there. A settings directory from before the rename, `<user config dir>/qm/`, is moved to `folio/` on the first start. Every setting is described in [docs/config-cue.md](docs/config-cue.md).

The file is CUE because it carries its own schema. The definitions are written into it above the settings, so the file says what belongs in it and in what shape, and every read is checked against them:

```cue
#Connection: {
    id:   string & !=""
    name: string & !=""

    // How the model is reached. "anthropic" posts to <baseURL>/messages
    // and "openai" to <baseURL>/chat/completions; "copilot" is not an
    // endpoint at all but the GitHub Copilot CLI, run as a child
    // process, which must be installed and signed in.
    kind: "anthropic" | "openai" | "copilot"
    ...
}
```

A misspelled field, a `kind` that is none of the three, a base URL that is not a URL — each is reported with the line it is on, and the app stops rather than starting on settings it cannot make sense of. A field left out is not an error: lists and maps left out are empty, scalars carry the defaults the schema names, so a file can be written by hand in part. The file is rewritten whenever a setting changes in the UI, schema and all — values you edited by hand are read back, comments you left among the settings are not.

The file is created with the defaults on first run. Settings from the JSON files folio used to keep (`render.json`, `recent.json`, `copyedit.json`, and the `custom-css/.active` marker) are carried over into it once and those files are renamed `*.migrated`; they are no longer read and can be deleted.

## folio.yml

One file in the project root, `folio.yml`, configures everything: the output formats, the audiences, the topics. A project that still has the `qm.yml` of earlier versions is read from it until you rename it; when both are there, `folio.yml` wins. Unknown keys are errors. Maps keep the order they are written in, and that order is the order of the render matrix and of the web UI's panel. The complete reference of every key is [docs/folio-yml.md](docs/folio-yml.md).

The file may also be named `_folio.yml`, `folio.yaml` or `_folio.yaml`.

A second file beside it, `folio-local.yml` (or `_folio-local.yml`, `folio-local.yaml`, `_folio-local.yaml`), holds the settings of one computer: add it to `.gitignore`, and an entry in it wins over the same entry in `folio.yml`. Maps are merged key by key, so a local file that says only

```yaml
output: /home/me/www/handbook
web:
  port: 9000
preview:
  port: 9001
```

writes the output elsewhere and moves `folio web` and `folio preview` to other ports, and keeps the `baseurl`s and everything else from `folio.yml`. A list or a single value in the local file replaces the one in `folio.yml` whole.

In `folio web`, Config → Configuration files → folio.yml lists every one of these files the project has and edits the one picked; a file folio does not read, because another comes first, says so, and a local file is checked laid over the main one before it is saved.

Top level keys:

| key         | meaning                                                                                       |
| ----------- | --------------------------------------------------------------------------------------------- |
| `title`     | the site title and, for documents, the default document title; without it, the site is named by the `title` of the root `index.md`, else by its folder |
| `lang`      | the document language (`de`, `en-US`, …); sets the proofing language and the contents heading |
| `output`    | the directory renders are written below; default `_output`                                    |
| `ignore`    | paths that renders, `folio preview` and `folio web` leave out, as `.gitignore` patterns (see below); default none |
| `assets`    | the folders of the project's fonts, images, logos, styles and templates (see below); default below `assets/` |
| `vars`      | variables for `{{< var name >}}` and `{name}` placeholders                                    |
| `footer`    | the footer of every website page and of every page of a DOCX or PDF but the cover, in Markdown, with `{name}` or `{{name}}` placeholders; a format's `footer` replaces it |
| `formats`   | how a render is produced                                                                      |
| `audiences` | for whom                                                                                      |
| `topics`    | what: one content folder each                                                                 |
| `web`       | where `folio web` listens for this project: `baseurl` (default `localhost`, loopback only), `port` (8199)    |
| `preview`   | where `folio preview` listens for this project: `baseurl` (default `localhost`, loopback only), `port` (8198)|
| `publish`   | the destinations `folio publish` and the Publish pane copy the output to, by name (see [`folio publish`](#folio-publish)) |

A **format** has a `type`: `html` (a website), `docx`, `pdf`, or a list
`[docx, pdf]` that writes both from the same document. `html` cannot be
combined with another type. If `type` is left out, it is guessed from the
name (`docx`, `word`, `handout` and `handbook` mean DOCX, `pdf` means PDF,
anything else HTML). More keys: `show` (the conditional classes the format
keeps), `toc` (a table of contents in a document), `template` (a reference
DOCX), `dir` (output directory, project-relative or absolute, in place of `output`;
default `<output>/<format>`),
`file` (a document's file name without extension; default `{topic}`, plus
`-{audience}` when the project has more than one audience), `section_prefix` and `chapter_prefix` (a document or website: `true` puts "Part 1: " before each section title and "Chapter 1: " before each chapter title, see Heading levels), `numbered_headings` (a document: `true` numbers the headings, as "1.2 Title", see Heading levels), `chapters_per_part` (`true` numbers the chapters within each section, "Chapter 2.1", "2.1.3 Title", see Heading levels), `css` (a website
only: stylesheets, project-relative, that every page links after the site's
own), `topics` and `audiences` (restrict the matrix from the format's side)
and `vars`.

An **audience** has an optional `title` (the label in the web UI), `show` (the
conditional classes it keeps; its own name is always one of them) and `vars`.

A **topic** has `folder` (the content folder, project-relative; default the
topic's name), `title` (overrides the title of the folder's index page),
`cover` (a PNG put in front of a document), `formats` and `audiences`
(restrict the matrix from the topic's side) and `vars`. Where a topic and a
format both restrict an axis, both have to agree.

A complete example:

```yaml
title: IT-Handbuch
lang: de
output: _output
vars:
  org: Acme IT
  suffix: ""
formats:
  web:
    type: html
  handout:
    type:
      - docx
      - pdf
    toc: true
    template: assets/templates/Template.docx
    show:
      - explanation
    topics:
      - onboarding
      - operations
  handbook:
    type: docx
    toc: true
    template: assets/templates/Template{suffix}.docx
    show:
      - explanation
      - tutorial
    dir: _output/handbook
    file: "{topic}{suffix}"
audiences:
  std:
    title: Standard
  admin:
    title: Admins
    show:
      - admin
    vars:
      suffix: _ADMIN
  dev:
    title: Developers
    show:
      - dev
    vars:
      suffix: _DEV
topics:
  onboarding:
    cover: "assets/covers/onboarding{suffix}.png"
  operations:
    cover: "assets/covers/operations{suffix}.png"
  sysadmin:
    folder: systemadministration
    title: Systemadministration
    audiences:
      - std
```

(`suffix` is an example variable: it means something only because `template`, `file` and `cover` use it. The project-level default keeps `{suffix}` defined for the audience `std`, which sets none.)

A minimal project needs no `folio.yml` at all. Without one, every top-level content folder (one holding a `.qmd` or `.md` file) is a topic, the only format is `web` (HTML), and there is one audience, `all`. A Markdown tree without a `folio.yml` and without any top-level content folder is rendered whole, as it is: one topic named after the project folder (`docs` if that is `all`), whose folder is the root, rendered to a website (`web`), a DOCX (`docx`) and a PDF (`pdf`). `folio preview` serves that website, and `folio web` shows the tree as it is on disk. A project that has no `folio.yml` but still has `_quarto.yml` or `_quarto-*.yml` files is an error rather than a render on the defaults: run `folio migrate` first (see below). A `folio.yml` states only what differs:

```yaml
title: Handbook
lang: en
```

`{name}` placeholders in `dir`, `file`, `cover`, `template` and `css` resolve against the variables: the project's `vars`, then the topic's, the audience's and the format's (later ones win), plus the built-ins `topic`, `format`, `audience` and `today`, the current date (`YYYY-MM-DD`). A placeholder without a variable is an error. The same variables serve `{{< var name >}}` and its short form `{{name}}` in the content, together with the keys of `_variables.yml` in the project root (nested keys are written with dots, `metadata.version`); the file wins over `vars`, so a build pipeline can set `version` or `date` there. A `_variables.yml` that is not YAML is reported with a warning. Code blocks and inline code keep `{{name}}` as written, and an unknown name stays as written, with a warning.

The website's `footer`, the cover's title and subtitle and `{{name}}` also know `_variables.yml` and the built-in `date`: the variable `date` (`YYYY-MM-DD`), else the day of the render, written as the variable `date_format` says. `date_format` is `iso` (`YYYY-MM-DD`, the default) or a pattern of `YYYY` or `YY` (year), `MON` (the month's name in the project's `lang`), `MM` or `M` (month number with or without a leading zero) and `DD` or `D` (day, likewise) between other characters, such as `DD.MM.YYYY`, `MM/DD/YY` or `MON D, YYYY`. A `date` that is not `YYYY-MM-DD` is shown as written. In the footer, `{name}` and `{{name}}` are both placeholders, and a page's front matter comes first: a page's own `version:` wins over `_variables.yml`, which wins over `folio.yml`. `topic` is the topic of the page, empty on the home page, and a placeholder without a variable stays as written, with a warning in the render log:

```yaml
footer: "© {owner} · {topic} · version {{version}} as of {date}"
vars:
  owner: Acme
  date_format: "MON D, YYYY"
```

### Bundles

A bundle renders several topics as one book, each a volume of it:

```yaml
bundles:
  superguide:
    title: Superguide
    subtitle: All you need to know
    topics:
      - user
      - admin
```

The document (`superguide.pdf`, `superguide.docx`) has the bundle's title and subtitle on its cover and one table of contents. Each volume opens on its topic's cover, as the topic's own document has it: the topic's `cover`, or else the topic's `meta: coverpage` template with the topic's title and subtitle. A page of its own with the topic's title follows, set a third larger than a section's title in a section's fonts, followed by the topic's index page, unnumbered, and then the topic's sections and chapters, numbered as in the topic's own book. Without a `cover:` of the bundle, its front cover's template is `_brand.yml`'s `meta: bundle-coverpage`, or else `meta: coverpage`. In a website format, the bundle is a site of its topics alone, titled as the bundle, in `<dir>-<bundle>` beside the project's site. `formats`, `audiences` and `vars` work as for a topic, and a topic that is not for an audience is left out of that audience's bundle. `{topic}` and `{bundle}` are the bundle's name. The reference: [docs/folio-yml.md](docs/folio-yml.md#bundles).

### Conditional content

A div or span carrying a class that a format or an audience lists under `show:` — or the name of an audience — is *conditional*:

```markdown
::: explanation
Shown in the handbook, which lists `explanation` under `show:`.
:::

::: admin
Only for the `admin` audience.
:::

Try it in the API console [(developers only)]{.dev}.
```

A div fence may leave out the braces and the dot of its first class: `::: callout-note title="Side note"` is `::: {.callout-note title="Side note"}`, with any number of colons.

A render keeps a conditional div or span only if the selection shows it. Format classes and audience classes are checked separately, and a block that carries both kinds must pass both. Classes that no format or audience lists are ordinary styling classes and do not matter. A div that is not kept is removed with its content; one that is kept stays as a wrapper for its content.

A list item for one audience is a span around the whole line, marker included; for any other audience the item is gone, not left empty:

```markdown
- Item 1
[- Item 2 is only for admins]{.admin}
- Item 3
```

An HTML comment hides what it holds, fences and spans too: commenting out a callout leaves the divs around it intact.

Quarto's `.content-visible` and `.content-hidden` divs with `when-format` or `unless-format` also work; they compare against the format's types (`html`, `docx`, `pdf`) and its name. Conditions on profiles or metadata are not supported, and such content is kept.

A `::: slide` div and a `.notes` div are always dropped. PPTX slide decks are not supported for now.

The project's Lua filters no longer run. What an audience filter did there is done by `show:`.

### Heading levels

Folder structure and `order:` drive every output; there is no distinction between a "book" and a "website". folio never changes the heading levels of a page when you move it in the tree: you control them, and each source file is expected to start with an h1 (this is not enforced). A page whose front-matter `title:` is not spelled out by a heading at its top level gets a generated title heading, and its own headings stay below it.

A website keeps the headings of every page as written. A DOCX or PDF gives each level of the tree below a topic a meaning:

- **Preliminaries** (depth 0): the topic folder's `index.md`. Its title and subtitle go on the cover. Its body is set after the cover and before the table of contents, and its headings are not listed in the contents.
- **Sections** (depth 1): the other `.md` files directly in the topic folder, and the `index.md` of the topic's subfolders. Headings are kept as written. The h1 of a section's own page is the section title; the rest of that page is the section's intro. The contents list the section's title but not the headings of its intro. A section title starts a new page and is set a third larger than a chapter title. Section headings are set in the fonts of `meta: fonts: section:` in the brand file (below), which also override that size.
- **Chapters** (depth 2): the `index.md` of the sections' subfolders, and the other files in the topic's subfolders. Headings are kept as written, h1 to h6.
- **Depth 3 and deeper**: headings are demoted by the depth minus two levels. A heading that would end up beyond h6 is logged as a warning and set as emphasized text: h7 bold, h8 bold italics, h9 and deeper italics.

A page `name.md` beside a folder `name/` that has no `index.md` is that folder's page, in the documents as in the tree of `folio web`: the folder's pages are one level below it. `name.md` and `name/index.md` are the same page, so having both is an error that stops the render.

In the DOCX the headings of a section's intro and of the preliminaries use their own styles, "Unlisted Heading 2" to "Unlisted Heading 6", based on Heading 2 to 6 but with the outline level of body text, so that Word leaves them out when it refreshes the contents.

With `section_prefix: true` in a format, each section title gets "Part 1: " in front of it, and with `chapter_prefix: true` each chapter title gets "Chapter 1: ". Sections and chapters are each numbered continuously through the book. A website with the setting puts the same prefixes before the titles of each topic's section and chapter pages, as the topic's book does. The words come from the `strings` map in the settings file (`config.cue`), per language (the `lang` of folio.yml), under the keys `section_prefix` and `chapter_prefix`. It ships with `en` (Part, Chapter) and `de` (Teil, Kapitel). A language that is missing falls back to its primary language, then to folio's built-in strings, then to English, as for callout titles.

With `numbered_headings: true` in a format, a document numbers its headings: the chapters through the book (as `chapter_prefix` counts them) as 1, 2, 3, and the headings of each chapter below it as 1.1, 1.1.1 and so on. A book without chapters numbers its sections the same way. In a book with chapters, the `##` headings of a section's own page are chapters as well: they are numbered (and prefixed with `chapter_prefix`) before the chapter pages below the section, so `## Setup` in Part 1's page is "1.1 Setup" with `chapters_per_part` and the first chapter page below it "1.2"; headings in slides, notes, callouts and `.content-visible` divs do not count. The preliminaries, and in a book with chapters the section titles, are not numbered, nor is a heading with the class `unnumbered`, as in `## Notes {.unnumbered}` or `## Notes {-}`; such a heading does not count either. A chapter title that `chapter_prefix` numbers gets no second number ("Chapter 1: Pages", then "1.1 Front matter"). The contents show the numbers. A website with the setting numbers each topic's pages as the topic's book does, so the website and the document show the same numbers.

Chapters are numbered through the book by default: "Part 1 > Chapter 1, Chapter 2; Part 2 > Chapter 3". In a book that changes often, a chapter added to Part 1 then renumbers every chapter after it, in every part. With `chapters_per_part: true` in a format, the chapters start at 1 in each section and carry the section's number: "Part 2 > Chapter 2.1 > 2.1.1". It applies to `chapter_prefix` ("Chapter 2.1: ") and to `numbered_headings` ("2.1 Title", "2.1.3 Subtitle") alike, and the website, the preview and the folio web tree follow it. A book without chapters is not affected.

With `numbered_figures: true` in a format, the captions of the figures (an image with alt text alone in its paragraph) start with "Figure 1: ", "Figure 2: " and so on, through a document or through a website's topic. The word comes from the `strings` map of `config.cue` under the key `figure_prefix`, shipped with `en` (Figure) and `de` (Abbildung), with the same fallbacks as the prefixes.

### Cross-references

A cross-reference is a link to a heading or a figure, written as a Markdown link whose destination is the target's key:

| You write | It shows |
|---|---|
| `See [this section](#installing).` | See this section, linked |
| `See [](#installing).` | See 2.3, Installing: number and name, linked |
| `See [](#installing){.name}.` | See Installing |
| `See [](#installing){.number}.` | See 2.3 |

- **Headings.** A heading's key is the identifier it declares, `## Installing {#install}`, else its text's slug: `## Installing it` is `#installing-it`. A page's title is addressed by its text too.
- **Slugs.** The slug is the text in lower case with its spaces turned into hyphens, everything before the first letter and every symbol but `_`, `-` and `.` dropped, as Pandoc makes it: `## The (not so far) future` is `#the-not-so-far-future`, `## 2. Setup` is `#setup`. Letters beyond ASCII stay, so `# Rechercheoptionen im Burgermenü` is `#rechercheoptionen-im-burgermenü`; a reference may spell them in ASCII as well, German-style or without the accent: `#rechercheoptionen-im-burgermenue` and `#rechercheoptionen-im-burgermenu` find the heading too.
- **Figures.** An image with alt text alone in its paragraph is a figure; its key is its identifier, `![Map](map.png){#fig-the-map}`, else `fig-` and its alt text's slug, `#fig-map`, so a figure and a heading of the same text do not clash; start an identifier of your own with `fig-` too. An image with an identifier is a target as well, even without alt text, but then a reference to it needs a text of its own. A figure whose key a heading of the page has already is no target; the heading wins. A render and the preview say nothing about it, since it does no harm until a reference names the key; `folio lint` reports it. Its name is the alt text, its number "Figure 3" with `numbered_figures`.
- **Numbers.** Without numbering, or for a heading that is not numbered, a reference shows the name alone, and `{.number}` falls back to the name with a warning. A chapter or section that `chapter_prefix` or `section_prefix` numbers has the prefix as its number: "Chapter 3".
- **Pages.** Keys are unique per page: a second `## Overview` on the same page is `#overview-2`. A reference prefers its own page's target; one that several other pages have is ambiguous, links to the first, and is warned about. To name the page, write `#<page>:<key>`, where `<page>` is the `id:` of the page's front matter, as in `[](#install:overview)` for a page with `id: install`, or its path in the project, `[](#guide/install:overview)`, which breaks when the page moves.
- **Outputs.** A website links across its pages. A DOCX or PDF covers one topic for one audience, so a reference to a target in another topic, or in content the audience does not see, shows the target's name (or the link's text) without a link, with a warning. A reference to nothing shows `??key` (or keeps its text) and is warned about too. A link to an anchor that is not a target, such as a span `[here]{#spot}` or an HTML `id`, is a link as before.
- **Preview.** The preview pane of `folio web` shows the references as the website does, numbers included once the page is saved; a click on one to a heading of the page scrolls there.
- **Lint.** `folio lint` reports the references to nothing, the ambiguous ones, those that name a page by its path, and the figures that cannot be referenced.

A link from one page to a heading on another, `[setup](/guide/install.md#overview)`, links in a document to that page's heading even when other pages have one alike.

In the folio web tree, the root `index.md` is the home page. It is listed first, without a number, and it is the only page that needs no `order:`. Topic pages are not numbered. Sections are numbered 1, 2, … within each topic, and chapters 1.1, 1.2, and so on deeper down. When a format numbers headings (the first format of folio.yml that numbers anything, the one whose numbers the preview shows), the tree shows the output's numbers instead: "Part 1", "Chapter 1", "1.1" (with `chapters_per_part`: "Chapter 2.1", "2.1.1"), and no number where the output has none. A page whose headings would render as h7 or deeper in print at its place in the tree gets a light grey row with a tooltip, and the pages above it are greyed as well.

### The website

An HTML format builds a site with a layout like Quarto's:

- a top navbar with one entry per topic, and the site title linking to the home page, which lists the topics;
- a left sidebar with the current topic's page tree;
- a right "On this page" table of contents with scroll-spy;
- previous/next links at the foot of a page;
- a full text search field in the navbar (`/` focuses it): a fuzzy search
  with [Fuse.js](https://www.fusejs.io/) over the titles and text of all pages,
  run in the browser from an index written at render time, in web workers so
  that the page never freezes while it searches, showing each hit
  with a highlighted snippet; the query and its hits stay when a hit is opened
  or the list is closed, for as long as the browser tab is open, so a click
  into the field shows them again at once, also on the next page, and a button
  in the field clears them; a search that takes longer than a second shows a
  spinner in the field; a hit opens its page with the words it matched marked
  and scrolled to, until the search box is cleared;
- a field above the "On this page" list that finds text in the current page,
  marks every occurrence and steps through them with Enter and Shift+Enter;
- a responsive layout: the contents list is hidden at 75em and narrower, the
  sidebar becomes off-canvas at 50em and narrower;
- all text sizes and the 42em text column are in `em`, so the page scales with
  the reader's font size; dark mode follows the system setting; print styles;
- all links are relative, so the site works from `file://` (except the search,
  which needs the site served over HTTP) and below any URL prefix.

Callouts, tables, footnotes, definition lists and images are drawn by the site's own stylesheet. Links between pages of a topic (`/operations/a/`, `/operations/a/index.qmd`, …) are rewritten to the generated pages. With several audiences, a site goes to `<dir>-<audience>` (by default `_output/<format>-<audience>`) unless the format's `dir` contains a placeholder. A site that should show every audience's content at once, each marked by its class, is a format restricted to one audience whose `show:` lists the others:

```yaml
formats:
  website-full:
    type: html
    audiences:
      - all
    css:
      - assets/styles/profile-highlighting.scss
audiences:
  all:
    show:
      - admin
      - dev
```

A page lists its subpages where it holds a `subpages` block:

```markdown
::: {.subpages title="Topics:"}
:::
```

The block becomes a table with one row per subpage, each the page's title linking to it, as a Quarto `listing` of `type: table` with the `title` field does; `title` is the text of the table's header, and without it the table has none. The subpages of a folder's index page are the pages beside it and the folders that have an index page of their own -- `./<name>.md` and `./<name>/index.md` are the same level -- in the order of the sidebar. On the site's home page, the block lists the topics. A page without subpages shows no table, and documents (DOCX, PDF) show none either, since there the subpages follow as chapters anyway.

A website format with `subpages: true` in `folio.yml` puts the table, without a header, at the end of every page that has subpages, so that no page needs a block of its own. A page that holds a `subpages` block keeps its table there, and gets no second one at its end.

Every page also has its Markdown beside its HTML: replace `.html` with `.md` in the address (`guide/page.md`), or add `.md` to a folder's address (`guide/` becomes `guide.md`). It is the page as the HTML shows it -- shortcodes and includes expanded, content the selection drops taken out, front matter, HTML comments and `==TODO==` marks removed -- and nothing on the page links to it. `folio preview` serves it as plain text.

The kept divs and spans keep their classes (`<div class="admin">`), but the site's own stylesheet does not style them; a format's `css:` adds the stylesheets that do. They are copied verbatim to `_site/css/` and linked after the site's own: a `.scss` file is not compiled, so it has to be plain CSS, and `url()` references in it are not rewritten.

### Documents: DOCX and PDF

A document format flattens one topic into one Markdown text, resolves its shortcodes, parses it, removes the conditional content the selection does not show, and writes it. The shortcodes `include`, `var` and `pagebreak` are resolved by `folio`:

- `{{< include path/file.md >}}` includes a file, nested up to eight deep. A path starting with `/` is project-absolute; any other path is relative to the file that holds the include;
- `{{< var name >}}` resolves as described above;
- `{{< pagebreak >}}` starts a new page.

Any other shortcode is reported and left as written.

Documents are written to `<dir>/<file>.docx` and `.pdf`, which by default is `_output/<format>/<topic>[-<audience>]`.

**DOCX** is written in Go. A `template:` names a reference DOCX; its styles, page setup, headers, footers and numbering are used, and its body is discarded. Without one, a blank document with Word's default styles is used. The `footer` of folio.yml is the document's page footer, centered, in the paragraph style "Folio Footer", which a template may define; below it, the page number sits at the outer edge: on the right of odd pages and on the left of even ones, as in the PDF. A template's own default footer keeps its content and gets the `footer` below it. If it shows a page number of its own, folio adds none; otherwise folio's page number goes below it, at the outer edge, with a copy of the template's footer for the even pages (unless the template has an even footer of its own). `{{name}}` placeholders in the template's headers and footers resolve against the variables, as in the footer; a placeholder Word has split into several runs (after editing parts of it) is not found, so type it in one go. `toc: true` adds a Word contents field. Only a word processor knows on which page a heading ends up, so the contents list the headings without page numbers, and Word fills them in when it updates the fields, which it offers to do on opening. `folio render --update-toc` fills them in right away: it has [LibreOffice](https://www.libreoffice.org) (`soffice` on the `PATH`, or in its usual place on macOS and Windows) lay the finished DOCX out in the background and writes the page of every heading into the contents, which then show their numbers in any viewer and no longer ask to be updated. Without LibreOffice the DOCX is still written, and the render reports the failure. The numbers are LibreOffice's; if Word breaks a page elsewhere, for instance because a font is missing on one side, updating the field in Word (F9) corrects them. They are physical page numbers, so a template that restarts its page numbering needs that update too.

**PDF** is laid out in Go (A4, embedded fonts, headings, lists, tables, images, links, bookmarks, page numbers at the outer edge of each page, a linked contents list). The `footer` is centered at the foot of the page. It is fed from the same parsed document as the DOCX. The PDF sets its text in the Go fonts, unless the brand file (see below) names fonts with local files in its `typography`. Then body text uses `base` (regular, bold, italic and bold italic, each the closest weight and style the family offers), headings use `headings` (default weight bold), and code uses `monospace`. Only TrueType files (`.ttf`) can be embedded; `.otf`, WOFF files and fonts from Google, Bunny or the system are skipped with a note in the render log, and their text keeps the Go fonts. Emoji are drawn in color from the embedded [Twemoji](https://github.com/jdecked/twemoji) font (CC BY 4.0).

**Brand.** A [`_brand.yml`](https://posit-dev.github.io/brand-yml/) at the project root styles everything folio renders. A project without one takes the `_brand.yml` in folio's config directory, beside `config.cue`, so one brand can style all your projects; font files are found relative to the brand file that names them. Colors are given as values, as names from `color.palette`, or as `foreground`, `background` and `primary`.

| Brand | Website and `folio preview` | PDF | DOCX without a template |
|---|---|---|---|
| `color.foreground` | text | text (`#rgb`, `#rrggbb`) | text (`#rgb`, `#rrggbb`) |
| `color.background` | page | – | – |
| `color.primary` | navbar and accent; links unless `link.color` is set | links unless `link.color` is set | the same |
| `typography.base` | family, weight, size, line height | embedded TrueType fonts | font name |
| `typography.headings` | family, weight, style, line height, color | embedded TrueType font, color | font name, color |
| `typography.monospace` | family, weight, size | embedded TrueType font | font name |
| `typography.monospace-inline`, `-block` | color, background | – | – |
| `typography.link` | color, background, weight, decoration | color | color |
| `logo.small`, else `medium`, else `large` | navbar logo and site icon | – | – |
| `logo.medium`, else `large`, else `small` | logo above the sidebar | – | – |

The website's navbar is in the primary color, with white or black text, whichever reads better on it. A logo is a path, the name of an entry in `logo.images`, or `light` and `dark` variants; `logo:` may also be a single path for every size. On a page with a sidebar, the medium logo stands above the sidebar while the window is wide enough to show the sidebar beside the page, and the small one in the navbar once the sidebar has moved off-canvas; a page without a sidebar shows the small one in the navbar, and a window narrower than 25em shows no logo. The small logo's light variant is the site's icon; a dark one takes its place when the reader's system uses the dark color scheme. Fonts with `files` are copied into the site, and fonts with `source: google` or `source: bunny` are loaded from that service by the reader's browser. The brand's colors apply to the light color scheme; the dark scheme keeps folio's own colors. The site's stylesheets come in this order: folio's, the brand's, then the format's `css`. A DOCX only names its fonts, so they must be installed where it is opened, and a DOCX with a `template` keeps the template's styles. A value the output cannot use is left out, with a note in the render log.

```yaml
typography:
  fonts:
    - family: Source Sans 3
      source: file
      files:
        - path: fonts/SourceSans3-Regular.ttf
        - path: fonts/SourceSans3-Bold.ttf
          weight: bold
        - path: fonts/SourceSans3-Italic.ttf
          style: italic
  base: Source Sans 3
  headings:
    family: Source Sans 3
    weight: semi-bold
```

**Images.** An image takes its size from `{width=… height=…}` or `{style="width: …; height: …"}`, in `cm`, `mm`, `in`, `pt`, `px` (the default), `em` or `%` (of the text width, or for a height of the text height). With one of them the other follows the aspect ratio. In the DOCX and the PDF an image shrinks, keeping its aspect ratio, to fit the text area with room for a caption below it, and an image and its caption are kept together on one page, however many lines the caption takes. A local SVG image goes into the DOCX and the PDF as a PNG drawn from it by [resvg](https://github.com/linebender/resvg), which covers practically all of SVG: transforms, stylesheets, gradients, markers, multi-line text and embedded images. That makes SVG files from Inkscape, Illustrator or draw.io (`.drawio.svg`) a good way to put diagrams into every format. Text is set in the Go fonts. An SVG image reaches no files and no network; it may embed images as data URLs. An image that is not there does not stop the render: the project's placeholder, `/assets/static/_placeholder.svg`, stands in for it in every format, and the render log names the missing image. A project without that file gets folio's own placeholder. `folio web` shows the same placeholder in its preview.

**Covers.** A topic's `cover:` is a project-relative PNG, and may use placeholders. It is put in front of the DOCX and the PDF. Both covers keep the image's aspect ratio and are anchored at the bottom-right corner of the page, where the brand graphic ends. The PDF cover (A4) fills the page and crops any overflow at the top or left. The DOCX cover uses the document's page size, shrinks to fit, and never crops. It sits in a dedicated zero-margin section, and the body's original section properties, styles, headers and footers are preserved. No header or footer is added to either cover. A missing or invalid cover fails the render before anything is written.

Without a `cover:`, a document gets a cover page with the book's title and subtitle: the `title:` and `subtitle:` of the topic's index page (or the topic's `title` in folio.yml). Both may use `{name}` placeholders from folio.yml, so `subtitle: "For {audience-label}"` reads "For developers" for an audience whose `vars` set `audience-label: developers`. The title is shown on the cover only, not again as the first heading. The brand file sets the cover's fonts and sizes and, optionally, a cover template under `meta`:

```yaml
meta:
  fonts:
    title:
      font: "Aptos Display"
      size: 36pt
    subtitle:
      font: "Aptos"
      size: 20pt
    h1:                             # h1 to h6 set the headings likewise
      size: 24pt
    section:                        # the headings of a section's page in a document
      h1:
        font: "Aptos Display"
        size: 24pt
      h2:
        size: 16pt
  coverpage: /assets/templates/cover.svg
  bundle-coverpage: /assets/templates/bundle.svg   # a bundle's cover, else coverpage's
```

Every entry is optional; sizes are in pt (default) or px. `section` takes `h1` to `h6` with a font and a size each, and an unset one falls back to the normal setting for that heading level. An unknown entry under `section` or an unreadable size is an error. `coverpage` and the font names may use `{name}` placeholders from folio.yml, as `coverpage: assets/templates/cover{audience-template}.svg` does; a placeholder without a variable fails the render. The DOCX names the font; the PDF uses it if `typography: fonts` lists TrueType files for the family, as for the other brand fonts. Without a template the title (36pt, in the headings font and color) and the subtitle (20pt, in the base font) are centred on a blank page.

For a template, folio looks for `cover_{topic}{audience-template}.svg`, `cover_{topic}.svg`, `cover{audience-template}.svg` and then `cover.svg` in the template's folder (relative to the brand file; `audience-template` is a variable, such as `_DEV`). The elements with the id `title` and `subtitle` are placeholders: folio takes them out and sets the title and subtitle in their place. A `<text>` placeholder, as design tools export one, passes on its position, color, font family and size (each unless `meta: fonts:` sets it), and the text starts on its baseline and wraps before the page's edge; any other element passes on the box it covers and its color. A template without one of them shows no title or subtitle there, and the render log says so. The rest of the template is drawn as an image, as SVG images are. Other texts of the template may hold `{{name}}` placeholders, such as `Version {{version}}`; they resolve against the variables, `_variables.yml` included, and one without a variable stays as written, with a warning.

The PDF has its own layout; it does not reproduce the Word template. Library research and rationale: [docs/native-rendering.md](docs/native-rendering.md).

### Starting a folio.yml

```sh
folio init --dry-run     # print the folio.yml that would be written
folio init               # write it
folio init --force       # overwrite an existing folio.yml
folio init --demo        # in an empty folder: write the demo project
```

`folio init` writes a starter `folio.yml` into a tree of `.md` or `.qmd` pages that has none yet. It takes the title from the root `index.qmd` or `index.md` (its `title:`, else its first heading), else from the first heading of `README.md`, else from the folder's name; lists every content folder as a topic; adds the `web` format; and spells out where `folio web` and `folio preview` listen. Commented examples show a document format, audiences and `lang`. It refuses to overwrite an existing `folio.yml` (or `qm.yml`) without `--force`, refuses a tree without content folders, sends a tree that still has `_quarto*.yml` files to `folio migrate`, and checks that the result loads.

Beside the `folio.yml` it writes a sample `_brand.yml` -- colors, type sizes and cover sizes, with fonts and a logo as commented examples -- unless the project has a brand file already, which it never overwrites. If you have a global `_brand.yml` beside folio's settings file, the new one starts with a prominent warning that it overrides the global one for this project. In an empty folder (dot files such as `.git` aside), `folio init` starts a new project: a home page `index.md` beside `folio.yml` and `_brand.yml`. Its `folio.yml` lists no topics yet, so every folder of pages you add becomes one. `folio init --demo` writes a demo project there instead: a home page; a `handbook` topic with its preliminaries, two sections and their chapters, whose pages explain what their place in the tree makes them; a `showcase` topic with sections, chapters and a subchapter that briefly show each Markdown extension (conditional content, callouts, variables, cross-references, definition lists, a diagram, image sizes); and a logo in a light and a dark variant that the sample brand names. Its `folio.yml` sets up a website, a DOCX and PDF handout and two audiences, so `folio render` shows the whole matrix. `--demo` in a folder that is not empty is an error.

`folio web` offers the same: open a folder without `folio.yml` from the Open dialog, and the editor area offers **Start a new project here** (`folio init`) and, in an empty folder, **Create a demo project here** (`folio init --demo`). Either opens the project it wrote.

### Migrating an existing project

Foolscap Folio is the offspring of Quarto Manager. Quarto isn't ideal for this use case; it is a tools for writing scientific documentation. The `migrate` command turns the overly complex set of Quarto yaml files that the latest Quarto Manager version needed into a single config file.

```sh
folio migrate --dry-run     # print the folio.yml that would be written
folio migrate               # write it
folio migrate --force       # overwrite an existing folio.yml
```

`folio migrate` reads `_quarto.yml` and the profile files `_quarto-topic-<t>.yml`, `_quarto-format-<f>.yml` and `_quarto-audience-<a>.yml` and writes the equivalent `folio.yml`: `folio:` keys such as `folder`, `formats`, `audiences` and `cover`, the `make:` flags that are true, the `_quarto-vars`, and the output directories. It refuses to overwrite an existing `folio.yml` without `--force`, checks that the result loads, and prints a warning for everything it could not carry over: a title that contains a variable, an output directory outside the common output directory, a template generated into `_build/`, a slide deck format (skipped) or a PPTX output (dropped).

The old `_quarto*.yml` files are **not read anymore** by `folio` itself. Delete them once you no longer render with Quarto; the `project: pre-render` and `post-render` hooks (`folio prepare`, `folio finalize`) no longer exist and must go from `_quarto.yml` if you keep the file for other tools.

### Known differences from Quarto

- No slide decks (PPTX): `::: slide` blocks and `.notes` are dropped. A follow-up will bring them back.
- Mermaid diagrams (` ```{mermaid} `) are drawn by [pele-go](https://github.com/Broderick-Westrope/pele-go),
  a pure-Go port of Pele, rather than by Mermaid in a headless browser; the
  diagrams look alike but not identical. A diagram pele-go cannot draw stays a
  code block, with a warning. ` ```mermaid ` without braces is a code block.
- No math typesetting.
- Raw HTML links in a page are not rewritten.
- The project's Lua filters do not run; use `show:` for audience gates.
- Shortcodes other than `include`, `var` and `pagebreak` are not resolved.
- The PDF does not reproduce the Word template, and the DOCX table of
  contents is filled by Word when fields are updated.

## Page conventions

- Every page carries an `order:` in its front matter; a folder is ordered by
  its `index.qmd`, which sorts among its *parent's* pages.
- The paths that `ignore` in `folio.yml` names are invisible: renders,
  `folio preview` and `folio web` leave them out. The list follows the rules
  of `.gitignore`: `_*/` is every folder whose name starts with `_`, at any
  depth; `/notes.md` is that file in the project root alone; `**/OLD/` is
  every folder named `OLD`; `!_keep/` takes a folder back in. Without the
  key nothing is left out but what the renders write (the output directory
  and every format's `dir`), `_build` and `.git`, so
  a Markdown tree that was not laid out for folio renders whole. `folio init`
  and `folio migrate` write `"_*"` and `".*"` under `ignore:`, the rule of Quarto and
  of earlier versions of folio: names starting with `_` or `.` are invisible.
  A project that relies on that rule and has a `folio.yml` without `ignore`
  needs the line added.
- The asset folders hold media, not pages: the page tree of `folio web`
  leaves them out. By default they are `assets/fonts`, `assets/images`,
  `assets/logos`, `assets/styles` and `assets/templates`. A Markdown tree
  that keeps them elsewhere names them under `assets` in `folio.yml`:

  ```yaml
  assets:
    base: attachments     # /attachments
    templates: tmpl       # /attachments/tmpl: below base
    styles: /static/css   # /static/css: rooted in the project
  ```

  `base` is relative to the project root, with or without a leading slash;
  an entry that is not given is the folder of its name below `base`. A path that leads out of the
  project, such as `../elsewhere` or `/../elsewhere`, is an error. The Images
  pane of `folio web` lists the `images` folder, and folio's own stylesheets
  live in `folio/` inside the `styles` folder.
- A built-in target-group suffix on a file or folder name marks it for one audience.
  A variant file supersedes its plain counterpart for the matching audience,
  and the flattener wraps variant content in a div of that audience's class. That
  div is conditional like any other: it is kept for the audience of that name
  or one that lists the class under `show:`.
- A file or folder whose name ends in an audience's `audience-template`
  variable (say `chapter1_DEV` when the `vars` of `dev` say `audience-template: _DEV`)
  belongs to that audience: a render for any other audience leaves it out,
  with everything below it.
- Pages can be written as `.qmd` or `.md`.

## Repository layout

```
main.go                 command wiring: flags, registration
internal/cli/           the exit-status guard every command body is wrapped in
internal/config/        folio.yml: formats, audiences, topics, the render matrix, selections
internal/foliocore/        front matter, page scans, ordering, and the old Quarto profiles, for migrate
internal/bookmaker/     folder tree → one flat document, headings demoted by depth in print
internal/markdown/      the Markdown parser (goldmark plus divs, spans, attributes, callouts) and the conditional filter
internal/shortcode/     include, var, pagebreak
internal/build/         a render: flatten, parse, filter, write; the brand
internal/site/          the website writer
internal/docx/          the DOCX writer
internal/docrender/     PDF layout, covers, and the Markdown → PDF input
internal/svgimage/      SVG → PNG for DOCX and PDF: resvg as WebAssembly (Rust source in resvg/)
internal/project/       the editable page tree behind the web UI
internal/gitrepo/       the `git` command behind the web UI's Git pane
internal/selfupdate/    finding, checking and installing a new release
web/                    the local web UI: server, settings (CUE), copyediting
lint/ render/ publish/ migrate/ initialize/ web/ preview/ upgrade/   the leaf commands (initialize/ is `folio init`)
spec.yaml, spec-*.yaml  the specification each package implements
testdata/               a miniature project and the flattener's golden files
```

`WALKTHROUGH.md` reads the whole codebase once, in dependency order, and
explains why each piece exists. Start there if you intend to change something.

## Development

```sh
go test ./...
go vet ./...
```

The specification lives in `spec.yaml` (project-wide constraints) and one
`spec-<command>.yaml` per subcommand, written in the
[acai feature-spec format](./acai-feature-spec.yaml) documented in this
repository. Code comments reference requirements by id, e.g. `BOOKS.2-1`. When
behaviour changes, change the spec with it.

SVG images are drawn by resvg, compiled to WebAssembly and committed as
`internal/svgimage/resvg.wasm.gz`, so building folio needs only Go. To update
resvg, change its version in `internal/svgimage/resvg/Cargo.toml` and run
`go generate ./internal/svgimage`, which needs Rust with the
`wasm32-unknown-unknown` target (`rustup target add wasm32-unknown-unknown`).
Update `internal/svgimage/resvg/THIRD_PARTY.md` with it.

`.github/workflows/vulncheck.yml` checks the dependencies for known
vulnerabilities on every push and pull request and once a day: Go with
govulncheck, resvg's `Cargo.lock` and the embedded Fuse.js with osv-scanner.
Fuse.js is copied in (`internal/site/assets/fuse-worker.mjs` and `fuse.worker.mjs`);
`internal/site/package.json` and its lockfile name its version for the scan.
To update Fuse.js, replace the file, change the version there and run
`npm install --package-lock-only` in `internal/site`.

Releases are cut by `.github/workflows/release.yml` when a pull request is
merged into `main` (a push to `main` that is not a PR merge releases nothing):
it vets, tests, cross-compiles the six targets (Linux, macOS and Windows,
each for amd64 and arm64), builds the Windows setup program, and publishes a
release with checksums. `SHA256SUMS.txt` is signed keylessly with cosign through the
workflow's GitHub OIDC token, so no signing key is stored anywhere; the
signature is only accepted from `release.yml` on `main`, which is why a manual
run must be started on `main`. The same workflow writes GitHub artifact
attestations through `actions/attest`: build provenance for every released file
and binary, and one SBOM attestation per platform. Versions follow [SemVer](https://semver.org)
with the major version held at 0: label a PR `semver:minor` when it adds or
improves a feature, which bumps the minor version; a PR with only fixes
(`semver:patch` or no label) bumps the patch level. A manual run of the
workflow can pick the bump or set an exact `v0.Y.Z` version.

## Origins

`folio web` is the [quarto-sorter](https://github.com/christophberger-ailab/quarto-sorter)
tool merged into `folio`; `internal/bookmaker` is a copy of the
[quarto-bookmaker](https://github.com/christophberger-ailab/quarto-bookmaker)
internal package (MIT), which Go's `internal` rule prevents importing directly.
Keep changes to it in sync with upstream.

## License

BSD 3-Clause — see [LICENSE](./LICENSE).

The web UI bundles third-party front-end libraries, each under its own license:
CodeMirror 5 (MIT, with its license text at
`web/assets/static/codemirror/LICENSE`), marked (MIT), Sortable (MIT), and htmx
(Zero-Clause BSD).
