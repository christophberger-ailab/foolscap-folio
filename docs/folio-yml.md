# folio.yml reference

`folio.yml` configures a folio project: what it renders into (formats), for whom (audiences), and from which folders (topics). It sits in the project's root folder. Every key is optional; a project without the file renders on the defaults described here.

## The file

- **Name.** folio looks for `folio.yml`, `_folio.yml`, `folio.yaml` and `_folio.yaml`, in that order, and last for `qm.yml`, the name from before folio was called folio. The first one found is used.
- **Syntax.** The file is YAML. Block style is recommended, and it is what folio writes and this help shows; flow style (`{key: value}`, `[a, b]`) is read too.
- **Checking.** An unknown key, a value of the wrong kind, an output type folio cannot write and a name that refers to an undefined format, audience or topic are errors, reported with the file and line. folio refuses to render on a file with errors rather than guess.
- **Order.** Formats, audiences, topics and publish destinations are maps whose order counts: it is the order `folio web` lists them in and the order a render runs them in.
- **Empty entries.** A map entry may be empty (`std:` or `std: {}`). A plain list of names (`- std`, `- admin` under `audiences:`) is the same as a map of empty entries.

### Without folio.yml

A project without the file renders as if it said:

- one format, `web`, a website;
- one audience, `all`;
- one topic per top-level folder that holds a `.md` or `.qmd` page, named like the folder.

When the project has no such folders but has pages in its root, the whole tree is one topic, named after the project folder, rendered to a website, a DOCX and a PDF.

### The local file

`folio-local.yml` (or `_folio-local.yml`, `folio-local.yaml`, `_folio-local.yaml`) beside `folio.yml` holds settings for this machine alone, and is meant to stay out of version control. It is laid over `folio.yml` before the file is read: maps are merged key by key, and any other value in the local file (a string, a number, a list) replaces the one in `folio.yml`. A typical use is a port of your own:

```yaml
web:
  port: 8299
```

## Example

```yaml
title: IT-Handbuch
lang: de
footer: "{title} · {date}"
ignore:
  - "_*"
  - ".*"
vars:
  product: Platform 3

formats:
  web:
    type: html
    show:
      - explanation
    numbered_figures: true
  handout:
    type:
      - docx
      - pdf
    toc: true
    template: assets/templates/Template.docx

audiences:
  std: {}
  admin:
    title: Admins
    show:
      - admin
    vars:
      suffix: _ADMIN

topics:
  onboarding:
    cover: "assets/covers/onboarding{suffix}.png"
  sysadmin:
    folder: systemadministration
    audiences:
      - std

web:
  port: 8200
preview:
  port: 8300

publish:
  site:
    type: ssh
    host: www.example.com
    path: /var/www/handbuch
    formats:
      - web
  share:
    type: folder
    path: /mnt/share/handbuch
    formats:
      - handout
```

