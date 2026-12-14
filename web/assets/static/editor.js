// Foolscap Folio - the Markdown editor (plain ES6, no build step)
//
// CodeMirror mounts on top of the textarea in the content template rather
// than replacing it: the textarea stays the field the edit form posts to
// /save, and every change is written back to it. Autosave and the preview
// therefore keep working through the wiring they already had.
//
// Vim keybindings are a per-user choice and off by default. CodeMirror is
// used either way -- that is what gives the editor its Markdown
// highlighting -- and the toggle only swaps the keymap.
//
// This file holds the editor itself; app.js owns the wiring, the same split
// preview.js and app.js already use.

var VIM_KEY = 'vimMode';
var SPELL_KEY = 'spellcheck';

// vimOn and spellOn are the remembered choices; cm is the editor mounted on
// the page currently open, or null when no page is.
var vimOn = localStorage.getItem(VIM_KEY) === 'on';
var spellOn = localStorage.getItem(SPELL_KEY) === 'on';
var cm = null;

// editorMode is Quarto Markdown as CodeMirror sees it: a YAML frontmatter
// block above a GitHub-flavoured Markdown body. Fenced code blocks are not
// highlighted by language -- that would mean vendoring a mode per language.
var editorMode = { name: 'yaml-frontmatter', base: 'gfm' };

// initEditor mounts CodeMirror on the textarea of the editor now on screen.
// The content pane is replaced on every page switch, so any previous
// instance is handed back to its textarea first.
function initEditor() {
  if (cm) {
    // The old editor may already have been swapped out of the page;
    // dropping it must not stop the new one from mounting.
    try {
      cm.toTextArea();
    } catch (e) {
      // Already gone with the swapped-out pane.
    }
    cm = null;
  }
  if (commentRow) {
    commentRow.remove(); // what is left of it once CodeMirror has gone
    commentRow = null;
  }

  var area = document.querySelector('#content textarea.file-content');
  if (!area || typeof CodeMirror === 'undefined') {
    return; // no page open, or the asset is missing: the textarea does
  }

  // The server just sent this page's text, and that text is the one the
  // editor must open with. A browser restoring form state across a reload
  // -- which is what a `folio web` restart ends in -- overwrites the
  // textarea's value with whatever the last page left in it, while the
  // hidden path beside it keeps the page the server chose, because
  // browsers do not restore hidden inputs. Mounting on that value would
  // show one page under another page's name and autosave it over that
  // page on the first keystroke. defaultValue is the text the markup
  // carries, which a restore does not touch, so it is what the editor
  // starts from. The form's autocomplete="off" asks for the same thing up
  // front; this is what makes it hold where the attribute is ignored.
  if (area.value !== area.defaultValue) {
    area.value = area.defaultValue;
  }
  mountEditor(area);
}

// mountEditor puts CodeMirror on area and wires it up. It is the part of
// initEditor that toggleSpell repeats on the page already open.
//
// Spellchecking is the browser's own. CodeMirror lets the browser check
// only what it types into a contenteditable element, and that input style
// cannot be switched on a running editor, so it is chosen here, at mount:
// with spellchecking off the editor keeps its hidden textarea, exactly as
// it was before the toggle existed.
function mountEditor(area) {
  cm = CodeMirror.fromTextArea(area, {
    mode: editorMode,
    lineWrapping: true,
    inputStyle: spellOn ? 'contenteditable' : 'textarea',
    spellcheck: spellOn,
    keyMap: vimOn ? 'vim' : 'default',
    extraKeys: {
      Enter: 'newlineAndIndentContinueMarkdownList',
      'Ctrl-Space': 'autocomplete',
      'Ctrl-Alt-M': addComment,
      'Ctrl-Alt-R': replyToComment
    },
    hintOptions: pathHintOptions
  });
  clearCompletionCache();
  clearCopyeditMarks(); // the marks belonged to the pane just replaced
  cm.on('inputRead', maybeOpenPathCompletion);
  cm.on('scroll', followEditor);
  cm.on('keydown', letVimCopy);
  cm.on('copy', leaveVisualAfterCopy);
  mountCommentRail();

  // The textarea is what /save posts and what the preview reads, so it has
  // to follow the editor. Re-emitting the input event is what keeps both
  // working: htmx autosaves on `input` from the textarea, and app.js
  // refreshes the preview from the same event.
  cm.on('change', function () {
    area.value = cm.getValue();
    area.dispatchEvent(new Event('input', { bubbles: true }));
    showBookmark();
  });
  showBookmark();

  var todos = todoMarks();
  if (todos) {
    cm.addOverlay(todoOverlay(todos));
  }
  applyVim();
  applySpell(area);
  // A page opened while a search is running arrives with its hits already
  // marked, and scrolled to the first of them.
  applySearchHighlight();
  scrollToFirstHit();
}

// TODO highlighting
//
// A todo mark -- `==TODO==`, TODO, TBD, ??? or whatever the settings name
// (see todoMarks in preview.js) -- marks work left to do on a page, often
// inside an HTML comment where a reader never sees it. The editor paints
// every one of them, comment or not, in the TODO color the preview marks
// the same spot with (see markTodos in preview.js), so none is overlooked.
// The pattern runs over the whole line, so that a mark is found as a
// whole word only.
function todoOverlay(todos) {
  var re = new RegExp(todos.source, 'g');
  return {
    token: function (stream) {
      re.lastIndex = stream.pos;
      var m = re.exec(stream.string);
      if (m && m.index === stream.pos && m[0] !== '') {
        stream.pos += m[0].length;
        return 'folio-todo';
      }
      stream.pos = m && m.index > stream.pos ? m.index : stream.string.length;
      return null;
    }
  };
}

// Search highlighting
//
// The project search lists the pages that matched in the tree pane; the
// page open in the editor gets its hits highlighted inside its text. An
// overlay is CodeMirror's own way to paint on top of the syntax
// highlighting without touching the document, and "searching" is the token
// style its stylesheet already dresses as a hit.
//
// app.js owns the query; the editor is only told which terms it matched.

var searchTerms = [];
var searchCase = false;
var searchOverlay = null;

// setSearchTerms paints the given terms, replacing whatever was painted
// before. An empty list clears the highlighting. cased says whether a hit
// has to match the terms' case as well, as the case button asks.
function setSearchTerms(terms, cased) {
  searchTerms = terms;
  searchCase = !!cased;
  applySearchHighlight();
}

// searchPattern spells the terms out as the text they match, so that the
// editor marks what the tree counted: a loose word marks the whole word it
// began, and a phrase marks all of its words at once, but only where they
// really do stand next to each other. The character classes are the ones
// app.js splits a query with -- the pieces below are the rules the index
// matches by, written as a regular expression.
function searchPattern() {
  if (!searchTerms.length) {
    return null;
  }
  // A word begins where no word character precedes it, and where no hyphen
  // joins it to one: the second half of "semi-wide" is not a word.
  var begins = '(?<!' + WORD_CHAR + ')(?<!' + WORD_CHAR + JOINER + ')';
  // ... and ends the same way, which is what makes a finished phrase exact.
  var ends = '(?!' + WORD_CHAR + ')(?!' + JOINER + WORD_CHAR + ')';
  // An unfinished word runs on into the rest of the word it began.
  var restOfWord = WORD_CHAR + '*(?:' + JOINER + WORD_CHAR + '+)*';
  // Between two words of a phrase stands anything that is not a word
  // character -- as long as it is not the one hyphen that would have made
  // the two of them a single word instead.
  var gap = '(?!' + JOINER + WORD_CHAR + ')' + NON_WORD_CHAR + '+';

  var alternatives = searchTerms.map(function (term) {
    var words = term.words.map(function (word) {
      return word.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    });
    return begins + words.join(gap) + (term.exact ? ends : restOfWord);
  });
  return new RegExp('(?:' + alternatives.join('|') + ')', searchCase ? 'gu' : 'giu');
}

