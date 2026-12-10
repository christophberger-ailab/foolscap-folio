# config.cue reference

`config.cue` is folio's own settings file. Unlike `folio.yml`, it belongs to you rather than to a project: it holds what `folio web` remembers between runs, your copyediting setup, and texts that every project you render uses.

## The file

- **Place.** `<user config dir>/folio/config.cue`: `~/.config/folio/config.cue` on Linux, `~/Library/Application Support/folio/config.cue` on macOS, `%AppData%\folio\config.cue` on Windows. A `qm` folder from before folio was called folio is moved to `folio` once.
- **Created on first start** with the defaults. Settings files in the older JSON format found there are carried over once and renamed to `*.migrated`.
- **Private.** It can hold API keys, so it is readable by you alone.
- **Beside it.** The folder also holds `custom-css/`, the stylesheets the preview can use, and may hold `_brand.yml`, which styles every project that has no brand file of its own.
- **Editing.** Edit it on the `config.cue` tab of the Config page or with any text editor. folio rewrites the whole file whenever a setting changes in the web UI, so comments you add among the settings are lost; the values you write are kept.
- **Errors.** If the file does not check out, `folio web` stops and reports the file, line and column, rather than overwrite the only copy of your settings. Fix the line and start again.

## Syntax

The file is written in [CUE](https://cuelang.org), a superset of JSON. What matters for editing:

- Fields are `name: value`. Braces group fields; commas between fields on separate lines are optional. `a: b: 1` is short for `a: {b: 1}`.
- Strings are in double quotes, lists in brackets: `["a", "b"]`.
- Comments start with `//`.
- `#Name: {...}` is a definition, a schema: it says which fields a value may have and of what kind. Definitions are *closed*, so a field they do not name is an error.
- In a definition, `string | *"x"` means "a string, `"x"` if left out", and `"a" | "b"` means one of these values. `=~"^https://"` means a string matching that regular expression, `!=""` one that is not empty.

## Structure

The file has three parts:

1. **A header** of comments saying what the file is.
2. **The schema**: `#Config` and the definitions it uses. folio writes it on every save, so it always matches the folio you run. Do not edit it; your changes would be overwritten.
3. **The settings**, after the line `config: #Config & {`. This is the part to edit. Every read checks it against the schema.

A field left out of the settings is not an error: it takes its default, and a list or map left out is empty.

```cue
config: #Config & {
	recent: ["/home/me/docs/handbook"]
	projects: "/home/me/docs/handbook": {
		topics: ["onboarding"]
		audiences: onboarding: ["std"]
		formats: ["web"]
		page: "onboarding/index.md"
	}
	preview: css: "custom.css"
	editor: command: "code {root} --goto {file}"
	user: name: "Jane Doe"
	update: check: "weekly"
	lint: interval: 30
	callouts: fr: {note: "Remarque", tip: "Astuce"}
	strings: fr: {chapter_prefix: "Chapitre"}
	copyedit: {
		mode: "batched"
		active: "claude"
		connections: [{id: "claude", name: "Claude", kind: "anthropic", baseURL: "https://api.anthropic.com/v1", model: "claude-sonnet-5-5", key: "sk-..."}]
		prompts: [{id: "spelling", title: "Spelling", prompt: "Fix spelling mistakes."}]
		selected: ["spelling"]
	}
}
```

## Settings

### recent

A list of project folders, most recent first: the projects the Open field offers.

### projects

What `folio web` remembers per project, keyed by the project's folder:

| Field | Type | Meaning |
| --- | --- | --- |
| `topics` | list of strings | The topics selected in the Render pane. |
| `audiences` | map of topic to list of strings | The audiences selected per topic. |
| `formats` | list of strings | The formats selected. |
| `draft` | bool | Whether a render is a draft, as `folio render --draft` makes it. Left out when false. |
| `page` | string | The page last open in the editor, relative to the project folder. Default `""`. |

### preview

| Field | Default | Meaning |
| --- | --- | --- |
| `css` | `"custom.css"` | The stylesheet in `custom-css/` beside this file that the preview is shown in. |

### editor

| Field | Default | Meaning |
| --- | --- | --- |
| `command` | `"code {root} --goto {file}"` | The command line the top bar's Editor button runs. `{root}` is the project folder, `{file}` the page open in the app. An argument naming `{file}`, with an option right before it, is left out when no page is open. Quotes keep an argument with spaces together. |
| `image` | the system's own way of opening a file | The command line a double-click on an image in the preview runs. `{file}` is the image, `{root}` the project folder. |

### user

| Field | Default | Meaning |
| --- | --- | --- |
| `name` | `""` | The name your comments are signed with. Empty means the name you are logged in to the computer with. |

### update

| Field | Default | Meaning |
| --- | --- | --- |
| `source` | folio's GitHub releases | Where folio looks for new releases: the URL of the newest release's description as GitHub's REST API gives it (Gitea and Forgejo give the same). Only `https` is accepted. |
| `check` | `"daily"` | How often `folio web` looks for a new release: `"hourly"`, `"daily"`, `"weekly"` or `"never"`. `folio upgrade` looks whenever it runs. |

### lint

| Field | Default | Meaning |
| --- | --- | --- |
| `interval` | `10` | How many seconds the [Lint pane](panes.md) waits between two runs of the linter over the project. `0` lints only when the pane comes into view. |

### callouts

The titles of callouts that have no title of their own, per language and callout type. The language is the project's `lang` in `folio.yml`. English and German come filled in.

```cue
callouts: fr: {note: "Remarque", tip: "Astuce", warning: "Avertissement", important: "Important", caution: "Attention"}
```

Each language may set `note`, `tip`, `warning`, `important` and `caution`. A type a language leaves out, or a language that is missing, falls back to the primary language (`pt` for `pt-BR`), then to the titles folio knows itself, and last to English.

### strings

Texts folio puts into a document, per language, with the same fallbacks as `callouts`:

| Field | English | German | Used when a format of `folio.yml` sets |
| --- | --- | --- | --- |
| `section_prefix` | Part | Teil | `section_prefix: true` |
| `chapter_prefix` | Chapter | Kapitel | `chapter_prefix: true` |
| `figure_prefix` | Figure | Abbildung | `numbered_figures: true` |

### todos

What marks a todo: a draft render shows each one as a marker, and the editor and the preview paint it in a color of their own. Every mark is shown as it is written, `==TODO==` without its equal signs. A mark that starts or ends with a letter or digit counts only as a whole word, so `TODO` is a todo, `TODOs` is not. In a render and in the preview, marks in code do not count.

```cue
todos: ["==TODO==", "TODO", "TBD", "???"]
```

These four are what the file starts with. An empty list marks nothing.

### copyedit

The setup of the Copyedit pane.

| Field | Type | Default | Meaning |
| --- | --- | --- | --- |
| `prompts` | list of prompts | the shipped tasks | The editing tasks the pane offers. |
| `connections` | list of connections | none | The models those tasks can run on. |
| `active` | string | `""` | The `id` of the connection a run goes to. Empty means the first. |
| `mode` | `"batched"` or `"per-task"` | `"batched"` | One call carrying every selected task, or one call per task. |
| `selected` | list of strings | none | The ids of the tasks ticked in the pane. An id naming no task is ignored. |

A **prompt** has three fields, none of them empty:

| Field | Meaning |
| --- | --- |
| `id` | Set by folio when the task is added. When you write a task by hand, any text that no other task uses will do. |
| `title` | What the pane lists. |
| `prompt` | What the model is told to do with the page. |

A **connection** has these fields:

| Field | Meaning |
| --- | --- |
| `id` | Any text no other connection uses; not empty. |
| `name` | The name the pane shows; not empty. |
| `kind` | `"anthropic"` posts to `<baseURL>/messages`, `"openai"` to `<baseURL>/chat/completions`. `"copilot"` runs the GitHub Copilot CLI, which must be installed and signed in. |
| `baseURL` | The base URL (`http://` or `https://`), or the whole endpoint: the path above is added only when it is missing. Empty for `"copilot"`. |
| `model` | The model to ask for, as the provider names it; not empty. |
| `key` | The API key. A local model usually needs none, and neither does `"copilot"`, where a GitHub token here is used instead of the signed-in user. Default `""`. On the Config page the key is shown as `(stored key, not shown)`; leave that in place to keep the key. |

### web

Older versions kept the listen address here. It now belongs in the project's `folio.yml`; a `web` field still in this file is ignored.
