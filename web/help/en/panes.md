# The panes beside the editor

Beside the editor stands a dock of panes, each behind a tab:

- `Preview` shows the [Markdown preview](preview.md).
- `Copyedit` shows the [copyediting tool](copyedit.md).
- `Comments` lists the comments of the page (see below).
- `Render` [renders the project](render.md).
- `Git` shows [the changes since the last commit](git.md).
- `Images` lists the project's images (see below).
- `Bookmarks` lists the bookmarked pages (see below). It joins the dock with the first bookmark.
- `Lint` lists what `folio lint` finds in the project (see below). It joins the dock with the first finding.
- `Publish` copies the rendered output to the destinations `folio.yml` names under `publish:` (see below).
- `Scratchpad` holds text you paste into it, one editable entry per paste, each with a 🗑️ to remove it. Click the pane and paste. The entries stay in the browser tab, through switching to *Config* and back, and are gone when the tab is closed.
- `Help` shows this help.

## Tabs and groups

Panes are gathered in groups. A group shows one pane at a time: click a tab to bring its pane to the front.

Drag a tab to rearrange the panes, the way editor tabs move in VS Code:

- Drop it among the tabs of a group to move it there, at the place you drop it. This also reorders the tabs of a group.
- Drop it near the left or right edge of a group to put it in a group of its own beside that group.
- Drop it near the top or bottom edge of a group to put it above or below that group.

While you drag, the part of the group the pane would take is shaded. A group whose last tab is moved away disappears.

## Closing and opening panes

Tabs have no close button, so a click on a tab never closes its pane by accident. Close a pane from the `Panes ▾` menu, or with a middle click on its tab. When the last pane is closed, the editor takes the whole width.

The `Panes ▾` menu in the top bar lists every pane, with a tick beside the open ones. Pick a closed pane to open it, an open one to close it. `Reset layout` puts every pane back in one group.

## The comments pane

The comments pane lists the [comments](editor.md) of the page in the editor, in the order they stand, each with who wrote it and when, its text, the passage it is about, and its replies. It follows the editor as you type.

- A comment you add with the editor's `+` opens here, in a field ready to type into.
- Click a comment or a reply, anywhere but on its buttons, to put the cursor at its text in the editor.
- `Edit`, shown on the comments and replies signed with [your name](settings.md), turns the text into a field right in the pane, so you do not have to write among the markers in the page. `Save` or `Enter` writes it into the page; `Cancel` or `Escape` leaves the comment as it was.
- `Reply` opens the same field for a new reply. It is written after the last reply, signed with your name and the date, when you save it; a reply left empty is not written.
- A comment is kept on one line: line breaks you type become spaces.
- While a field is open, the list does not follow the editor. If the comment was changed in the editor meanwhile, your text is not saved and you are told so.
- `Ctrl-Z` in the editor takes a saved edit or reply back.
- `Remove` removes the comment and its replies after asking; the commented text stays.

Below the comments, the pane lists the TODOs written inside HTML comments, such as `<!-- ==TODO== Explain the setup, see [the docs](https://example.com). -->`. Each shows the comment's text rendered as Markdown, so its links can be clicked; they open in a new browser tab. Click a TODO anywhere but on a link to put the cursor at it in the editor.

While the page holds a comment or a TODO in a comment, the `Comments` tab carries a red bullet, even when another pane is in front.

## The images pane

The images pane lists the images in the project's images folder (`assets/images` unless `assets` in `folio.yml` names another) and its subfolders. Above the list you find:

- The view menu: `List` shows each image's name with a tiny thumbnail, `Small thumbnails` shows a grid, and `Large thumbnails` shows one image per row, as wide as the pane.
- The sort menu: by name or by the date modified, each ascending (↑) or descending (↓).
- The search box: type part of a file name, and the list keeps only the images whose name contains it, ignoring case. Clear the box to see them all again.

Click the `+` at an image's top right corner to insert a link to it at the cursor in the editor, such as `![](/assets/images/diagram.png)`. The cursor lands between the brackets, so you can type the image's description right away. If text stands beside the cursor on its line, the image is inline and the link gets `{height=1.5em}`, so the image is as high as the text around it; change or remove the height as you like. `Ctrl-Z` takes the link back.

The list follows the folder: an image you add, change, or delete shows up there. Files and folders whose names start with `.` or `_` are left out. If you used folio before this pane existed, open it from the `Panes ▾` menu.

## The bookmarks pane

The bookmarks pane lists every page bookmarked with the editor's 🔖 button, with its title and path. Click one to open it.

## The lint pane

The lint pane lists what `folio lint` finds in the whole project: unclosed `:::` blocks, stray h1 headings, cross-references that link nowhere or to more than one place, and figures that cannot be referenced because a heading or figure of their page has their identifier already. Click a finding to open its page with the cursor at its line.

The project is linted again every 10 seconds, whether the pane is in front or not; `lint: interval:` in the [settings](settings.md) sets another number of seconds, and `0` lints only when the pane comes into view. While there are findings, the `Lint` tab carries a red bullet.

## The help pane

The help pane shows these pages. Links between help pages open in the pane itself; a link to a web site opens in a new browser tab. Above the page you find:

- `◀ Back` returns to the help page you read before.
- `Contents` brings you to the table of contents.
- The dropdown jumps to any help topic.
- The language menu switches the help between English and German. The help starts in your system's language when it has that language, and in English otherwise; once you pick one, it keeps your choice.

The pane remembers the page you were reading, also across sessions. It is there even when no page is open, so you can read the help before you open a project or select a page.

## Resizing

- The divider between the editor and the dock changes the width of both.
- The line between two groups moves room from one to the other.

The tree on the far left has a divider of its own as well.

## Remembered

Which panes are open, how they are grouped and arranged, which tab is in front, and the sizes are remembered across page switches, reloads, and sessions.

Back to [Contents](index.md).

## The publish pane

The publish pane lists the destinations of the project's `folio.yml`, under `publish:`, each by its name and where it goes:

```yaml
publish:
  MySite:
    type: ssh
    host: me@example.com
    path: /var/www/docs
    formats:
      - web
  Share:
    type: folder
    path: /mnt/share/docs
    formats:
      - pdf
      - docx
```

Tick the ones you want and click `Publish`. It copies what the last [render](render.md) wrote. If nothing is rendered yet for a ticked destination, the pane shows the render choices instead, with the formats that destination takes ticked: pick the topics, audiences and formats and click `Render and publish`. `formats` picks the formats a destination takes, the website for the web server and the documents for the share above; without it, every format goes. Each format's folder keeps its name: `_output/web` lands in `/var/www/docs/web`. A destination of type `ssh` is reached with your system's `ssh`, set up as for a terminal. When ssh asks for a password, a key's passphrase, or whether to trust a new host, the question shows in the pane: type the answer and click `Send`, or `Cancel` to skip that destination. `folio publish MySite` does the same in a terminal.