function applySearchHighlight() {
  if (!cm) {
    return;
  }
  if (searchOverlay) {
    cm.removeOverlay(searchOverlay);
    searchOverlay = null;
  }
  var pattern = searchPattern();
  if (!pattern) {
    return;
  }
  // The token function is called with the stream parked at some position in
  // a line and must leave it further along. Searching from lastIndex rather
  // than from a slice of the line is what lets the pattern look at the
  // character before a hit, which is how it tells a word start apart from
  // the middle of a longer word.
  searchOverlay = {
    token: function (stream) {
      pattern.lastIndex = stream.pos;
      var match = pattern.exec(stream.string);
      if (match && match.index === stream.pos) {
        stream.pos += match[0].length;
        return 'searching';
      }
      stream.pos = match ? match.index : stream.string.length;
      return null;
    }
  };
  cm.addOverlay(searchOverlay);
}

// scrollToFirstHit brings the first hit into view when a page is opened
// from the tree, so a page found by the search does not open above it. It
// scrolls only: moving the cursor would take the editor away from the
// place the user is actually working in.
function scrollToFirstHit() {
  var pattern = searchPattern();
  if (!cm || !pattern) {
    return;
  }
  var cursor = cm.getSearchCursor(pattern, { line: 0, ch: 0 }, { multiline: false });
  if (cursor.findNext()) {
    cm.scrollIntoView({ from: cursor.from(), to: cursor.to() }, 80);
  }
}

// Copyedit highlighting
//
// A copyedit run answers with suggestions, each quoting the passage of the
// page it applies to, and the server hands over where that passage sits in
// the text. Marking those places is what ties a suggestion to the page:
// the list beside the editor says what to change, the marks say where.
//
// markText paints a range without touching the document, so a mark is not
// an edit and nothing is saved by it; CodeMirror moves a mark along as the
// text around it is typed, so the marks stay on their passages while the
// user works through them.
//
// app.js owns the list; the editor is only told which ranges it named.

// copyeditMarks holds one mark per suggestion, in the list's own order --
// null where a suggestion quoted something the page does not contain --
// so a click on the nth entry finds the nth mark. copyeditActive is the
// entry last clicked, which is the one mark shown picked out.
var copyeditMarks = [];
var copyeditActive = -1;

// setCopyeditMarks paints the given ranges, replacing whatever was painted
// before. A range is a pair of offsets in UTF-16 code units -- what a
// browser counts string positions in, and what the server measures the
// page in for that reason. An empty list clears the marks.
function setCopyeditMarks(ranges) {
  copyeditActive = -1;
  if (!cm) {
    copyeditMarks = [];
    return;
  }
  paintCopyeditMarks((ranges || []).map(function (range) {
    if (!range) {
      return null;
    }
    return { from: cm.posFromIndex(range.start), to: cm.posFromIndex(range.end) };
  }));
}

// paintCopyeditMarks replaces the marks with ones at the given positions.
// It is given positions rather than offsets because it also repaints: the
// active entry changes, and the marks have moved with the text since they
// were first set, so where they are now is what they are painted at again.
function paintCopyeditMarks(positions) {
  copyeditMarks.forEach(function (mark) {
    if (mark) {
      mark.clear();
    }
  });
  copyeditMarks = [];
  if (!cm) {
    return;
  }
  positions.forEach(function (at, i) {
    if (!at) {
      copyeditMarks.push(null); // nothing to mark, but the place is kept
      return;
    }
    copyeditMarks.push(cm.markText(at.from, at.to, {
      className: i === copyeditActive ? 'copyedit-mark copyedit-mark-active' : 'copyedit-mark'
    }));
  });
}

// clearCopyeditMarks takes the highlighting off the page: the suggestions
// are gone, or they were about a page the editor no longer holds.
function clearCopyeditMarks() {
  copyeditActive = -1;
  paintCopyeditMarks([]);
}

// focusCopyeditMark scrolls to the passage the nth suggestion is about and
// singles it out among the marks. It scrolls only: moving the cursor would
// take the editor away from where the user is actually working.
function focusCopyeditMark(index) {
  if (!cm) {
    return;
  }
  var positions = copyeditMarks.map(function (mark) {
    return mark ? mark.find() : null;
  });
  copyeditActive = index;
  paintCopyeditMarks(positions);
  var at = positions[index];
  if (at) {
    cm.scrollIntoView({ from: at.from, to: at.to }, 80);
  }
}

// applyCopyeditMark writes a suggestion into the page: the nth marked
// passage is replaced by text. The mark is what says where -- not the
// offsets the suggestion arrived with -- because the user may have typed
// since, and a mark moves with the text while an offset does not.
//
// The edit goes through CodeMirror like a typed one, so everything that
// hangs off an edit follows by itself: the textarea is updated, the
// autosave posts it, the preview catches up, and Ctrl-Z takes it back.
// The mark is dropped afterwards: the passage it stood for is gone, and
// the suggestion about it has been carried out.
//
// It returns false when there is nothing to replace -- no editor, or a
// passage the user has since deleted -- so the caller can say so instead
// of reporting a change that did not happen.
function applyCopyeditMark(index, text) {
  if (!cm) {
    return false;
  }
  var mark = copyeditMarks[index];
  var at = mark && mark.find();
  if (!at) {
    return false;
  }
  cm.replaceRange(text, at.from, at.to);
  mark.clear();
  copyeditMarks[index] = null;
  if (index === copyeditActive) {
    copyeditActive = -1;
  }
  // The text just written is what the user will want to look at.
  cm.scrollIntoView({ from: at.from, to: cm.posFromIndex(cm.indexFromPos(at.from) + text.length) }, 80);
  return true;
}

// copyeditMarkRanges says where each suggestion's mark is now, as offsets
// in the text -- null for a suggestion that has no mark (any more). The
// marks follow the text as it is edited; this is what lets a list that is
// put aside and brought back later point at the passages where they are.
function copyeditMarkRanges() {
  return copyeditMarks.map(function (mark) {
    var at = cm && mark ? mark.find() : null;
    if (!at) {
      return null;
    }
    return { start: cm.indexFromPos(at.from), end: cm.indexFromPos(at.to) };
  });
}

// clearCopyeditMark takes one suggestion's mark off the text, leaving the
// others where they are. It is what Done does: the passage has been seen
// to, so it is no longer one of the places the run is pointing at. The
// entry keeps its place in the list, so the gap is kept here too.
function clearCopyeditMark(index) {
  var mark = copyeditMarks[index];
  if (!mark) {
    return;
  }
  mark.clear();
  copyeditMarks[index] = null;
  if (index === copyeditActive) {
    copyeditActive = -1;
  }
}