## Top-level keys

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `title` | string | none | The project's title. Also the variable `{title}`, unless `vars` defines one. |
| `lang` | string | none | The language of the content, such as `en`, `de` or `pt-BR`. It picks the callout titles, the "Part", "Chapter" and "Figure" prefixes and the date format. |
| `output` | path | `_output` | The folder every format writes below, relative to the project root. It is always left out of the page tree and of renders. |
| `vars` | map of strings | none | Project variables; see [Variables and placeholders](#variables-and-placeholders). |
| `footer` | string | none | The text at the foot of every page of a website, in Markdown, with placeholders. A format can have its own. |
| `ignore` | list of patterns | none | Paths that renders, previews and `folio web` leave out, written like the lines of a `.gitignore` (`_*`, `drafts/`, `!keep.md`). `folio init` writes `"_*"` and `".*"`. The output folder, `_build` and `.git` are always left out. |
| `assets` | map | see [assets](#assets) | Where the project's images, stylesheets, fonts, logos and templates are. |
| `formats` | map | `web` (`type: html`) | The output formats; see [formats](#formats). |
| `audiences` | map | `all: {}` | The audiences; see [audiences](#audiences). |
| `topics` | map | one per content folder | The topics; see [topics](#topics). |
| `bundles` | map | none | Topics rendered together as one book; see [bundles](#bundles). |
| `web` | map | `localhost`, port 8199 | Where `folio web` listens; see [web and preview](#web-and-preview). |
| `preview` | map | `localhost`, port 8198 | Where `folio preview` listens. |
| `publish` | map | none | Where `folio publish` copies the output to; see [publish](#publish). |

## formats

Each entry of `formats` is an output format, keyed by a name you choose. A render produces one point of the matrix *topic × format × audience*.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `type` | string or list | from the name | What the format writes: `html` (a website), `docx`, `pdf`, or a list of `docx` and `pdf`, written from the same document. `html` cannot be combined with another type. Without `type`, a format named `docx`, `word`, `handout` or `handbook` is DOCX, one named `pdf` is PDF, and any other is a website. |
| `show` | list of classes | none | The conditional classes this format keeps; see [conditional content](#conditional-content). |
| `toc` | bool | `false` | Put a table of contents into a document. |
| `section_prefix` | bool | `false` | Put "Part n:" (in the project's language) before the titles of a document's sections. |
| `chapter_prefix` | bool | `false` | Put "Chapter n:" before the titles of a document's chapters. |
| `numbered_headings` | bool | `false` | Number chapters and the headings below them: "1.2 Title". A website numbers each topic on its own. |
| `chapters_per_part` | bool | `false` | Number chapters within each section, after the section's number: "Chapter 2.1", "2.1.3 Title". |
| `numbered_figures` | bool | `false` | Number figures through a document or a website's topic: "Figure 3: Caption". |
| `template` | path | none | A reference DOCX whose styles, page setup, headers and footers the DOCX output takes over. |
| `dir` | path | `<output>/<format name>` | The folder the format writes into, relative to the project root or absolute. Placeholders allowed. A website with several audiences writes one site per audience, into `<dir>-<audience>`, unless `dir` holds a placeholder that keeps them apart. |
| `file` | string | `{topic}`, or `{topic}-{audience}` with several audiences | The file name of a document, without extension. Placeholders allowed. |
| `css` | list of paths | none | Stylesheets, relative to the project root, that a website links after its own. They are copied as they are, so an `.scss` file must be plain CSS. Websites only. Placeholders allowed. |
| `footer` | string | the project's `footer` | The page footer for this format. |
| `subpages` | bool | `false` | End every page of a website that has subpages in a table of them, as a `::: subpages` block at its end would; a page with a `subpages` block of its own has the table there instead. Websites only. |
| `topics` | list of names | all | The only topics this format renders. |
| `audiences` | list of names | all | The only audiences this format renders for. |
| `vars` | map of strings | none | Variables of this format. |

A website covers every topic it is allowed at once and is rendered once per audience. A document format is rendered once per topic and audience.

## audiences

Each entry of `audiences` is a target group, keyed by a name you choose.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `title` | string | the name | The label `folio web` shows for the audience. |
| `show` | list of classes | none | The conditional classes this audience keeps, besides its own name. |
| `vars` | map of strings | none | Variables of this audience. |

The variable `audience-template` has a special meaning: a folder or page whose name (without extension) ends in another audience's `audience-template`, ignoring case, is left out of a render for this audience. With `audience-template: _ADMIN` among the `vars` of `admin`, the page `chapter1_ADMIN.md` appears only in renders for `admin`.

## topics

Each entry of `topics` is a content folder that renders into a book of its own. Listing topics pins them down: a folder added later becomes a topic only once it is listed. Without `topics`, every top-level content folder is one.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `folder` | path | the name | The content folder, relative to the project root. |
| `title` | string | the folder's index page title | The topic's title. |
| `cover` | path | none | An image put in front of a document as its cover. Placeholders allowed. |
| `formats` | list of names | all | The only formats this topic is rendered in. |
| `audiences` | list of names | all | The only audiences this topic is rendered for. |
| `vars` | map of strings | none | Variables of this topic. |

**The topic `all`.** A topic named `all` is not a folder. Declared in `folio.yml`, with its own `formats` and `audiences`, it puts every topic into each website it takes part in, whatever the single topics restrict themselves to. On the command line, `--topic all` means every topic.

## bundles

Each entry of `bundles` renders several topics as one, keyed by a name you choose: in a document format, one DOCX or PDF with each topic as a volume; in a website format, one site of those topics alone. A user guide and an admin guide, say, become one book:

```yaml
bundles:
  superguide:
    title: Superguide
    subtitle: All you need to know
    topics:
      - user
      - admin
```

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `topics` | list of names | required | The topics, in the order of their volumes. |
| `title` | string | the name | The title on the document's cover, and the website's title. |
| `subtitle` | string | none | The subtitle on the document's cover. |
| `cover` | path | none | An image put in front of the document as its cover. Placeholders allowed. |
| `formats` | list of names | all | The only formats this bundle is rendered in. |
| `audiences` | list of names | all | The only audiences this bundle is rendered for. |
| `vars` | map of strings | none | Variables of this bundle. |

A bundle's document has one table of contents for all its volumes. Each volume opens on its topic's cover, as the topic's own document has it: the topic's `cover`, or else the topic's `meta: coverpage` template with the topic's title and subtitle. A page of its own with the topic's title follows, set larger than a section's, followed by the topic's index page and then its sections and chapters, numbered as the topic's own book is. Without the bundle's own `cover`, its front cover is drawn from `_brand.yml`'s `meta: bundle-coverpage` template, or else from `meta: coverpage`. A topic that is not for an audience is left out of that audience's bundle.

A bundle is named like a topic: `folio render superguide` renders it alone, and a format's `topics` list may name it. The variable `{topic}` is the bundle's name, and so is `{bundle}`, so the document is written to `superguide.pdf` by default. A bundle's website goes into `<dir>-<bundle>` beside the project's site, unless the format's `dir` holds a placeholder. A bundle's name must not be a topic's, nor `all`.

## Conditional content

A block (`::: name`) or span (`[text]{.name}`) whose class is *conditional* appears only in some renders:

- A **format class** is one that some format's `show` names. Content carrying it is kept when the format being rendered shows it.
- An **audience class** is the name of an audience or one that some audience's `show` names. Content carrying it is kept when the audience being rendered is that one or shows it.
- Content with both kinds must pass both checks. Classes that no `show` names and that are not audience names do not affect what is kept.

## Variables and placeholders

Variables come from these places, a later one overriding an earlier one: the project's `vars`, the topic's, the audience's, the format's, then the project's `_variables.yml` (nested keys joined with dots, `metadata.version`), and last the page's own front matter. folio adds `topic`, `format`, `audience`, `today` (the current date), `now` (the current date and time), `date` (the given `date`, else today) and `title` (from the top-level `title`, unless a variable of that name exists). In pages, footers, titles and templates, `date`, `today` and `now` are written in the variable `date_format` (or `date-format`): `iso` (the default, `2026-12-17` and `2026-12-17T14:42`) or a pattern of `YYYY`, `YY`, `MON` (the month's name in the project's language), `MM`, `M`, `DD` and `D`, such as `D. MON YYYY`; `now` adds the time after a space. In the placeholders of `dir`, `file`, `css` and `cover`, `today` is always YYYY-MM-DD.

In pages, `{{< var name >}}` and `{{name}}` insert a variable. In `folio.yml`, the values of `dir`, `file`, `css`, `cover` and `footer` may contain `{name}` or `{{name}}` placeholders. A placeholder naming no variable is an error in `dir`, `file` and `cover`; in pages, footers, titles and templates it is left empty, with a warning.

## assets

`assets` names the folders of the project's media. Asset folders hold media and no pages, so they are never topics. Each entry is a path; `base` is relative to the project root, and every other entry is relative to `base`, or to the project root when it starts with `/`. A path that leads outside the project is an error.

| Key | Default | Holds |
| --- | --- | --- |
| `base` | `assets` | The asset folders below. |
| `fonts` | `<base>/fonts` | Fonts. |
| `images` | `<base>/images` | Images; the Images pane of `folio web` lists this folder. |
| `logos` | `<base>/logos` | Logos. |
| `styles` | `<base>/styles` | Stylesheets. The preview stylesheets are in its `folio` subfolder, as is `all.css`, which a website of every topic links. |
| `templates` | `<base>/templates` | DOCX reference templates. |

## web and preview

`web` is where `folio web` listens, `preview` where `folio preview` listens. Give each project its own ports to serve several side by side.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `baseurl` | string | `localhost` | `localhost` or a loopback address such as `127.0.0.1`. Anything else is ignored with a warning: only `--addr` can serve other machines. |
| `port` | number | 8199 for `web`, 8198 for `preview` | The TCP port, 1 to 65535. |

A changed address takes effect at the next start.

## publish

Each entry of `publish` is a destination `folio publish` and the Publish pane copy the rendered output to, keyed by a name you choose. Publishing copies what the last render wrote; it does not render on its own. When nothing is rendered yet for a destination, publishing asks to render first and lets you choose the formats, topics and audiences: the Publish pane shows the Render pane's choices with a `Render and publish` button, and `folio publish` asks on the terminal. Files at the destination that the output lacks are left alone.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `type` | `folder` or `ssh` | required | A local folder, or a folder on a host reached with `ssh`. |
| `path` | path | required | The folder copied into: local, relative to the project root, for `folder`; on the host for `ssh`. |
| `host` | string | required for `ssh` | What `ssh` connects to: `user@example.com` or a host alias from `~/.ssh/config`. Not allowed on a `folder` destination. The host needs a POSIX shell and `tar`. |
| `formats` | list of names | all | The formats whose output goes to this destination. |
