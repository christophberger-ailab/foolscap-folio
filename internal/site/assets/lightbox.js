// folioLightbox shows an image or a diagram of the page over it. A raster
// image is shown at full size, centred on a dark backdrop and scrolled
// where it is larger than the window; a click closes it.
//
// An SVG image or an inline SVG diagram (issue #248) starts at the size it
// has on the page and can be zoomed and panned: with the buttons, with the
// keyboard (+, -, 0 and the arrows), with a pinch on a trackpad or a touch
// screen or Ctrl/⌘ with the wheel (zoom), with the wheel or two fingers on a
// trackpad (pan), and by dragging. A click beside it closes it. Escape
// closes either.
//
// The website (site.js) and folio web (app.js) share this script.
(function () {
  'use strict';

  window.folioLightbox = function (el) {
    var box = document.createElement('dialog');
    box.className = 'lightbox';
    box.addEventListener('close', function () { box.remove(); });
    document.body.appendChild(box);
    if (isSVG(el)) {
      zoomable(box, el);
    } else {
      box.appendChild(copy(el));
      box.addEventListener('click', function () { box.close(); });
    }
    box.showModal();
  };

  function isSVG(el) {
    return el instanceof SVGElement || /\.svg$/i.test((el.getAttribute('src') || '').split(/[?#]/)[0]);
  }

  function copy(img) {
    var big = document.createElement('img');
    big.setAttribute('src', img.getAttribute('src'));
    big.alt = img.alt;
    return big;
  }

  var minScale = 0.1, maxScale = 40, step = 1.25;

  function zoomable(box, el) {
    var r = el.getBoundingClientRect();
    var w = r.width, h = r.height, scale = 1, x = 0, y = 0;
    var stage = document.createElement('div');
    stage.className = 'lightbox-stage';
    if (el instanceof SVGElement) {
      // The diagram's container may set the variables its colors use.
      if (el.parentNode.classList.contains('mermaid')) stage.classList.add('mermaid');
      stage.appendChild(el.cloneNode(true));
    } else {
      stage.appendChild(copy(el));
    }
    box.classList.add('lightbox-svg');
    box.appendChild(stage);
    box.appendChild(tools());

    function apply() {
      stage.style.left = x + 'px';
      stage.style.top = y + 'px';
      stage.style.width = w * scale + 'px';
      stage.style.height = h * scale + 'px';
    }
    function reset() {
      scale = 1;
      x = (window.innerWidth - w) / 2;
      y = (window.innerHeight - h) / 2;
      apply();
    }
    // zoomAt scales by f, keeping the point (cx, cy) of the window in place.
    function zoomAt(f, cx, cy) {
      var s = Math.min(maxScale, Math.max(minScale, scale * f));
      x = cx - (cx - x) * s / scale;
      y = cy - (cy - y) * s / scale;
      scale = s;
      apply();
    }
    function zoom(f) { zoomAt(f, window.innerWidth / 2, window.innerHeight / 2); }
    function pan(dx, dy) { x += dx; y += dy; apply(); }

    function tools() {
      var bar = document.createElement('div');
      bar.className = 'lightbox-tools';
      [['zoom-out', '−', 'Zoom out', function () { zoom(1 / step); }],
       ['reset', '1:1', 'Original size', reset],
       ['zoom-in', '+', 'Zoom in', function () { zoom(step); }],
       ['close', '×', 'Close', function () { box.close(); }]].forEach(function (b) {
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.name = b[0];
        btn.textContent = b[1];
        btn.title = b[2];
        btn.setAttribute('aria-label', b[2]);
        btn.addEventListener('click', b[3]);
        bar.appendChild(btn);
      });
      return bar;
    }

    // A pinch on a trackpad comes as the wheel with ctrlKey set.
    box.addEventListener('wheel', function (e) {
      e.preventDefault();
      var unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? window.innerHeight : 1;
      if (e.ctrlKey || e.metaKey) {
        zoomAt(Math.exp(-e.deltaY * unit / 100), e.clientX, e.clientY);
      } else {
        pan(-e.deltaX * unit, -e.deltaY * unit);
      }
    }, { passive: false });

    // Safari reports a pinch on a trackpad as a gesture.
    var gestureScale = 1;
    box.addEventListener('gesturestart', function (e) { e.preventDefault(); gestureScale = scale; });
    box.addEventListener('gesturechange', function (e) {
      e.preventDefault();
      zoomAt(gestureScale * e.scale / scale, e.clientX, e.clientY);
    });

    // One pointer drags, two pinch; a press beside the stage that does not
    // move closes the lightbox.
    var pointers = {}, moved = false, beside = false;
    function points() { return Object.keys(pointers).map(function (k) { return pointers[k]; }); }
    box.addEventListener('pointerdown', function (e) {
      if (e.target.closest('.lightbox-tools')) return;
      if (!points().length) {
        moved = false;
        beside = e.target === box;
      }
      pointers[e.pointerId] = { x: e.clientX, y: e.clientY };
      box.setPointerCapture(e.pointerId);
    });
    box.addEventListener('pointermove', function (e) {
      var p = pointers[e.pointerId];
      if (!p) return;
      var ps = points();
      if (ps.length === 2) {
        var o = ps[0] === p ? ps[1] : ps[0];
        var before = Math.hypot(p.x - o.x, p.y - o.y);
        var after = Math.hypot(e.clientX - o.x, e.clientY - o.y);
        if (before > 0) zoomAt(after / before, (e.clientX + o.x) / 2, (e.clientY + o.y) / 2);
      } else {
        pan(e.clientX - p.x, e.clientY - p.y);
      }
      if (Math.abs(e.clientX - p.x) + Math.abs(e.clientY - p.y) > 0) moved = true;
      p.x = e.clientX;
      p.y = e.clientY;
    });
    function up(e) {
      if (!pointers[e.pointerId]) return;
      delete pointers[e.pointerId];
      if (e.type === 'pointerup' && !points().length && beside && !moved) box.close();
    }
    // The browser would otherwise drag the image away.
    box.addEventListener('dragstart', function (e) { e.preventDefault(); });
    box.addEventListener('pointerup', up);
    box.addEventListener('pointercancel', up);

    box.addEventListener('keydown', function (e) {
      var keys = {
        '+': function () { zoom(step); }, '=': function () { zoom(step); },
        '-': function () { zoom(1 / step); }, '0': reset,
        ArrowLeft: function () { pan(40, 0); }, ArrowRight: function () { pan(-40, 0); },
        ArrowUp: function () { pan(0, 40); }, ArrowDown: function () { pan(0, -40); }
      };
      if (keys[e.key] && !e.ctrlKey && !e.metaKey && !e.altKey) {
        e.preventDefault();
        keys[e.key]();
      }
    });

    reset();
  }
})();