// Comments
//
// Selecting text shows a "+" in a narrow rail to the right of the editor,
// level with the selection; clicking it -- or Ctrl-Alt-M -- comments the
// selection: the pair of markers preview.js reads (see parseCommentMarker)
// is written around it, and the cursor is put inside the starting marker,
// where the comment's text goes. The preview highlights the passage, and a
// click on the highlight comes back here, to the comment's text (see
// focusComment).
//
// With the cursor in a comment, its replies, or its passage, and nothing
// selected, the rail shows a reply button level with the cursor instead;
// clicking it -- or Ctrl-Alt-R -- writes a reply marker after the comment's
// last reply and puts the cursor where the reply's text goes. Below it, a
// remove button takes the comment out, its replies included, once the user
// has confirmed; the commented passage stays.

// commentRow holds the editor and the rail side by side; commentButton is
// the "+" in the rail, replyButton the reply button, removeButton the
// remove button.
var commentRow = null;
var commentButton = null;
var replyButton = null;
var removeButton = null;

// commentUser is who the app is run by, as the server put it on the page
// (see user.go): the name new comments and replies are signed with.
function commentUser() {
  return (document.body && document.body.getAttribute('data-user')) || '';
}

// today is the date a comment or reply is written on, in the reader's own
// time zone, as YYYY-MM-DD.
function today() {
  var d = new Date();
  function two(n) {
    return (n < 10 ? '0' : '') + n;
  }
  return d.getFullYear() + '-' + two(d.getMonth() + 1) + '-' + two(d.getDate());
}

// commentMeta is what a new comment's markers record about it: an id no
// other comment on the page has, which pairs its two markers, who wrote it,
// and when (see commentStart in preview.js).
function commentMeta(instance) {
  var taken = {};
  findCommentMarkers(instance.getValue()).forEach(function (marker) {
    taken[marker.id] = true;
  });
  var id;
  do {
    id = 'c' + Math.random().toString(36).slice(2, 7);
  } while (taken[id]);
  return { id: id, author: commentUser(), date: today() };
}

// mountCommentRail puts the rail beside the editor just mounted. The rail
// is a column of its own rather than part of the text, so the "+" never
// covers a word of it.
function mountCommentRail() {
  var wrapper = cm.getWrapperElement();
  commentRow = document.createElement('div');
  commentRow.className = 'editor-row';
  var rail = document.createElement('div');
  rail.className = 'comment-rail';
  commentButton = document.createElement('button');
  commentButton.type = 'button';
  commentButton.className = 'comment-add';
  commentButton.textContent = '+';
  commentButton.title = 'Comment on the selected text (Ctrl-Alt-M)';
  commentButton.hidden = true;
  // A press must not take the focus, and with it the selection, away from
  // the editor before the click can comment on it.
  commentButton.addEventListener('mousedown', function (evt) {
    evt.preventDefault();
  });
  commentButton.addEventListener('click', function () {
    addComment(cm, true);
  });
  rail.appendChild(commentButton);
  replyButton = document.createElement('button');
  replyButton.type = 'button';
  replyButton.className = 'comment-add comment-reply';
  replyButton.textContent = '↩';
  replyButton.title = 'Reply to this comment (Ctrl-Alt-R)';
  replyButton.hidden = true;
  replyButton.addEventListener('mousedown', function (evt) {
    evt.preventDefault();
  });
  replyButton.addEventListener('click', function () {
    replyToComment(cm);
  });
  rail.appendChild(replyButton);
  removeButton = document.createElement('button');
  removeButton.type = 'button';
  removeButton.className = 'comment-add comment-remove';
  removeButton.textContent = '×';
  removeButton.title = 'Remove this comment and its replies';
  removeButton.hidden = true;
  removeButton.addEventListener('mousedown', function (evt) {
    evt.preventDefault();
  });
  removeButton.addEventListener('click', function () {
    removeComment(cm);
  });
  rail.appendChild(removeButton);
  wrapper.parentNode.insertBefore(commentRow, wrapper);
  commentRow.appendChild(wrapper);
  commentRow.appendChild(rail);

  cm.on('cursorActivity', placeCommentButton);
  cm.on('scroll', placeCommentButton);
  cm.on('refresh', placeCommentButton);
}

// placeCommentButton shows the "+" level with the first line of the
// selection, or hides it when nothing is selected. A selection that starts
// above the visible text keeps the button at the rail's top while some of
// it is still in view. With nothing selected, the reply button stands
// level with the cursor while the cursor is in a comment's thread.
function placeCommentButton() {
  if (!cm || !commentButton) {
    return;
  }
  placeReplyButton();
  if (!cm.somethingSelected()) {
    commentButton.hidden = true;
    return;
  }
  var rail = commentButton.parentNode.getBoundingClientRect();
  var from = cm.cursorCoords(cm.getCursor('from'), 'window');
  var to = cm.cursorCoords(cm.getCursor('to'), 'window');
  var size = 22; // the button's height, see .comment-add
  if (to.bottom < rail.top || from.top > rail.bottom - size) {
    commentButton.hidden = true;
    return;
  }
  var top = from.top - rail.top + (from.bottom - from.top - size) / 2;
  commentButton.style.top = Math.max(0, Math.min(rail.height - size, top)) + 'px';
  commentButton.hidden = false;
}

window.addEventListener('resize', placeCommentButton);

// placeReplyButton stands the reply button level with the cursor while
// the cursor is in a comment's thread, and the remove button right below
// it.
function placeReplyButton() {
  replyButton.hidden = true;
  removeButton.hidden = true;
  if (cm.somethingSelected() || !commentThreadAt(cm)) {
    return;
  }
  var rail = replyButton.parentNode.getBoundingClientRect();
  var at = cm.cursorCoords(cm.getCursor(), 'window');
  var size = 22; // the button's height, see .comment-add
  var top = at.top - rail.top + (at.bottom - at.top - size) / 2;
  if (top < 0 || top > rail.height - size) {
    return;
  }
  replyButton.style.top = top + 'px';
  replyButton.hidden = false;
  if (top + 2 * size + 4 <= rail.height) {
    removeButton.style.top = top + size + 4 + 'px';
    removeButton.hidden = false;
  }
}

// commentThreadAt is the comment whose thread the cursor is in -- in its
// starting marker, one of its replies, or its passage up to the end
// marker -- or null. In nested passages it is the innermost one.
function commentThreadAt(instance) {
  var at = instance.indexFromPos(instance.getCursor());
  var markers = findCommentMarkers(instance.getValue());
  pairCommentMarkers(markers);
  var found = null;
  markers.forEach(function (marker) {
    if (marker.kind !== 'start' || marker.from > at) {
      return;
    }
    var last = marker.replies.length ? marker.replies[marker.replies.length - 1] : marker;
    var to = Math.max(marker.end ? marker.end.to : 0, last.to);
    if (at <= to) {
      found = marker; // a later start lies inside an earlier one
    }
  });
  return found;
}

