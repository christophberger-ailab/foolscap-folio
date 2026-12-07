// Foolscap Folio - editing tables in the preview (plain ES6, no build step)
//
// A pipe table in the preview is edited where it is seen (issue #230): a
// right-click on one of its cells opens a menu that adds, deletes and
// moves rows and columns, and a double-click on a cell edits the cell's
// Markdown in a field over it. Every edit is made on the table's source in
// the editor -- read, changed and written back with its columns lined up
// -- as one change the editor's undo takes back; the autosave writes it,
// and the preview follows as it follows typing.
//
// The preview's tables carry the page line they start on (data-line, see
// preview.js). Before anything is changed, the source there must be a
// table with as many rows as the preview shows; otherwise the edit is not
// made.

// splitRow reads the cells of a table row: split at the pipes that are
// not escaped, the outer pipes dropped, each cell trimmed.
function splitRow(line) {
  var s = line.trim();
  if (s.charAt(0) === '|') {
    s = s.slice(1);
  }
  if (s.slice(-1) === '|' && s.slice(-2) !== '\\|') {
    s = s.slice(0, -1);
  }
  var cells = [];
  var cell = '';
  for (var i = 0; i < s.length; i++) {
    var ch = s.charAt(i);
    if (ch === '\\' && i + 1 < s.length) {
      cell += ch + s.charAt(++i);
    } else if (ch === '|') {
      cells.push(cell.trim());
      cell = '';
    } else {
      cell += ch;
    }
  }
  cells.push(cell.trim());
  return cells;
}

// tableEnd returns the line after the table that starts at line start:
// the first line that is blank or holds no pipe.
function tableEnd(lines, start) {
  var i = start;
  while (i < lines.length && lines[i].trim() !== '' && lines[i].indexOf('|') >= 0) {
    i++;
  }
  return i;
}

var delimiterCell = /^:?-+:?$/;

// parseTable reads the lines of a pipe table: its indent, the alignment
// of each column ('left', 'center', 'right' or ''), and its rows, the
// header first, all as wide as the widest. It returns null for lines that
// are no table: a header and a delimiter row of as many cells.
function parseTable(lines) {
  if (lines.length < 2) {
    return null;
  }
  var head = splitRow(lines[0]);
  var delim = splitRow(lines[1]);
  if (delim.length !== head.length || !delim.every(function (d) { return delimiterCell.test(d); })) {
    return null;
  }
  var rows = [head].concat(lines.slice(2).map(splitRow));
  var n = Math.max.apply(null, rows.map(function (r) { return r.length; }));
  var align = delim.map(function (d) {
    var left = d.charAt(0) === ':';
    var right = d.slice(-1) === ':';
    return left && right ? 'center' : left ? 'left' : right ? 'right' : '';
  });
  return {
    indent: lines[0].match(/^\s*/)[0],
    align: padRow(align, n),
    rows: rows.map(function (r) { return padRow(r, n); })
  };
}

function padRow(row, n) {
  row = row.slice();
  while (row.length < n) {
    row.push('');
  }
  return row;
}

// formatTable writes a table back as lines, its columns padded to one
// width, at least three, and its outer pipes in place.
function formatTable(t) {
  var widths = t.align.map(function (_, c) {
    return Math.max.apply(null, [3].concat(t.rows.map(function (r) { return r[c].length; })));
  });
  function line(cells) {
    return t.indent + '| ' + cells.join(' | ') + ' |';
  }
  var delim = t.align.map(function (a, c) {
    var w = widths[c];
    switch (a) {
      case 'left': return ':' + '-'.repeat(w - 1);
      case 'center': return ':' + '-'.repeat(w - 2) + ':';
      case 'right': return '-'.repeat(w - 1) + ':';
    }
    return '-'.repeat(w);
  });
  var out = t.rows.map(function (r) {
    return line(r.map(function (cell, c) { return cell + ' '.repeat(widths[c] - cell.length); }));
  });
  out.splice(1, 0, line(delim));
  return out;
}

