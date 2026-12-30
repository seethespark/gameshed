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
    Shed.ready = fetch('/api/player', { credentials: 'same-origin' })
      .then(function (r) { return r.json(); })
      .then(function (d) { Shed.player = d.player; features = d.features || []; })
      .catch(function () {});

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
