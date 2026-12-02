# Editing a page

Click a page in the [page tree](tree.md) to open it in the editor. The editor highlights the page's YAML frontmatter and Markdown.

## TODO markers

Every `==TODO==` on the page is highlighted in pink, also inside an HTML comment such as `<!-- ==TODO== check the numbers -->`. The [preview](preview.md) marks the same spot with a pink `TODO` marker, and the page tree marks the page with 🚧.

## Autosave

Your changes are saved automatically a moment after you stop typing. Leaving a page, reloading, or closing the tab while an edit is unsaved asks for confirmation.

If a save fails, the reason is shown as an error next to the page heading.

## Renaming the file

The heading above the editor shows the page's path. The `✎` button after it turns the file name, and only the file name, into a field: the page stays in its folder. Type the new name and press `Enter`; the page keeps its extension, `.md` or `.qmd`, if you leave it out. `Esc`, or clicking elsewhere, cancels.

- If the page has child pages in a folder of the same name, that folder is renamed too, so the children stay with it.
- A name that is already taken is refused, and the field stays open so you can correct it.
- The editor follows the file to its new name. Your unsaved text stays untouched, and autosave keeps writing to the right file.
- A page stored as `name/index.md`, which is how new pages are created, or as the older `name/index.qmd`, is named by its folder. For such a page the field holds the folder name, `/index.md` or `/index.qmd` stays as it is, and the folder is renamed together with the pages inside it.
- The project's own top-level `index.md` or `index.qmd` cannot be renamed.

## Moves while you edit

If you move or create pages in the tree while a page is open, the tree changes `order:` in that file. Your next autosave keeps both your text and the move. An `order:` that you typed into the frontmatter yourself is kept over the one the tree wrote. When this happens you are told, and `↻ Reload` brings the editor in line with the file.

## Conflicts

If the file was changed outside the browser in a way the tree cannot account for, the save is refused and the file is left as it is. You then choose:

- `↻ Reload` loads the version from disk and drops your editor text.
- `Overwrite` writes the editor's text over the file on disk.

## Reload

`↻ Reload` in the top bar, right of `Open`, reloads the page from disk. Images in the preview are fetched again too.

## Bookmarks

The 🔖 button above the editor bookmarks the open page: it writes `bookmarked: true` into the page's frontmatter. The [tree](tree.md) shows 🔖 beside the page, and the [Bookmarks pane](panes.md) lists it. Press the button again to remove the bookmark: the `bookmarked:` line goes from the frontmatter, so a page bookmarked for a while and unbookmarked before a commit shows no change. A draft render shows 🔖 on the page too.

## Spellcheck

The `✓ Spellcheck` button below the editor switches the browser's spellchecker on and off. It checks against the project's `lang`, where the browser has that dictionary. Your choice is remembered.

## Vim mode

The `⌨ Vim Mode` button below the editor switches Vim keybindings on and off. It is off by default and your choice is remembered. In Vim mode, `:w` saves the page immediately instead of waiting for autosave.

## Comments

Select some text and a `+` appears in the narrow rail to the right of the editor, level with the selection. Click it, or press `Ctrl-Alt-M`, to comment on the selection. Two HTML comments are written around it. `Ctrl-Alt-M` places the cursor where you type the comment; the `+` brings the [comments pane](panes.md) to the front instead, with a field for the new comment ready to type into:

```
<!-- << {#c4k2x9 author="Ana" date="2026-11-03"} Your comment goes here -->the selected text<!-- >> {#c4k2x9} -->
```

- `<<` opens the commented passage and holds the comment, `>>` closes it. A render drops HTML comments, so comments never show up in a render.
- The comment is signed with your name and today's date. Set the name under `Config` → [`Comments: Your name`](settings.md); without one, your login name is used. The id pairs the two ends, so passages commented by different people may overlap.
- Spaces and line breaks at the ends of the selection stay outside the passage, and so does a heading, quote, or list marker in front of it.
- With `Ctrl-Alt-M` in Vim mode you land in Insert mode, ready to type.
- `Ctrl-Z` removes a comment you just added.
- The [preview](preview.md) highlights the passage and shows the comment when you hover over it.

### Replies

Put the cursor in a comment or in its passage, with nothing selected, and a `↩` appears in the rail level with the cursor. Click it, or press `Ctrl-Alt-R`, to reply. The reply is written right after the comment, or after the last reply to it, signed with your name and the date, and the cursor is placed where you type:

```
<!-- << {#c4k2x9 author="Ana" date="2026-11-03"} Too long? --><!-- <<+ {author="Ben" date="2026-11-04"} No, keep it. -->the passage<!-- >> {#c4k2x9} -->
```

- `<<+` marks a reply. It belongs to the comment in front of it as long as only spaces stand between them.
- Clicking a highlighted passage in the preview takes you to its comment, where `↩` is ready.

### Removing a comment

Below the `↩`, the rail shows a `×`. Click it to remove the comment the cursor is in, together with its replies. You are asked to confirm first; the commented text itself stays. `Ctrl-Z` brings the comment back, and once the page holds no comment any more, its 💬 disappears from the [tree](tree.md).

## Link and image completion

When you type the destination of a Markdown link, a popup below the cursor offers matching entries.

- `[text](` offers pages, `![alt](` offers image files. Folders are offered in both cases so you can go down a level at a time.
- A destination starting with `/` completes from the project root. Any other completes from the folder of the page you are editing.
- What you type matches anywhere in a name; names that match at the start come first.
- Up and Down move the selection, Tab or Enter inserts it, Esc closes the popup.
- A destination containing a space is wrapped in `<...>` automatically.
- A destination starting with `#` is a cross-reference: the popup offers the headings and figures of the page you are editing, then those of the other pages. A heading with an identifier of its own, `# Das Kontext-Menü {#contextmenue}`, is offered as `#contextmenue`. Where the key alone would point elsewhere, the page is put in front: `#guide/menu:einführung`.

## Remembered page

The page you had open is remembered for each project and reopened when you come back, including after a restart. It is selected in the tree.

Back to [Contents](index.md).