// cellSource makes text the Markdown of a cell: one line, trimmed, its
// pipes escaped.
function cellSource(text) {
  return String(text).replace(/\s*\n\s*/g, ' ').trim().replace(/\\?\|/g, '\\|');
}

// editTable returns table t changed by op at the cell in row (0 is the
// header) and column col, or null where op cannot be done there: the
// header cannot be deleted, moved or have a row put above it, nor the
// last column be deleted, nor a row or column be moved past the end.
// 'cell' sets the cell's Markdown to text.
function editTable(t, op, row, col, text) {
  var rows = t.rows.map(function (r) { return r.slice(); });
  var align = t.align.slice();
  var n = align.length;
  if (row < 0 || row >= rows.length || col < 0 || col >= n) {
    return null;
  }
  function swap(list, i, j) {
    var x = list[i];
    list[i] = list[j];
    list[j] = x;
  }
  switch (op) {
    case 'row-above':
    case 'row-below':
      if (op === 'row-above' && row === 0) {
        return null;
      }
      rows.splice(op === 'row-above' ? row : row + 1, 0, padRow([], n));
      break;
    case 'row-delete':
      if (row === 0) {
        return null;
      }
      rows.splice(row, 1);
      break;
    case 'row-up':
    case 'row-down':
      var other = op === 'row-up' ? row - 1 : row + 1;
      if (row === 0 || other < 1 || other >= rows.length) {
        return null;
      }
      swap(rows, row, other);
      break;
    case 'col-left':
    case 'col-right':
      var at = op === 'col-left' ? col : col + 1;
      rows.forEach(function (r) { r.splice(at, 0, ''); });
      align.splice(at, 0, '');
      break;
    case 'col-delete':
      if (n < 2) {
        return null;
      }
      rows.forEach(function (r) { r.splice(col, 1); });
      align.splice(col, 1);
      break;
    case 'col-move-left':
    case 'col-move-right':
      var to = op === 'col-move-left' ? col - 1 : col + 1;
      if (to < 0 || to >= n) {
        return null;
      }
      rows.forEach(function (r) { swap(r, col, to); });
      swap(align, col, to);
      break;
    case 'cell':
      rows[row][col] = cellSource(text);
      break;
    default:
      return null;
  }
  return { indent: t.indent, align: align, rows: rows };
}

// The preview's side

var tableOps = [
  ['row-above', 'Insert row above'],
  ['row-below', 'Insert row below'],
  ['row-up', 'Move row up'],
  ['row-down', 'Move row down'],
  ['row-delete', 'Delete row'],
  null,
  ['col-left', 'Insert column left'],
  ['col-right', 'Insert column right'],
  ['col-move-left', 'Move column left'],
  ['col-move-right', 'Move column right'],
  ['col-delete', 'Delete column'],
  null,
  ['cell', 'Edit cell…']
];

// sourceTable finds the table a cell of the preview stands in, in the
// editor's text: its lines, its source, and the cell's row and column.
// It returns null outside a table of the page, or where the source is not
// the table the preview shows.
function sourceTable(target) {
  var cell = target.closest && target.closest('#preview table[data-line] th, #preview table[data-line] td');
  if (!cell || typeof cm === 'undefined' || !cm) {
    return null;
  }
  var table = cell.closest('table');
  var start = Number(table.getAttribute('data-line'));
  var lines = cm.getValue().split('\n');
  var end = tableEnd(lines, start);
  var t = parseTable(lines.slice(start, end));
  if (!t || t.rows.length !== table.rows.length) {
    return null;
  }
  var row = Array.prototype.indexOf.call(table.rows, cell.parentElement);
  return {
    cell: cell, table: t, row: row, col: cell.cellIndex,
    from: { line: start, ch: 0 }, to: { line: end - 1, ch: lines[end - 1].length },
    source: lines.slice(start, end).join('\n')
  };
}

