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
    // The shelf has this script too, only for being asked to play.
    if (!at && location.pathname !== '/') return;
    var game = at ? at[1] : '';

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
        if (says.feedback && at) button();
        if (Shed.player && Shed.can('friends') && Shed.can('multiplayer')) invitations();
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

    // Being asked to play (specs/friends.md): a strip at the top of the page. While the page is in
    // view it asks every 15 seconds. It takes no focus, makes no sound and leaves the game alone.
    var invitations = function () {
      var EACH = 15000, LONGEST = 300000;
      var next = 0, wait = EACH, busy = false, over = false;
      var showing = null, answered = {}, host = null, words = null, buttons = null, ends = 0, homing = 0;

      var seen = function () { return document.visibilityState === 'visible'; };
      var again = function () {
        clearTimeout(next);
        if (!over && seen()) next = setTimeout(ask, wait);
      };
      var ask = function () {
        clearTimeout(next);
        if (over || busy || !seen()) return;
        busy = true;
        fetch('/play/invitations', { credentials: 'same-origin' }).then(function (r) {
          if (r.status === 401 || r.status === 404) return { watch: false };
          if (!r.ok) throw new Error('no answer');
          return r.json();
        }).then(function (d) {
          busy = false;
          if (!d.watch) { over = true; hide(); return; }
          wait = EACH;
          offer((d.invitations || []).filter(function (i) { return !answered[i.id]; })[0]);
          again();
        }).catch(function () {
          busy = false;
          wait = Math.min(wait * 2, LONGEST);
          again();
        });
      };

      var hide = function () {
        clearTimeout(ends);
        clearInterval(homing);
        if (host) host.remove();
        host = words = buttons = showing = null;
      };

      // Whatever is over the page: a window that has taken it over would keep the strip from being
      // pressed, so the strip goes inside it.
      var where = function () {
        var found = [];
        try {
          var roots = [document];
          document.querySelectorAll('[data-shed-multiplayer],[data-shed-dialog]').forEach(function (e) { if (e.shadowRoot) roots.push(e.shadowRoot); });
          roots.forEach(function (root) { root.querySelectorAll('dialog[open]').forEach(function (d) { if (d.matches(':modal')) found.push(d); }); });
        } catch (e) { /* the page itself will do */ }
        return found.pop() || document.body;
      };
      var home = function () {
        var to = where();
        if (host && host.parentNode !== to) to.appendChild(host);
      };

      var build = function () {
        host = document.createElement('div');
        host.setAttribute('data-shed-invitation', '');
        quiet(host);
        var root = host.attachShadow({ mode: 'open' });
        root.innerHTML = '<style>.strip{position:fixed;z-index:2147483600;top:max(4px,env(safe-area-inset-top));left:max(4px,env(safe-area-inset-left));' +
          'right:max(4px,env(safe-area-inset-right));box-sizing:border-box;max-width:34rem;margin:0 auto;display:flex;align-items:center;gap:6px;padding:3px 4px 3px 10px;' +
          'background:#fffaf0;color:#2b1710;border:2px solid #2b1710;border-radius:8px;box-shadow:0 3px 0 rgba(43,23,16,.4);font:700 14px/1.25 system-ui,sans-serif;text-align:left}' +
          'p{flex:1;min-width:0;margin:0;overflow-wrap:anywhere}span{flex:none;display:flex;gap:6px}' +
          'button{box-sizing:border-box;min-width:44px;min-height:44px;margin:0;padding:0 8px;font:inherit;color:#2b1710;background:#fff;border:2px solid #2b1710;border-radius:6px;cursor:pointer}' +
          'button.main{background:#ffd24a}button:focus-visible{outline:3px solid #1f5fa8;outline-offset:1px}' +
          '@media (prefers-reduced-motion:no-preference){.strip{animation:in .25s ease-out}@keyframes in{from{transform:translateY(-120%)}}}</style>' +
          '<div class="strip"><p role="status"></p><span></span></div>';
        words = root.querySelector('p');
        buttons = root.querySelector('span');
        where().appendChild(host);
        homing = setInterval(home, 500);
      };

      // The words, as text, and what can be pressed about them.
      var say = function (text, choices) {
        if (!host) build();
        home();
        var target = words;
        // A screen reader hears a change to a line that is there already.
        setTimeout(function () { target.textContent = text; }, 30);
        buttons.textContent = '';
        choices.forEach(function (c, i) {
          var b = document.createElement('button');
          b.type = 'button';
          b.textContent = c[0];
          if (!i) b.className = 'main';
          b.addEventListener('mousedown', function (e) { e.preventDefault(); });
          b.addEventListener('click', c[1]);
          buttons.appendChild(b);
        });
      };

      var first = function (i) {
        say(i.nickname + ' wants to play ' + i.title + '.', [
          ['Join', function () {
            // On a game's page there may be a game going on, so ask before leaving it.
            if (!at) return join(i);
            say('Leave this game?', [['Leave and join', function () { join(i); }], ['Stay', function () { first(i); }]]);
          }],
          ['Not now', function () {
            answered[i.id] = true;
            hide();
            send(i, 'not-now').catch(function () {});
          }]
        ]);
      };

      var offer = function (i) {
        if (!i) { if (showing) hide(); return; }
        if (showing === i.id) return;
        hide();
        showing = i.id;
        first(i);
        ends = setTimeout(hide, Math.max(1, i.seconds) * 1000);
      };

      var send = function (i, what) {
        return fetch('/play/invitations/' + encodeURIComponent(i.id) + '/' + what, { method: 'POST', credentials: 'same-origin' });
      };
      var join = function (i) {
        answered[i.id] = true;
        clearTimeout(ends);
        var sorry = function (text) {
          say(text || 'Something went wrong. Try again.', [['OK', hide]]);
          ends = setTimeout(hide, 10000);
        };
        send(i, 'join').then(function (r) { return r.json(); }).then(function (d) {
          if (!d.url || !/^\/[a-z0-9_-]+\/#room=[A-Z2-9]+$/.test(d.url)) return sorry(d.message);
          // Changing only what is after the # wouldn't load the page again.
          if (d.url.split('#')[0] === location.pathname) {
            history.replaceState(null, '', d.url);
            location.reload();
          } else {
            location.assign(d.url);
          }
        }).catch(function () {
          answered[i.id] = false;
          sorry();
        });
      };

      addEventListener('visibilitychange', function () {
        if (seen()) ask(); else clearTimeout(next);
      });
      ask();
    };

    if (!at) return; // the shelf isn't a visit to a game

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