// replyToComment writes a reply marker, signed with the user's name and
// today's date, after the last reply to the comment the cursor is in, and
// leaves the cursor where the reply's text goes -- in Vim mode in Insert
// mode. Like a new comment, it is one step for Ctrl-Z.
function replyToComment(instance) {
  instance = instance || cm;
  if (!instance) {
    return;
  }
  var thread = commentThreadAt(instance);
  if (!thread) {
    return;
  }
  var last = thread.replies.length ? thread.replies[thread.replies.length - 1] : thread;
  var reply = commentReply({ author: commentUser(), date: today() });
  var vim = vimOn && typeof CodeMirror !== 'undefined' && CodeMirror.Vim;
  if (vim && instance.state.vim && instance.state.vim.visualMode) {
    CodeMirror.Vim.handleKey(instance, '<Esc>', 'mapping');
  }
  instance.operation(function () {
    instance.replaceRange(reply.before + reply.after, instance.posFromIndex(last.to));
    instance.setCursor(instance.posFromIndex(last.to + reply.before.length));
  });
  instance.focus();
  if (vim && instance.state.vim && !instance.state.vim.insertMode) {
    CodeMirror.Vim.handleKey(instance, 'i', 'mapping');
  }
}

// removeComment takes the comment the cursor is in out of the page, with
// its replies and its closing marker, after asking the user to confirm;
// the commented passage stays, and the cursor goes where the comment
// started. The edit goes through CodeMirror, so it is autosaved -- which
// refreshes the tree's 💬 once the page holds no comment any more -- and
// Ctrl-Z brings the comment back in one step.
function removeComment(instance) {
  instance = instance || cm;
  if (!instance) {
    return;
  }
  var thread = commentThreadAt(instance);
  if (!thread) {
    return;
  }
  var replies = thread.replies.length;
  var question = 'Remove this comment' +
    (replies ? ' and its ' + (replies === 1 ? 'reply' : replies + ' replies') : '') +
    '? The commented text stays.';
  if (thread.text) {
    question = '"' + (thread.text.length > 80 ? thread.text.slice(0, 79) + '…' : thread.text) + '"\n\n' + question;
  }
  if (!window.confirm(question)) {
    instance.focus();
    return;
  }
  var at = instance.posFromIndex(thread.from);
  instance.operation(function () {
    commentRemoval(thread).forEach(function (range) {
      instance.replaceRange('', instance.posFromIndex(range.from), instance.posFromIndex(range.to));
    });
    instance.setCursor(at);
  });
  instance.focus();
}

// blockMarker is the Markdown that makes a line a heading, a quote, or a
// list item. A comment starting in front of it would end that: the line
// would open with the marker and no longer be a heading, so a comment on a
// selection starting there starts after it.
var blockMarker = /^[ \t]{0,3}(?:#{1,6}[ \t]+|(?:>[ \t]?)+|[-*+][ \t]+|\d{1,9}[.)][ \t]+)/;

// commentRange is the part of the selection a comment goes around: the
// selection without the whitespace and line breaks at either end -- a
// whole line selected brings its line break along -- and without the
// block marker in front of its first line. It is null when nothing is left.
function commentRange(instance) {
  var from = instance.indexFromPos(instance.getCursor('from'));
  var to = instance.indexFromPos(instance.getCursor('to'));
  var text = instance.getValue();
  while (to > from && /\s/.test(text.charAt(to - 1))) {
    to--;
  }
  while (from < to && /\s/.test(text.charAt(from))) {
    from++;
  }
  var start = instance.posFromIndex(from);
  var marker = blockMarker.exec(instance.getLine(start.line));
  if (marker && start.ch < marker[0].length) {
    from += marker[0].length - start.ch;
  }
  if (from >= to) {
    return null;
  }
  return { from: instance.posFromIndex(from), to: instance.posFromIndex(to) };
}

// addComment writes the comment markers around the selection and leaves
// the cursor where the comment's text goes. In Vim mode it leaves Visual
// mode first and enters Insert mode after, so typing writes the comment.
// With inPane -- the rail's "+" -- the comment is written in the Comments
// pane instead: the pane comes to the front with the new comment in edit
// mode. The edit goes through CodeMirror like a typed one: it is
// autosaved, the preview follows, and Ctrl-Z takes it back in one step.
function addComment(instance, inPane) {
  instance = instance || cm;
  if (!instance || !instance.somethingSelected()) {
    return;
  }
  var range = commentRange(instance);
  if (!range) {
    return;
  }
  var vim = vimOn && typeof CodeMirror !== 'undefined' && CodeMirror.Vim;
  if (vim && instance.state.vim && instance.state.vim.visualMode) {
    CodeMirror.Vim.handleKey(instance, '<Esc>', 'mapping');
  }
  var meta = commentMeta(instance);
  var start = commentStart(meta);
  instance.operation(function () {
    // The end goes in first, so writing the start does not move it.
    instance.replaceRange(commentEnd(meta), range.to);
    instance.replaceRange(start.before + start.after, range.from);
    var at = instance.indexFromPos(range.from) + start.before.length;
    instance.setCursor(instance.posFromIndex(at));
  });
  // A comment the pane does not list, as in the front matter, is written
  // in the editor all the same.
  var from = instance.indexFromPos(range.from);
  var index = inPane ? findCommentMarkers(instance.getValue()).filter(function (marker) {
    return marker.kind === 'start';
  }).findIndex(function (marker) {
    return marker.from === from;
  }) : -1;
  if (index >= 0) {
    openPane('comments');
    startCommentEdit(index, -1);
    return;
  }
  instance.focus();
  if (vim && instance.state.vim && !instance.state.vim.insertMode) {
    CodeMirror.Vim.handleKey(instance, 'i', 'mapping');
  }
}

// focusComment puts the cursor at the start of the text of the nth comment
// on the page -- counted the way the preview counts its highlights (see
// markComments) -- or of one of its replies, and brings it into view. It
// is what a click on a highlight in the preview does.
function focusComment(index, reply) {
  var marker = cm && commentMarkerAt(index, reply === undefined ? -1 : reply);
  if (!marker) {
    return;
  }
  var at = cm.posFromIndex(marker.textFrom);
  cm.focus();
  cm.setCursor(at);
  cm.scrollIntoView(at, 80);
}

// focusTodo puts the editor's cursor at offset at -- a TODO the comments
// pane lists -- and gives the editor the focus.
function focusTodo(at) {
  if (!cm) {
    return;
  }
  var pos = cm.posFromIndex(at);
  cm.focus();
  cm.setCursor(pos);
  cm.scrollIntoView(pos, 80);
}

// focusLine puts the cursor at the start of line (counted from 1) and
// scrolls it into view.
function focusLine(line) {
  if (!cm) {
    return;
  }
  var pos = { line: Math.max(line - 1, 0), ch: 0 };
  cm.focus();
  cm.setCursor(pos);
  cm.scrollIntoView(pos, 80);
}

// commentMarkerAt is the starting marker of the nth comment on the page,
// or, with reply at 0 or above, the marker of that reply to it. It is how
// the comments pane, which lists the comments in this order, names one.
function commentMarkerAt(index, reply) {
  var start = findCommentMarkers(cm.getValue()).filter(function (marker) {
    return marker.kind === 'start';
  })[index];
  return start && (reply < 0 ? start : start.replies[reply]);
}

// commentLine is a comment's text as a marker holds it: on one line, since
// a line break would end the heading or list item the marker may stand in,
// and never closing the HTML comment it is written into.
function commentLine(text) {
  return text.replace(/\s+/g, ' ').trim().replace(/-->/g, '-- >');
}

// editComment replaces the text of a comment, or of a reply to it, by
// text, leaving the marker and its attributes as they are. was is the text
// the edit started from: when the marker holds another by now, the page
// has changed under the edit, and nothing is written. It reports whether
// it wrote. Like every edit through CodeMirror it is autosaved, and one
// step for Ctrl-Z.
function editComment(index, reply, was, text) {
  var marker = cm && commentMarkerAt(index, reply);
  if (!marker || marker.text !== was) {
    return false;
  }
  cm.replaceRange(commentLine(text) + ' ', cm.posFromIndex(marker.textFrom), cm.posFromIndex(marker.to - 3));
  return true;
}

// writeReply writes a reply holding text, signed with the user's name and
// today's date, after the last reply to the nth comment on the page. was
// is the comment's text, checked as editComment checks it.
function writeReply(index, was, text) {
  var thread = cm && commentMarkerAt(index, -1);
  if (!thread || thread.text !== was) {
    return false;
  }
  var last = thread.replies.length ? thread.replies[thread.replies.length - 1] : thread;
  var reply = commentReply({ author: commentUser(), date: today() });
  cm.replaceRange(reply.before + commentLine(text) + reply.after, cm.posFromIndex(last.to));
  return true;
}

// refreshEditor makes CodeMirror remeasure, which it needs whenever the
// pane it sits in changes width.
function refreshEditor() {
  if (cm) {
    cm.refresh();
  }
}

// Path completion
//
// Typing inside a Markdown link's destination -- `[text](here` or
// `![alt](here`, whichever kind of bracket opened it -- offers the
// entries of the directory named so far, images for the first kind and
// `.qmd` pages for the second; a directory is offered either way, so the
// user can descend into it. The segment being typed matches anywhere in a
// name, not only at its start -- typing "alarmplan" finds
// "dispatcher_alarmplan.qmd" -- with a match at the start listed first.
// Up and Down move the selection, Tab or Enter inserts it, Esc closes the
// popup: CodeMirror's own show-hint addon supplies all four out of the
// box.
//
// A destination containing a character Markdown would otherwise read as
// ending it -- a space above all, but also the brackets and parentheses
// themselves -- is written the way CommonMark reads such a destination
// literally: wrapped in `<...>`. Picking a plain name keeps or restores
// the bare form; picking one with a space in it switches to the wrapped
// form, on the way in either direction, so the user never has to type the
// angle brackets by hand.

// completionCache holds the directory listings already fetched, so typing
// further characters of the same segment does not ask the server again.
// It is keyed by "kind|dir" and cleared whenever the project on disk may
// have changed under it.
var completionCache = {};

function clearCompletionCache() {
  completionCache = {};
}

// Any request that is not a plain autosave may have created, removed, or
// renamed a file -- /create, /delete, and /move all do -- so the safe rule
// is to drop the cache on every request rather than name each one.
document.body.addEventListener('htmx:afterRequest', clearCompletionCache);

// pathHintOptions is installed as the editor's `hintOptions`, which is
// what both the automatic popup and the manual Ctrl-Space command (CM's
// own "autocomplete" built-in) read.
var pathHintOptions = {
  hint: pathHint,
  // A single match is common while a name is still being typed -- most
  // directories have more than one entry starting the same way -- and
  // inserting it before the user chose to would take typing back out of
  // their hands.
  completeSingle: false,
  // The default also treats "(" and "<" as closing characters, which
  // would dismiss the popup on the very brackets a link destination
  // starts with. ")" is enough: it is what a finished destination, bare
  // or wrapped, always ends on.
  closeCharacters: /[)]/
};