// applyTableEdit makes op on the table at in the editor, as one change,
// unless the table's source has changed since it was read.
function applyTableEdit(at, op, text) {
  var next = editTable(at.table, op, at.row, at.col, text);
  if (next && cm.getRange(at.from, at.to) === at.source) {
    cm.replaceRange(formatTable(next).join('\n'), at.from, at.to);
  }
}

function closeTableMenu() {
  document.querySelectorAll('.table-menu, .table-cell-edit').forEach(function (el) { el.remove(); });
}

// showTableMenu opens the menu of table edits at the pointer, the ones
// that cannot be done at the cell out of use.
function showTableMenu(at, x, y) {
  closeTableMenu();
  var menu = document.createElement('div');
  menu.className = 'table-menu';
  menu.setAttribute('role', 'menu');
  tableOps.forEach(function (op) {
    if (!op) {
      menu.appendChild(document.createElement('hr'));
      return;
    }
    var item = document.createElement('button');
    item.type = 'button';
    item.setAttribute('role', 'menuitem');
    item.textContent = op[1];
    item.disabled = op[0] !== 'cell' && !editTable(at.table, op[0], at.row, at.col);
    item.addEventListener('click', function () {
      closeTableMenu();
      if (op[0] === 'cell') {
        editTableCell(at);
      } else {
        applyTableEdit(at, op[0]);
      }
    });
    menu.appendChild(item);
  });
  document.body.appendChild(menu);
  menu.style.left = Math.max(0, Math.min(x, window.innerWidth - menu.offsetWidth)) + 'px';
  menu.style.top = Math.max(0, Math.min(y, window.innerHeight - menu.offsetHeight)) + 'px';
}

// editTableCell puts a field holding the cell's Markdown over the cell:
// Enter or leaving it writes the text into the table, Escape drops it.
function editTableCell(at) {
  closeTableMenu();
  var box = at.cell.getBoundingClientRect();
  var field = document.createElement('input');
  field.type = 'text';
  field.className = 'table-cell-edit';
  field.value = at.table.rows[at.row][at.col];
  field.style.left = box.left + 'px';
  field.style.top = box.top + 'px';
  field.style.width = Math.max(box.width, 160) + 'px';
  field.style.height = box.height + 'px';
  var done = false;
  function finish(save) {
    if (done) {
      return;
    }
    done = true;
    field.remove();
    if (save && field.value !== at.table.rows[at.row][at.col]) {
      applyTableEdit(at, 'cell', field.value);
    }
  }
  field.addEventListener('keydown', function (evt) {
    if (evt.key === 'Enter' || evt.key === 'Escape') {
      evt.preventDefault();
      finish(evt.key === 'Enter');
    }
  });
  field.addEventListener('blur', function () { finish(true); });
  document.body.appendChild(field);
  field.focus();
  field.select();
}

if (typeof document !== 'undefined') {
  document.addEventListener('contextmenu', function (evt) {
    var at = sourceTable(evt.target);
    if (at) {
      evt.preventDefault();
      showTableMenu(at, evt.clientX, evt.clientY);
    }
  });
  document.addEventListener('dblclick', function (evt) {
    if (evt.target.closest && evt.target.closest('img, a')) {
      return;
    }
    var at = sourceTable(evt.target);
    if (at) {
      evt.preventDefault();
      editTableCell(at);
    }
  });
  document.addEventListener('mousedown', function (evt) {
    if (!evt.target.closest || !evt.target.closest('.table-menu')) {
      document.querySelectorAll('.table-menu').forEach(function (el) { el.remove(); });
    }
  });
  document.addEventListener('keydown', function (evt) {
    if (evt.key === 'Escape') {
      document.querySelectorAll('.table-menu').forEach(function (el) { el.remove(); });
    }
  });
}
