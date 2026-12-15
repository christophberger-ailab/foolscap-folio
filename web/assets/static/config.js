// Foolscap Folio - configuration page behavior (plain ES6, no build step)

// initFileEditor mounts CodeMirror on a config page's file textarea: the
// project's preview stylesheets, folio.yml, _brand.yml, or config.cue. The textarea names
// its CodeMirror mode in data-mode (none for config.cue, which has no mode
// of its own) and remains the form field, so submitting the form keeps
// working even if CodeMirror failed to load.
function initFileEditor() {
  var area = document.querySelector('textarea.config-file-content');
  if (!area || typeof CodeMirror === 'undefined') {
    return;
  }

  var yaml = area.dataset.mode === 'yaml';
  var editor = CodeMirror.fromTextArea(area, {
    mode: area.dataset.mode || null,
    lineWrapping: true,
    extraKeys: yaml ? {Tab: yamlTab} : null
  });
  if (yaml) {
    editor.on('beforeChange', keepPastedIndent);
  }

  if (area.form) {
    area.form.addEventListener('submit', function () {
      editor.save();
    });
  }
  makeResizable(editor);
}

// In YAML, indentation is meaning (issue #277). A block pasted onto a line
// that holds nothing but the indentation Enter carried over keeps its own:
// it starts at the line's start, not after the carried-over spaces, which
// would set its first line apart from the rest.
function keepPastedIndent(cm, change) {
  var from = change.from;
  if (change.origin !== 'paste' || change.text.length < 2 || from.ch === 0 ||
      /\S/.test(cm.getLine(from.line).slice(0, from.ch))) {
    return;
  }
  change.update({line: from.line, ch: 0}, change.to, change.text);
}

// YAML takes no tabs for indentation, so Tab indents with spaces: a
// selection is indented, else spaces are inserted.
function yamlTab(cm) {
  cm.execCommand(cm.somethingSelected() ? 'indentMore' : 'insertSoftTab');
}

// The stylesheet editor's frame can be dragged taller or shorter by its
// corner (app.css). CodeMirror sizes what it draws to the frame it measured,
// so it is told to measure again as the frame changes, and the height is
// remembered for the next visit.
var CSS_EDITOR_HEIGHT_KEY = 'cssEditorHeight';

function makeResizable(editor) {
  var frame = editor.getWrapperElement();
  try {
    var saved = localStorage.getItem(CSS_EDITOR_HEIGHT_KEY);
    if (saved) {
      editor.setSize(null, saved);
    }
  } catch (e) {
    // no storage: the stylesheet's default height it is
  }
  if (typeof ResizeObserver === 'undefined') {
    return;
  }
  var last = frame.offsetHeight;
  new ResizeObserver(function () {
    if (frame.offsetHeight === last) {
      return;
    }
    last = frame.offsetHeight;
    editor.refresh();
    try {
      localStorage.setItem(CSS_EDITOR_HEIGHT_KEY, frame.style.height || last + 'px');
    } catch (e) {
      // nothing to remember it in
    }
  }).observe(frame);
}

// A Delete button on a config page removes something the user wrote --
// an editing task, an API connection with its key -- and a form posts the
// moment it is clicked. The confirmation is what the page tree's own
// delete asks for through hx-confirm; these pages carry no htmx, so they
// ask for it here.
document.addEventListener('click', function (evt) {
  var button = evt.target.closest('button.danger');
  if (!button) {
    return;
  }
  var item = button.closest('.config-item');
  var name = item ? (item.querySelector('input[name="title"], input[name="name"]') || {}).value : '';
  if (!window.confirm('Delete ' + (name ? '"' + name + '"' : 'this entry') + '?')) {
    evt.preventDefault();
  }
});

// A button with data-confirm asks before its form posts: the Config page's
// Update button replaces the folio binary.
document.addEventListener('click', function (evt) {
  var button = evt.target.closest('button[data-confirm]');
  if (button && !window.confirm(button.dataset.confirm)) {
    evt.preventDefault();
  }
});

// The base URL and the key belong to the two HTTP kinds and to neither
// the GitHub Copilot kind nor the user: Copilot is reached through the
// CLI, which knows where GitHub is and who the user is. So both fields
// follow the API dropdown rather than standing there taking a value that
// would be ignored. The server clears them either way; this only saves
// the user from filling them in.
function showEndpointFieldsFor(select) {
  var form = select.closest('form');
  if (!form) {
    return;
  }
  var copilot = select.value === 'copilot';
  form.querySelectorAll('.connection-base-url, .connection-key').forEach(function (field) {
    field.hidden = copilot;
  });
}

document.addEventListener('change', function (evt) {
  if (evt.target.classList && evt.target.classList.contains('connection-kind')) {
    showEndpointFieldsFor(evt.target);
  }
});

// A preset on the External editor page fills in its command line, to be
// adjusted and saved like one typed in. The page has two commands, and
// each preset names the field it is for.
document.addEventListener('click', function (evt) {
  var preset = evt.target.closest('.editor-preset');
  if (!preset) {
    return;
  }
  var input = document.getElementById(preset.dataset.target || 'editor-command');
  if (input) {
    input.value = preset.dataset.command;
    input.focus();
  }
});

document.addEventListener('DOMContentLoaded', initFileEditor);
document.addEventListener('DOMContentLoaded', function () {
  document.querySelectorAll('select.connection-kind').forEach(showEndpointFieldsFor);
});
