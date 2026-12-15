# The Git pane

The `Git` tab beside the editor shows the Git pane with the changes since the last commit (see [the panes](panes.md)). It runs the real `git` command, so your hooks, credential helpers, signing, and config apply as in a terminal. No prompts are possible, so anything that needs a terminal will fail with a message.

Without git installed, the pane still works: folio then does the same itself. Hooks, signing and credential helpers do not apply then, and Sync does not merge: when both sides have new commits, it says so and leaves the branch to git.

## Not a Git project

If the project is not inside a Git working tree, the pane says so instead of offering operations.

## What you see

- The branch, its upstream, and how many commits are to push or behind.
- `Staged` lists what the next commit would carry. `Not staged` lists what it would leave behind. A file changed in both places is in both lists.
- Each entry shows its status letters and its path.

The pane covers the whole working tree. If your project is a subfolder of a larger repository, files outside the project are listed and can be staged too.

## Staging

- `Stage` and `Unstage` on a row act on one file.
- `Stage all` and `Unstage all` act on a whole list.

## Committing and pushing

- Type a message in `Commit message` and press `Commit`, or `Ctrl+Enter` (`Cmd+Enter` on a Mac). The field takes several lines: a subject, a blank line, and a body. Committing is offered only while something is staged, and a message is required.
- `Push` pushes the branch to its remote. A branch with no upstream yet is pushed with the upstream set.
- `⇅ Sync` fetches from the remote, takes in its new commits, and pushes the branch's own. When both sides have new commits, Sync merges them, as `git pull` in a terminal would. A merge with conflicts is never started: Sync names the conflicting files and leaves the branch for a terminal. It never overwrites an uncommitted edit.
- `↻ Refresh` reads the working tree again. It does not contact the remote.

The commit message stays in its field through staging, pushing and the rest until a commit goes through.

If you signed in to GitHub when [opening a project from a repository](projects.md), push and sync use that sign-in for github.com. Otherwise git uses the credentials you set up for it.

What git said (commit summary, push transcript, or the reason it was refused) is shown as it stands.

## Diffs

Click a path to see its diff below the lists. It shows what its own list stands for, so a file in both lists has a different diff in each. The header names the file, says `staged` or `not staged`, and counts added and removed lines. New untracked files show all their content as added.

- `Open in editor` opens the file in the page editor. It is not offered for deleted files, binary files, or files outside the project.
- `✕` closes the diff.
- The diff is for reading only. Make changes in the [editor](editor.md).

Every operation clears the diff, since the file may have moved to the other list. The status is read whenever the pane comes into view and after each operation, never earlier.

Back to [Contents](index.md).