// maybeOpenPathCompletion opens the popup on the next keystroke inside a
// link destination, unless one is already open -- show-hint keeps an open
// popup current on its own, through the hint function below being asked
// again on every cursor move.
function maybeOpenPathCompletion(instance) {
  if (instance.state.completionActive || !linkDestAt(instance)) {
    return;
  }
  instance.showHint();
}

// linkDestAt reports the link destination the cursor sits in, or null when
// it does not. Only the current line is considered: a link destination
// cannot contain a newline.
//
// `open` is the index of the destination's own "(", `angle` whether it
// opened with "(<", and `typed` the destination text between there and
// the cursor. `isImage` is read off the "!" before the link's own "[",
// found by walking backward with a bracket-depth counter so that an image
// nested inside a link's text -- `[![alt](img.png)](page/)` -- resolves
// against its own brackets rather than the enclosing ones.
function linkDestAt(cm) {
  var cur = cm.getCursor();
  var line = cm.getLine(cur.line);
  var ch = cur.ch;

  var open = -1;
  for (var i = Math.min(ch, line.length) - 1; i >= 1; i--) {
    if (line.charAt(i) === '(' && line.charAt(i - 1) === ']') {
      open = i;
      break;
    }
  }
  if (open < 0) {
    return null;
  }

  var angle = line.charAt(open + 1) === '<';
  var start = angle ? open + 2 : open + 1;
  if (start > ch) {
    return null;
  }
  // A destination already closed before the cursor -- by its own ">", or
  // by the whitespace or ")" that ends a bare one -- means the cursor has
  // moved on to the title or past the link entirely.
  for (var j = start; j < ch; j++) {
    var c = line.charAt(j);
    if (c === '\\') {
      j++;
      continue;
    }
    if (angle ? c === '>' : (c === ')' || c === ' ' || c === '\t')) {
      return null;
    }
  }

  return {
    open: open,
    angle: angle,
    typed: line.slice(start, ch),
    isImage: isImageBefore(line, open - 1)
  };
}

// isImageBefore reports whether the "]" at index p closes an image
// reference rather than a link, by walking back to its matching "[" and
// checking for a preceding "!".
function isImageBefore(line, p) {
  var depth = 0;
  for (var j = p - 1; j >= 0; j--) {
    var c = line.charAt(j);
    if (c === ']') {
      depth++;
    } else if (c === '[') {
      if (depth === 0) {
        return j > 0 && line.charAt(j - 1) === '!';
      }
      depth--;
    }
  }
  return false;
}

// splitTyped separates a destination typed so far into the directory
// named and the segment being completed -- the part after its last "/",
// or all of it when it names none.
function splitTyped(typed) {
  var i = typed.lastIndexOf('/');
  if (i < 0) {
    return { dir: '', segment: typed };
  }
  return { dir: typed.slice(0, i), segment: typed.slice(i + 1) };
}

// currentPageDir is the folder of the page open in the editor, which a
// relative destination resolves against -- the same rule preview.js
// resolves an image source by.
function currentPageDir() {
  var input = document.querySelector('#content input[name="path"]');
  var path = (input && input.value) || '';
  var cut = path.lastIndexOf('/');
  return cut < 0 ? '' : path.slice(0, cut);
}

