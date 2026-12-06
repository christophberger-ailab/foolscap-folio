---
bot: false
---

# Foolscap Folio: Build and Manage Technical Documentation

<p align="center">
<img src="./docs/images/foolscapfolio.png" alt="Foolscap Folio logo">
</p>

Foolscap Folio turns a tree of pages in extended Markdown into a website, Word documents and PDFs. 

"Extended" means mostly YAML frontmatter and `:::`-style blocks "borrowed" from Quarto. Blocks in Foolscap Folio mostly control conditional content, except for callout blocks. 

History: I was looking for a tool that can produces websites and PDF/DOCX from the same source with moderate effort. I came across Quarto, which does most of what I want, but the friction never went fully away; Quarto is build for scientific writing, after all, while I'm looking for other properties. Then I decided to pick the parts I need (which is, say, 10% of Quarto's functionality) and have a clanker write it in Go with no dependencies on external tools like Pandoc. As a result, Foolscap Folio is fast like heck, as it is streamlined for the job I need it for, and it has a nice web UI. 

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/images/folio_web_dark.png">
  <img alt="folio web" src="./docs/images/folio_web.png">
</picture>

## This project uses heavy AI assistance

Virtually all the code is written by an LLM. I do the thinking and planning, I tell the bot what's to be code, the bot codes it.

This README is written by me. For the bot's view of this project, see [README_BY_THE_BOT.md](./README_BY_THE_BOT.md). 

## Is it for me? 

Foolscap Folio is for you, if you look for an easy to use authoring tool that generates static web sites, PDFs, and Word docs from your Markdown files.

It's not for you if you look for a big, fully-fledged authoring system. 

## Features you might adore

### Foolscap Folio extends Markdown with:

- **Conditional blocks:** Write for separate audiences, or about separate product versions, or whatever partial separation of content you have. As an example, I write documentation that can serve as learning material with `::: tutorial` blocks included, or as handbook with `::: howto` blocks included. (See [Diátaxis](https://diataxis.fr) for the difference between the two and between them and references and explanations.)
- **Callouts blocks:** Write `::: callout` to open a callout block. Use suffixes like `-note`, `-important`, etc. to give them a specific color and heading.  
- **Todos:** Write `==TODO==` or `<!-- ==TODO== -->` to mark todos. They'll render in the web UI, and in the preview and rendering output if you pass `--draft`. 
- **Comments:** Add Word-style comments in the web UI: Mark some text in the editor and click on the plus button that pops up at the right edge of the editor. Write the comment right into the (specifically formatted) HTML comment or use the Comments pane for convenience. This is a suitable way of discussing documents with teammates. It's not as direct as commenting a Word doc on Sharepoint, but with Git push and pull, your comments reach your teammates and vice versa. 
- **Page order in the frontmatter:** A common nuisance with taming a bunch of Markdown files is that the filenames don't reveal the page order, unless you prefix each filename with a chapter or section number. Good luck with inserting a new file in the middle of a chapter with many sections. Foolscap Folio keeps the page order in the frontmatter, and the web UI assist with rearranging them: Just grab the handle of a file in the file tree, and drag and drop it where you want. Or insert or remove a file. Foolscap Folio takes care of updating the order numbers in the frontmatter (and this kind of change is better trackable in Git than mass file renames, if you ask me).
- **Marked pages:** Foolscap Folio marks new pages with a 🆕 (new) emoji in the file tree. And you can set bookmarks 🔖 on pages. They'll show up in the file tree, as well as indicators for comments or todos on a page. 

### Foolscap Folio renders your Markdown tree to:

- **A static website:** Pages complete with navigation (top-level menu in the header, full menu in the left sidebar) and a ToC for each page. 
- **PDF and DOCX:** Turn your documents into books. PDF because that's the ultimate print format, and DOCX if your customers insisit on receiving editable material and are caught in the Microsoft ecosystem. 

### Nice things Foolscap Folio does:

- **A web UI:** Edit your documents in a web UI with the sorted file tree to the left, and an instant preview to the right. 
- **Easy image management:** Put your images, screenshots, etc. in `/assets/images`, and they will appear in the Images pane in the web UI. Place the cursor, and click the plus button on an image in the Images pane to insert a Markdown link right there.
- **Cross-references:** Add durable cross-references to chapters or sections. They'll continue to work even if you rename the heading or the file. 
- **Use your branding:** Foolscap Folio implements much of the [brand.yml](https://posit-dev.github.io/brand-yml/) styling convention. If you already have a `_brand.yml`, your Foolscap Folio web page will show your branding. 
- **Coverpage generation:** For PDF and DOCX output, you can specify an SVG file as the book cover. If the SVG contains text fields with the id's `title` and `subtitle`, Foolscap Folio will place the project's title and subtitle there. 
- **Copyediting:** Use LLMs to copyedit your pages. Add custom editing tasks or rely on the default set (which consists of basic spelling and grammar checks and style checks derived from the book "Style: Lessons in Clarity and Grace" by Joseph M. Williams). 


## Quick start

### Install Foolscap Folio

Linux and macOS with Homebrew:

```sh
brew trust christophberger-ailab/tap
brew install christophberger-ailab/tap/folio
```


Windows:

```
scoop bucket add folio https://github.com/christophberger-ailab/scoop-bucket
scoop install folio                                   
```

Note: Winget and Choco don't work as I haven't yet signed and uploaded the project to the Windows Package Manager (and probably never will due to the associated cost). 

### Initialize a project

Run

```sh
foio init
```

on an empty folder or an existing tree of Markdown files. Folio will generate a `folio.yml` with standard configuration, a `_brand.yml` for adding branding based on [brand.yml](https://posit-dev.github.io/brand-yml/), and an `index.md` file.

#### Create a demo project

In an empty directory, call 

```sh
folio init --demo
```

to create a project that demonstrates a few functionalities of Foolscap Folio.

### Start the web UI

Foolscap Folio provides a web view with editor, sortable file tree, preview pane, copyediting pane, image pane, Git pane, and more. 

Run 

```sh
folio web
```

to start the web editor. `folio web` posts its URL in the output; Ctrl-Click (or Cmd-Click on a Mac) the URL to open the web view in the browser.

### Get a preview

The web view is purely optional. You can edit Markdown files in your preferred editor and run

```sh
folio preview
```

to see a live preview of your docs. 

### Render a website, PDF, or DOCX

To render a document in all configured output formats, run

```sh
folio render
```

An output format is configurable and determines the technical format (HTML, PDF, and DOCX are currently supported) as well as what parts of the source document to include. 

To specify what parts of a document go into which output format, use Folio Blocks (see the next section).

## Foolscap Folio's Markdown extensions

Foolscap Folio uses the Commonmark-compliant [`yuin/goldmark`](https://github.com/yuin/goldmark/) to render Markdown. 

In addition to Commonmark Markdown, Foolscap Folio supports a few custom extensions.

Some of these are built on a custom block syntax.

### The Foolscap Folio block syntax

A "Folio block" is similar to a code block but uses colons instead of backticks:

```
::: blocktype [attribute=value]
A Folio block
:::
```

If these look familiar, it's because the syntax is borrowed from [Quarto](https://quarto.org/).

### Callout blocks

The following snippet creates a callout with heading "Note" on a colored background:

```
::: callout-note
This is a note
:::
```

Other callout types are `tip`, `important`, `warning`, and `caution`.

### Conditional blocks

These are relevant to output formats. Assume you have configured two output formats "tutorial" and "handbook" in `folio.yml` like so:

```
formats:
  tutorial:
    show:
      - explanation
      - tutorial
  handbook:
    show:
      - explanation
      - howto
```    

Your doc contains:

```
::: explanation
# The topic explained

<An explanation>
:::

::: tutorial
## Step-by-step: a guided walkthrough

<Steps with explanations>
:::

::: howto
## Steps: 

<Brief how-to steps without explanations>
:::
```

Then rendering a tutorial would include `explanation` and `tutorial` blocks, leaving out `howto` blocks, while rendering a handbook would include `explanation` and `howto` blocks, omitting `tutorial`blocks.

## Foolscap folio's features

==TODO== This section is WIP; See 

- [the bot's readme](./README_BY_THE_BOT.md)
- or the help pane in `folio web` for more info.

## About the Name

Foolscap folio is an old British paper size. A foolscap folio sheet of writing paper measures 8" x 13" (203mm x 230mm), while a sheet for printing purposes measures 8.5" x 13.5" (216mm x 343mm).

On the origin of the paper format, Wikipedia [writes](https://en.wikipedia.org/wiki/Foolscap_folio#Europe):

> Foolscap was named after the fool's cap and bells watermark commonly used from the 15th century onwards on paper of these dimensions. The earliest example of such paper was made in Germany in 1479. Unsubstantiated anecdotes suggest that this watermark was introduced to England in 1580 by John Spilman, a German who established a papermill at Dartford, Kent.
> 
> The general pattern of the mark was used by Dutch and English papermakers in the late 17th and 18th centuries, and as early as 1674 the term "foolscap" was being used to designate a specific size of paper regardless of its watermark.


## License

BSD 3-Clause — see [LICENSE](./LICENSE).

The web UI bundles third-party front-end libraries, each under its own license:
CodeMirror 5 (MIT, with its license text at
`web/assets/static/codemirror/LICENSE`), marked (MIT), Sortable (MIT), and htmx
(Zero-Clause BSD).
