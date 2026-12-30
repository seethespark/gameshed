// Game Shed's shared script (specs/usage.md). The server adds it to a game only while collecting is
// on, so a game must work without it. It keeps nothing on the device but the off switch, and nothing
// here may break a game.
(function () {
  'use strict';
  try {
    var OFF = 'shed-statistics';   // the one thing kept on the device
    var IDLE = 120000;             // time stops counting this long after the last press or move
    var EVERY = 30000;

    // Off if this person or their browser says so. If we can't tell, it is off.
    var off = function () {
      if (navigator.globalPrivacyControl) return true;
      try { return localStorage.getItem(OFF) === 'off'; } catch (e) { return true; }
    };

    // The switch on the privacy page.
    var box = document.querySelector('[data-shed-statistics]');
    if (box) {
      var say = function (which) {
        document.querySelectorAll('[data-shed-says]').forEach(function (p) { p.hidden = p.getAttribute('data-shed-says') !== which; });
      };
      box.checked = !off();
      box.disabled = !!navigator.globalPrivacyControl;
      if (box.disabled) say('gpc');
      box.addEventListener('change', function () {
        try {
          if (box.checked) localStorage.removeItem(OFF); else localStorage.setItem(OFF, 'off');
          say(box.checked ? 'on' : 'off');
        } catch (e) { box.checked = false; say('unsaved'); }
      });
    }

    var at = /^\/([a-z0-9_-]+)\/(index\.html)?$/.exec(location.pathname);
    if (!at) return;
    var game = at[1];

    var post = function (path, data) {
      try {
        var body = JSON.stringify(data);
        if (!(navigator.sendBeacon && navigator.sendBeacon(path, body))) {
          fetch(path, { method: 'POST', body: body, keepalive: true }).catch(function () {});
        }
      } catch (e) { /* lost: the next one carries the total */ }
    };

    // Who is playing, and which features are open. Asking also keeps a player signed in.
    var Shed = window.Shed = window.Shed || {};
    var features = [];
    Shed.player = null;
    Shed.can = function (name) { return features.indexOf(name) >= 0; };
    var says = {}, corner = '';
    Shed.ready = fetch('/api/player?g=' + game, { credentials: 'same-origin' })
      .then(function (r) { return r.json(); })
      .then(function (d) {
        Shed.player = d.player; features = d.features || []; says = d.says || {}; corner = d.corner || '';
        if (says.feedback) button();
      })
      .catch(function () {});

    // The forms are pages of this site in a frame over the game (specs/feedback.md). Keys pressed
    // in a frame never reach the game.
    var keep = function (e) { e.stopPropagation(); };
    var quiet = function (el) {
      ['keydown', 'keyup', 'keypress', 'pointerdown', 'pointerup', 'mousedown', 'mouseup', 'touchstart', 'touchend', 'click', 'wheel']
        .forEach(function (type) { el.addEventListener(type, keep); });
    };
    var shadow = function () {
      var host = document.createElement('div');
      quiet(host);
      document.body.appendChild(host);
      return host.attachShadow({ mode: 'open' });
    };
    var open = function (path) {
      try {
        if (document.querySelector('[data-shed-dialog]')) return;
        var root = shadow();
        root.host.setAttribute('data-shed-dialog', '');
        root.innerHTML = '<style>dialog{box-sizing:border-box;width:min(26rem,calc(100vw - 1rem));height:min(34rem,calc(100vh - 1rem));max-height:none;padding:0;' +
          'border:3px solid #2b1710;border-radius:.5rem;background:#f7ecd6;overflow:hidden;flex-direction:column}dialog[open]{display:flex}dialog::backdrop{background:#0009}' +
          'button{flex:none;align-self:flex-end;min-width:44px;min-height:44px;margin:4px;font:bold 16px sans-serif;color:#2b1710;background:#fffaf0;border:2px solid #2b1710;border-radius:.375rem;cursor:pointer}' +
          'iframe{flex:1;width:100%;border:0}</style><dialog><button type="button"></button><iframe></iframe></dialog>';
        var dialog = root.querySelector('dialog'), close = root.querySelector('button'), frame = root.querySelector('iframe');
        close.textContent = says.close || '\u00d7';
        frame.title = says.feedback || says.close || '';
        frame.src = path;
        var before = document.activeElement;
        close.addEventListener('click', function () { dialog.close(); });
        dialog.addEventListener('close', function () {
          root.host.remove();
          if (before && before.focus) before.focus();
        });
        dialog.showModal();
      } catch (e) { location.href = path; }
    };
    Shed.concern = function (about) {
      open('/concern' + (about && about.room ? '?room=' + encodeURIComponent(about.room) : ''));
    };

    // A small button in a corner of the game. A game says which it would rather in its game.json.
    // It is never put over another control or words. If no corner is clear, it goes under
    // everything on a page that scrolls, and otherwise waits.
    var button = function () {
      var root = shadow(), b = document.createElement('button');
      root.innerHTML = '<style>button{position:fixed;z-index:2147483000;width:36px;height:36px;margin:0;padding:6px;border:2px solid #2b1710;border-radius:50%;' +
        'background:#fffaf0;opacity:.85;cursor:pointer}button:hover,button:focus-visible{opacity:1}button:focus-visible{outline:3px solid #1f5fa8}svg{display:block;width:100%;height:100%}</style>';
      b.type = 'button';
      b.setAttribute('aria-label', says.feedback);
      b.title = says.feedback;
      b.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="#2b1710" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="12" r="10"/><path d="M8 14q4 4 8 0M9 9v.5M15 9v.5"/></svg>';
      // Pressing it with a finger or mouse leaves the game with the keyboard.
      b.addEventListener('mousedown', function (e) { e.preventDefault(); });
      b.addEventListener('click', function () { open('/feedback?game=' + game); });
      root.appendChild(b);
      var corners = [corner, 'bottom-left', 'top-right', 'bottom-right', 'top-left'].filter(Boolean);
      var clear = function () {
        var r = b.getBoundingClientRect();
        return [[r.left, r.top], [r.right, r.top], [r.left, r.bottom], [r.right, r.bottom], [(r.left + r.right) / 2, (r.top + r.bottom) / 2]].every(function (p) {
          return document.elementsFromPoint(p[0], p[1]).every(function (el) {
            if (el === root.host) return true;
            if (el.closest('button,a[href],input,select,textarea,label,summary,[role=button],[onclick]')) return false;
            return !Array.prototype.some.call(el.childNodes, function (n) { return n.nodeType === 3 && n.textContent.trim(); });
          });
        });
      };
      var place = function () {
        try {
          b.style.visibility = 'hidden';
          b.style.display = 'block';
          b.style.position = b.style.margin = '';
          var found = corners.some(function (c) {
            b.style.top = b.style.bottom = b.style.left = b.style.right = '';
            c.split('-').forEach(function (side) { b.style[side] = 'max(8px, env(safe-area-inset-' + side + '))'; });
            return clear();
          });
          var doc = document.documentElement;
          if (!found && doc.scrollHeight > doc.clientHeight + 1 && getComputedStyle(document.body).overflowY !== 'hidden') {
            b.style.position = 'static';
            b.style.margin = '12px auto';
            found = true;
          }
          if (found) b.style.visibility = ''; else b.style.display = 'none';
        } catch (e) { b.style.display = 'none'; }
      };
      place();
      addEventListener('resize', place);
      setInterval(place, 1000);
    };

    // This visit's number is random, and only this page has it.
    var id = Array.prototype.map.call(crypto.getRandomValues(new Uint8Array(16)), function (b) { return (b + 256).toString(16).slice(1); })
      .join('').replace(/^(.{8})(.{4})(.{4})(.{4})/, '$1-$2-$3-$4-');

    var played = 0, counted = performance.now(), touched = -Infinity;
    var visible = document.visibilityState === 'visible';
    var ready = 0, broke = false, sent = '';

    var count = function () {
      var now = performance.now();
      if (visible) played += Math.max(0, Math.min(now, touched + IDLE) - counted);
      counted = now;
    };
    var touch = function () { count(); touched = counted; };
    ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart', 'touchmove'].forEach(function (type) {
      addEventListener(type, touch, { capture: true, passive: true });
    });

    var send = function () {
      if (off()) return;
      count();
      var data = { v: id, g: game, s: Math.round(played / 1000) };
      if (ready) data.r = ready;
      if (broke) data.e = true;
      var now = JSON.stringify(data);
      if (now === sent) return;
      sent = now;
      post('/api/visit', data);
    };

    var loaded = function () { ready = Math.max(1, Math.round(performance.now())); send(); };
    if (document.readyState === 'complete') loaded(); else addEventListener('load', loaded);
    addEventListener('visibilitychange', function () {
      count();
      visible = document.visibilityState === 'visible';
      if (!visible) send();
    });
    addEventListener('pagehide', send);
    setInterval(send, EVERY);

    // Errors in our own page. A browser's add-ons break too, and that is none of our business.
    var told = [];
    var fault = function (message, file, line, column) {
      var here = location.origin;
      if (file && file.indexOf(here + '/') !== 0) return;
      broke = true;
      var data = { g: game, m: String(message).slice(0, 300), f: file ? file.slice(here.length) : '', l: line || 0, c: column || 0 };
      var key = JSON.stringify(data);
      if (!off() && told.length < 5 && told.indexOf(key) < 0) {
        told.push(key);
        post('/api/error', data);
      }
      send();
    };
    addEventListener('error', function (e) {
      if (!e.message || e.message === 'Script error.') return;
      // What was thrown could be anything, typed words included, so only an Error's own words go.
      fault(e.error instanceof Error ? e.message : 'Something that isn\'t an Error was thrown', e.filename, e.lineno, e.colno);
    });
    addEventListener('unhandledrejection', function (e) {
      var why = e.reason;
      if (!(why instanceof Error)) return fault('Unhandled rejection');
      var where = /(https?:\/\/[^\s()]+?):(\d+):(\d+)/.exec(why.stack || '') || [];
      fault('Unhandled ' + why.name + ': ' + why.message, where[1], +where[2], +where[3]);
    });
  } catch (e) { /* the game matters more */ }
})();
