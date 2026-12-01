// Foolscap Folio - the Scratchpad pane (plain ES6, no build step)
//
// Text pasted into the pane becomes an entry at the bottom of its list;
// every entry can be edited in place and removed with its trashcan. The
// entries live in sessionStorage alone: they outlive a switch to the Config
// page and back, and a reload, but go with the tab, and never reach the
// server. Without storage they last as long as the page does.

var SCRATCHPAD_KEY = 'folio-scratchpad';
var scratchMemory = []; // the entries when sessionStorage is off

function loadScratches() {
  try {
    var saved = JSON.parse(sessionStorage.getItem(SCRATCHPAD_KEY) || '[]');
    if (Array.isArray(saved)) {
      return saved.map(String);
    }
  } catch (e) {
    // Storage off or garbled: fall back to what this page holds.
  }
  return scratchMemory.slice();
}

function saveScratches(entries) {
  scratchMemory = entries.slice();
  try {
    sessionStorage.setItem(SCRATCHPAD_KEY, JSON.stringify(entries));
  } catch (e) {
    // Out of room or storage off: the entries last as long as the page.
  }
}

function addScratch(text) {
  var entries = loadScratches();
  entries.push(text);
  saveScratches(entries);
  renderScratchpad();
  var list = document.getElementById('scratchpad-list');
  if (list) {
    list.scrollTop = list.scrollHeight;
  }
}

function removeScratch(at) {
  var entries = loadScratches();
  entries.splice(at, 1);
  saveScratches(entries);
  renderScratchpad();
}

// renderScratchpad lays out the entries anew. The pane arrives afresh with
// every project opened, so it is rendered whenever it turns up empty.
function renderScratchpad() {
  var list = document.getElementById('scratchpad-list');
  if (!list) {
    return;
  }
  list.dataset.ready = '1';
  list.replaceChildren();
  var entries = loadScratches();
  if (!entries.length) {
    var empty = document.createElement('p');
    empty.className = 'empty';
    empty.textContent = 'Click here and paste (Ctrl+V or ⌘V) to add an entry.';
    list.appendChild(empty);
  }
  entries.forEach(function (text, at) {
    var entry = document.createElement('div');
    entry.className = 'scratch-entry';
    var field = document.createElement('textarea');
    field.value = text;
    field.dataset.at = at;
    field.setAttribute('aria-label', 'Scratchpad entry ' + (at + 1));
    var remove = document.createElement('button');
    remove.type = 'button';
    remove.className = 'scratch-remove';
    remove.dataset.at = at;
    remove.title = 'Remove this entry';
    remove.setAttribute('aria-label', 'Remove this entry');
    remove.textContent = '🗑️';
    entry.append(field, remove);
    list.appendChild(entry);
  });
}

function scratchpadNeedsRender() {
  var list = document.getElementById('scratchpad-list');
  if (list && !list.dataset.ready) {
    renderScratchpad();
  }
}

document.addEventListener('DOMContentLoaded', scratchpadNeedsRender);
document.addEventListener('htmx:afterSettle', scratchpadNeedsRender);

// A paste anywhere in the pane but into an entry adds an entry; a paste
// into an entry edits it, as in any text field.
document.addEventListener('paste', function (evt) {
  if (!evt.target.closest || !evt.target.closest('#scratchpad-pane') || evt.target.closest('.scratch-entry')) {
    return;
  }
  var text = (evt.clipboardData || window.clipboardData).getData('text');
  if (!text) {
    return;
  }
  evt.preventDefault();
  addScratch(text);
});

document.addEventListener('input', function (evt) {
  var field = evt.target.closest && evt.target.closest('.scratch-entry textarea');
  if (!field) {
    return;
  }
  var entries = loadScratches();
  entries[Number(field.dataset.at)] = field.value;
  saveScratches(entries);
});

document.addEventListener('click', function (evt) {
  var remove = evt.target.closest && evt.target.closest('.scratch-remove');
  if (remove) {
    removeScratch(Number(remove.dataset.at));
    return;
  }
  // A click on the pane outside the entries readies it for a paste.
  var pane = evt.target.closest && evt.target.closest('#scratchpad-pane');
  if (pane && !evt.target.closest('.scratch-entry')) {
    document.getElementById('scratchpad-list').focus();
  }
});