// pathHint is the hint function CodeMirror calls, and keeps calling as
// the user keeps typing: it is asked again on every cursor move while the
// popup is open, which is what lets the same popup answer for a
// destination that grows, shrinks, or is completed a directory at a time.
function pathHint(cm, callback) {
  var cur = cm.getCursor();
  var dest = linkDestAt(cm);
  if (!dest) {
    callback(null);
    return;
  }

  if (dest.typed.charAt(0) === '#') {
    anchorHint(cm, callback, dest);
    return;
  }

  var absolute = dest.typed.charAt(0) === '/';
  var rest = absolute ? dest.typed.slice(1) : dest.typed;
  var split = splitTyped(rest);
  var segStart = cur.ch - split.segment.length;
  var from = CodeMirror.Pos(cur.line, segStart);

  var pageDir = absolute ? '' : currentPageDir();
  var queryDir = normalizePath(pageDir ? (split.dir ? pageDir + '/' + split.dir : pageDir) : split.dir);
  var kind = dest.isImage ? 'image' : 'page';

  fetchCompletions(queryDir, kind).then(function (entries) {
    var needle = split.segment.toLowerCase();
    var matches = entries.filter(function (e) {
      return e.name.toLowerCase().indexOf(needle) >= 0;
    });
    if (!matches.length) {
      callback(null);
      return;
    }
    // A name starting with the segment is what the user most likely
    // means -- "images" typing "im" -- and sorts first; a name that only
    // contains it somewhere past its start -- "dispatcher_alarmplan"
    // typing "alarmplan" -- still matches, just after. Array.prototype.sort
    // is stable, so entries tied on that keep the order /complete answered
    // in: directories before files, then alphabetically.
    matches.sort(function (a, b) {
      return startsWithScore(a, needle) - startsWithScore(b, needle);
    });
    callback({
      list: matches.map(function (e) {
        return pathHintItem(e, dest, absolute, split.dir);
      }),
      from: from,
      to: CodeMirror.Pos(cur.line, cur.ch)
    });
  });
}

// startsWithScore ranks a prefix match before one that only matches
// further into the name.
function startsWithScore(entry, needle) {
  return entry.name.toLowerCase().indexOf(needle) === 0 ? 0 : 1;
}

// The hint function fetches over the network, so show-hint must wait for
// the callback rather than use its return value.
pathHint.async = true;

// pathHintItem builds one entry of the popup. Picking it inserts the
// destination typed so far with its last segment completed -- absolute or
// relative, matching however the user started -- wrapped in "<...>" when
// what that spells needs it and left bare otherwise. Picking a directory
// reopens the popup on its contents, so the next segment completes the
// same way.
function pathHintItem(entry, dest, absolute, dirSoFar) {
  var name = entry.name + (entry.dir ? '/' : '');
  var full = (absolute ? '/' : '') + (dirSoFar ? dirSoFar + '/' : '') + name;
  return {
    displayText: name,
    className: entry.dir ? 'cm-path-hint-dir' : null,
    hint: function (cm) {
      insertLinkDest(cm, dest, full);
      if (entry.dir) {
        // Reopening runs after show-hint's own close(), which follows
        // this callback synchronously; a fresh tick is what lets the new
        // popup list the directory just inserted rather than closing
        // right behind it.
        setTimeout(function () {
          cm.showHint();
        }, 0);
      }
    }
  };
}

// insertLinkDest replaces a link destination with the given text, wrapping
// it in CommonMark's "<...>" form when it contains a character that would
// otherwise end it early -- whitespace, or one of the brackets a bare
// destination cannot balance -- and leaving it bare otherwise. Either way
// the whole destination is replaced, so a bare destination can pick up the
// wrapping it needs, and a wrapped one can lose it again, as the pick
// warrants.
function insertLinkDest(cm, dest, text) {
  var cur = cm.getCursor();
  var line = cm.getLine(cur.line);
  var start = dest.angle ? dest.open + 2 : dest.open + 1;

  var end = start;
  for (; end < line.length; end++) {
    var c = line.charAt(end);
    if (c === '\\') {
      end++;
      continue;
    }
    if (dest.angle ? c === '>' : (c === ')' || c === ' ' || c === '\t')) {
      break;
    }
  }
  var consumesCloser = dest.angle && end < line.length && line.charAt(end) === '>';

  var needsAngle = /[\s<>()]/.test(text);
  var replacement = needsAngle ? '<' + text + '>' : text;

  cm.replaceRange(
    replacement,
    CodeMirror.Pos(cur.line, dest.open + 1),
    CodeMirror.Pos(cur.line, consumesCloser ? end + 1 : end)
  );
}

// anchorHint completes a cross-reference -- `[](#das-k` -- from the
// headings and figures the server lists for the page (issue #186): the
// page's own first, as the editor holds them, then the other pages', a
// key two pages share qualified with its page. A heading's own
// identifier, `# Das Kontext-Menü {#contextmenue}`, is what it offers,
// never the slug of its text.
function anchorHint(cm, callback, dest) {
  var cur = cm.getCursor();
  fetchAnchors().then(function (anchors) {
    var matches = anchorMatches(anchors, dest.typed.slice(1));
    if (!matches.length) {
      callback(null);
      return;
    }
    callback({
      list: matches.map(function (a) {
        return {
          displayText: a.name + '  #' + a.ref + (a.path ? '  (' + a.path + ')' : ''),
          hint: function (cm) {
            insertLinkDest(cm, dest, '#' + a.ref);
          }
        };
      }),
      from: CodeMirror.Pos(cur.line, cur.ch - dest.typed.length),
      to: CodeMirror.Pos(cur.line, cur.ch)
    });
  });
}

// anchorMatches keeps the anchors whose key, or whose name spelled as a
// key -- lower case, hyphens for spaces -- contains needle, ignoring case;
// a key starting with it comes first.
function anchorMatches(anchors, needle) {
  needle = needle.toLowerCase();
  var score = function (a) {
    return a.ref.toLowerCase().indexOf(needle) === 0 ? 0 : 1;
  };
  return anchors.filter(function (a) {
    var hay = a.ref.toLowerCase() + ' ' + a.name.toLowerCase().replace(/\s+/g, '-');
    return hay.indexOf(needle) >= 0;
  }).sort(function (a, b) {
    return score(a) - score(b);
  });
}

// fetchAnchors asks /anchors for the cross-reference targets of the page
// open in the editor, cached with the directory listings: the next
// autosave drops them, so a heading just typed turns up soon after.
function fetchAnchors() {
  var input = document.querySelector('#content input[name="path"]');
  var path = (input && input.value) || '';
  var key = 'anchor|' + path;
  if (!completionCache[key]) {
    var body = new URLSearchParams({ path: path, text: cm ? cm.getValue() : '' });
    completionCache[key] = fetch('/anchors', { method: 'POST', body: body })
      .then(function (resp) {
        return resp.ok ? resp.json() : { anchors: [] };
      })
      .then(function (data) {
        return (data && data.anchors) || [];
      })
      .catch(function () {
        return [];
      });
  }
  return completionCache[key];
}

// fetchCompletions asks /complete for one directory's entries, caching the
// answer under its kind and path.
function fetchCompletions(dir, kind) {
  var key = kind + '|' + dir;
  var cached = completionCache[key];
  if (cached) {
    return cached;
  }
  var url = '/complete?dir=' + encodeURIComponent(dir || '.') + '&kind=' + kind;
  var promise = fetch(url)
    .then(function (resp) {
      return resp.ok ? resp.json() : { entries: [] };
    })
    .then(function (data) {
      return (data && data.entries) || [];
    })
    .catch(function () {
      return [];
    });
  completionCache[key] = promise;
  return promise;
}

// applyVim brings the editor and the toggle button in line with vimOn. Like
// the preview toggle, the button is re-rendered with the editor, so its
// pressed state has to be restored after every swap.
function applyVim() {
  if (cm) {
    cm.setOption('keyMap', vimOn ? 'vim' : 'default');
  }
  var button = document.getElementById('vim-toggle');
  if (button) {
    button.setAttribute('aria-pressed', vimOn ? 'true' : 'false');
  }
}

// applySpell brings the toggle button in line with spellOn and tells the
// browser which language the page is in: the project's `lang:`, which the
// edit form carries. Firefox and Safari pick the dictionary by it; Chrome
// checks against the languages set in its own settings.
function applySpell(area) {
  if (cm) {
    var lang = area.form && area.form.dataset.lang;
    if (lang) {
      cm.getInputField().setAttribute('lang', lang);
    }
  }
  var button = document.getElementById('spell-toggle');
  if (button) {
    button.setAttribute('aria-pressed', spellOn ? 'true' : 'false');
  }
}

// toggleSpell switches spellchecking and remembers the choice. The editor
// has to be mounted again to change its input style (see mountEditor);
// what the user sees of it -- the text, the selection, the scroll position,
// the copyedit marks -- is carried over, so the switch is not felt as a
// reload.
function toggleSpell() {
  spellOn = !spellOn;
  localStorage.setItem(SPELL_KEY, spellOn ? 'on' : 'off');
  if (!cm) {
    applySpell(null);
    return;
  }
  var area = cm.getTextArea();
  var selections = cm.listSelections();
  var scroll = cm.getScrollInfo();
  var marks = copyeditMarks.map(function (mark) {
    return mark ? mark.find() : null;
  });
  var active = copyeditActive;
  // The comment rail's row holds the editor; CodeMirror can only take
  // itself off the page from beside its textarea, where it was mounted.
  commentRow.replaceWith(cm.getWrapperElement());
  commentRow = null;
  cm.toTextArea(); // writes the text back into area
  mountEditor(area);
  cm.setSelections(selections);
  cm.scrollTo(scroll.left, scroll.top);
  copyeditActive = active;
  paintCopyeditMarks(marks);
  cm.focus();
}

// The Vim keymap binds Ctrl-C to Esc, as Vim does, and so swallows the
// keystroke that copies everywhere else. With text selected, letVimCopy
// tells CodeMirror to leave the key alone: the browser then copies from
// CodeMirror's hidden input, which holds the selection, and
// leaveVisualAfterCopy drops out of Visual mode afterwards, as `y` would.
// Without a selection Ctrl-C stays Vim's Esc. On a Mac copying is Cmd-C,
// which the keymap never binds.
var vimCopyPending = false;

function letVimCopy(instance, e) {
  if (!vimOn || !e.ctrlKey || e.altKey || e.metaKey || e.shiftKey ||
      e.key.toLowerCase() !== 'c' || !instance.somethingSelected()) {
    return;
  }
  e.codemirrorIgnore = true;
  vimCopyPending = true;
}

function leaveVisualAfterCopy(instance) {
  if (!vimCopyPending) {
    return;
  }
  vimCopyPending = false;
  // After the copy has read the selection, not before.
  setTimeout(function () {
    var vim = instance.state.vim;
    if (vim && vim.visualMode) {
      CodeMirror.Vim.handleKey(instance, '<Esc>', 'mapping');
    }
  }, 0);
}

// toggleVim flips vim mode and remembers the choice across sessions.
function toggleVim() {
  vimOn = !vimOn;
  localStorage.setItem(VIM_KEY, vimOn ? 'on' : 'off');
  applyVim();
  if (cm) {
    cm.focus();
  }
}

// `:w` writes now rather than waiting out the edit form's one-second
// autosave delay -- not waiting is the whole point of typing it. app.js's
// saveNow is what does it, so the request reports through the same
// "Saving…"/"NOT SAVED" status as an ordinary autosave.
if (typeof CodeMirror !== 'undefined' && CodeMirror.Vim) {
  CodeMirror.Vim.defineEx('write', 'w', function () {
    if (cm) {
      saveNow();
    }
  });
}

// Scroll sync
//
// The preview keeps to the part of the page the editor shows, and the
// editor to the part the preview shows: whichever of the two the user
// scrolls leads, and the other follows. The preview's blocks carry the page
// line they were made from (data-line, see preview.js); a position between
// two of them is placed proportionally between the two, so a long
// paragraph or a tall image does not throw the other side off for more
// than its own height.
//
// Moving one side makes it fire a scroll event of its own, which must not
// turn round and move the side that led. So the side being scrolled holds
// the lead until it has been still for a moment, and the follower's events
// are ignored while it does.

var scrollLead = null;
var scrollLeadTimer = null;

// claimLead makes side the leader, unless the other side leads right now.
function claimLead(side) {
  if (scrollLead !== null && scrollLead !== side) {
    return false;
  }
  scrollLead = side;
  clearTimeout(scrollLeadTimer);
  scrollLeadTimer = setTimeout(function () {
    scrollLead = null;
  }, 150);
  return true;
}

// lineAnchors lists where the page's lines sit in the preview: a line and
// the height in the preview's scrolled content its block starts at, in the
// order of the page. The top of the preview stands for the first line and
// its bottom for the line after the last. A block that is not laid out, or
// that sits higher than one listed before it, is left out, so that the
// heights only ever grow along with the lines.
function lineAnchors(preview) {
  var base = preview.getBoundingClientRect().top - preview.scrollTop;
  var anchors = [{ line: 0, top: 0 }];
  preview.querySelectorAll('[data-line]').forEach(function (el) {
    if (el.getClientRects().length === 0) {
      return;
    }
    var line = Number(el.getAttribute('data-line'));
    var top = el.getBoundingClientRect().top - base;
    var last = anchors[anchors.length - 1];
    if (line > last.line && top >= last.top) {
      anchors.push({ line: line, top: top });
    }
  });
  anchors.push({ line: cm.lineCount(), top: preview.scrollHeight });
  return anchors;
}

// interpolate finds where value, measured in anchors' from, falls between
// two anchors and returns the same point measured in their to.
function interpolate(anchors, from, to, value) {
  var i = 1;
  while (i < anchors.length - 1 && anchors[i][from] <= value) {
    i++;
  }
  var a = anchors[i - 1];
  var b = anchors[i];
  if (b[from] <= a[from]) {
    return a[to];
  }
  var t = Math.min(1, Math.max(0, (value - a[from]) / (b[from] - a[from])));
  return a[to] + t * (b[to] - a[to]);
}

// syncPreview returns the preview pane when it is on screen and there is
// an editor to keep it in step with.
function syncPreview() {
  var preview = document.getElementById('preview');
  if (!cm || !preview || preview.getClientRects().length === 0) {
    return null;
  }
  return preview;
}

// followEditor scrolls the preview to the line at the top of the editor.
// It is also what app.js calls after a render, so the preview stays with
// the text being typed.
function followEditor() {
  var preview = syncPreview();
  if (!preview || !claimLead('editor')) {
    return;
  }
  var info = cm.getScrollInfo();
  var bottom = preview.scrollHeight - preview.clientHeight;
  if (info.top > 0 && info.top >= info.height - info.clientHeight - 1) {
    preview.scrollTop = bottom; // the end of the text: show the end of the page
    return;
  }
  var line = cm.lineAtHeight(info.top, 'local');
  var start = cm.heightAtLine(line, 'local');
  var end = cm.heightAtLine(line + 1, 'local');
  var at = line + (end > start ? (info.top - start) / (end - start) : 0);
  preview.scrollTop = Math.min(bottom, interpolate(lineAnchors(preview), 'line', 'top', at));
}

// followPreview scrolls the editor to the line the top of the preview
// shows.
function followPreview() {
  var preview = syncPreview();
  if (!preview || !claimLead('preview')) {
    return;
  }
  var info = cm.getScrollInfo();
  if (preview.scrollTop > 0 &&
    preview.scrollTop >= preview.scrollHeight - preview.clientHeight - 1) {
    cm.scrollTo(null, info.height - info.clientHeight);
    return;
  }
  var at = interpolate(lineAnchors(preview), 'top', 'line', preview.scrollTop);
  var line = Math.min(Math.floor(at), cm.lineCount() - 1);
  var start = cm.heightAtLine(line, 'local');
  var end = cm.heightAtLine(line + 1, 'local');
  cm.scrollTo(null, start + (at - line) * (end - start));
}

// The preview is replaced along with the editor on every page switch, so
// its scrolling is caught where it bubbles to -- scroll events do not
// bubble, but they can be caught on the way down.
document.addEventListener('scroll', function (evt) {
  if (evt.target.id === 'preview') {
    followPreview();
  }
}, true);

// An image that arrives after the render pushes everything below it
// down, so the preview is placed again once it has.
document.addEventListener('load', function (evt) {
  if (evt.target.tagName === 'IMG' && evt.target.closest('#preview')) {
    followEditor();
  }
}, true);

// imageLink is the Markdown image link to an image of the project, given
// by its path from the project root. The link is website-absolute, as the
// pages address their media, and wrapped in CommonMark's "<...>" form when
// the path holds a character that would otherwise end it (see
// insertLinkDest). The description, between the brackets, is left empty.
// An inline image, among text, is 1.5em high (issue #264).
function imageLink(path, inline) {
  var dest = '/' + path;
  return '![](' + (/[\s<>()]/.test(dest) ? '<' + dest + '>' : dest) + ')' +
    (inline ? '{height=1.5em}' : '');
}

// inlineAt tells whether a link written between before and after, the
// text of its line on either side, stands among text: a list or quote
// marker in front is no text.
function inlineAt(before, after) {
  return /\S/.test(before.replace(/^\s*(?:>\s*)*(?:(?:[-*+]|\d+[.)])\s+)?/, '') + after);
}

// insertImageLink writes the link to an image at the cursor -- over the
// selection, if there is one -- and leaves the cursor between the
// brackets, where the image's description goes; in Vim mode in Insert
// mode, as addComment does. It is what the Images pane's buttons do.
function insertImageLink(path) {
  if (!cm) {
    return;
  }
  var vim = vimOn && CodeMirror.Vim;
  if (vim && cm.state.vim && cm.state.vim.visualMode) {
    CodeMirror.Vim.handleKey(cm, '<Esc>', 'mapping');
  }
  cm.operation(function () {
    var start = cm.getCursor('from'), end = cm.getCursor('to');
    var inline = inlineAt(cm.getLine(start.line).slice(0, start.ch), cm.getLine(end.line).slice(end.ch));
    var from = cm.indexFromPos(start);
    cm.replaceSelection(imageLink(path, inline));
    cm.setCursor(cm.posFromIndex(from + 2));
  });
  cm.focus();
  if (vim && cm.state.vim && !cm.state.vim.insertMode) {
    CodeMirror.Vim.handleKey(cm, 'i', 'mapping');
  }
}

// Bookmarks
//
// A page is bookmarked by `bookmarked: true` in its frontmatter. The button
// above the editor toggles that line in the editor's text, as a typed edit
// would, so it is autosaved with the rest and undone with Ctrl-Z; the tree
// then shows 🔖 beside the page, and the Bookmarks pane lists it.

// frontmatterOf finds the frontmatter at the start of text: the lines
// between the two `---` (block, which ends in a newline unless it is
// empty) and where the closing one starts. It returns null for a page
// without one.
function frontmatterOf(text) {
  var m = /^---\n([\s\S]*?\n)?---(?:\n|$)/.exec(text);
  if (!m) {
    return null;
  }
  return { block: m[1] || '', start: 4, end: 4 + (m[1] || '').length };
}

// bookmarkedIn tells whether the frontmatter of text says `bookmarked: true`.
function bookmarkedIn(text) {
  var fm = frontmatterOf(text);
  var line = fm && /^bookmarked[ \t]*:.*$/m.exec(fm.block);
  if (!line) {
    return false;
  }
  var value = line[0].replace(/^bookmarked[ \t]*:/, '').replace(/\s#.*$/, '').trim();
  return /^(true|True|TRUE)$/.test(value);
}

// withBookmark is text with its bookmark set to on. Bookmarking rewrites
// the `bookmarked:` line where it stands, adds it at the end of the
// frontmatter, or, for a page without frontmatter, brings one of its own.
// Removing the bookmark removes the line rather than leaving a `false`
// behind as diff noise, and with it a frontmatter it leaves empty.
function withBookmark(text, on) {
  var fm = frontmatterOf(text);
  var line = 'bookmarked: true';
  if (!fm) {
    return on ? '---\n' + line + '\n---\n' + text : text;
  }
  var block = fm.block;
  var at = /^bookmarked[ \t]*:.*(\n|$)/m;
  if (on) {
    block = at.test(block) ? block.replace(at, line + '\n') : block + line + '\n';
  } else if (at.test(block)) {
    block = block.replace(at, '');
    if (block === '') {
      return text.slice(fm.end + 3).replace(/^\n/, '');
    }
  } else {
    return text;
  }
  return text.slice(0, fm.start) + block + text.slice(fm.end);
}

// replaceText makes the editor's text next with one change, the part that
// differs, so the cursor and the rest of the page stay where they are and
// Ctrl-Z takes it back in one step.
function replaceText(next) {
  var text = cm.getValue();
  var head = 0;
  while (head < text.length && head < next.length && text[head] === next[head]) {
    head++;
  }
  var tail = 0;
  while (tail < text.length - head && tail < next.length - head &&
         text[text.length - 1 - tail] === next[next.length - 1 - tail]) {
    tail++;
  }
  cm.replaceRange(next.slice(head, next.length - tail), cm.posFromIndex(head), cm.posFromIndex(text.length - tail));
}

// showBookmark sets the button above the editor to what the page says.
function showBookmark() {
  var button = document.getElementById('bookmark-toggle');
  if (!button || !cm) {
    return;
  }
  var on = bookmarkedIn(cm.getValue());
  button.setAttribute('aria-pressed', on ? 'true' : 'false');
  button.title = on ? 'Remove the bookmark from this page' : 'Bookmark this page';
}

document.addEventListener('click', function (evt) {
  if (!evt.target.closest('#bookmark-toggle') || !cm) {
    return;
  }
  var on = !bookmarkedIn(cm.getValue());
  replaceText(withBookmark(cm.getValue(), on));
  document.dispatchEvent(new CustomEvent('folio-bookmarked', { detail: { on: on } }));
});
