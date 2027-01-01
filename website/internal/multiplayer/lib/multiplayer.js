// Game Shed: playing together. specs/multiplayer-library.md says what a game sees, and
// multiplayer/SPEC.md has the web routes (§3) and the messages (§4 to §7).
//
// Nothing here touches the browser directly but `browser()` and `view()` at the end. Everything else
// is given its socket, fetch, clock and screen, so that tests (pretend.js) can stand in for them.
// Nothing is logged or stored: no ticket, nickname or room code.
(function (root) {
  'use strict';

  // ---------- words ----------

  const WORDS = {
    title: 'Play with friends',
    close: 'Close',
    loading: 'One moment…',
    howMany: 'How many players?',
    players: '{n} players',
    make: 'Make a game',
    goBack: 'Go back to a game',
    game_with: 'Game with {names}',
    game_alone: 'Game you started',
    known: 'Only let in people you know.',
    waitingTitle: 'Waiting for your friends',
    send: 'Send this link to your friends:',
    askFriend: 'Ask a friend',
    askThem: 'Ask them',
    game_family: '{name} (family)',
    pickFirst: 'Tick who you want to ask first.',
    weAsked: 'We’ve asked {names}.',
    nobodyCame: 'Nobody else has come yet. You can send them the link above.',
    linkLabel: 'Link to your game',
    copy: 'Copy',
    copied: 'Copied!',
    copyByHand: 'Press and hold the link to copy it.',
    share: 'Share',
    who: 'Who is here',
    you: '{name} (you)',
    emptySeat: 'Empty seat',
    here: 'ready',
    notHere: 'not here yet',
    isAway: 'away',
    gone: 'has left',
    asking: '{name} wants to join.',
    makesFriends: 'Letting {name} in makes you friends.',
    letIn: 'Let in',
    no: 'No',
    letInLabel: 'Let {name} in',
    noLabel: 'Say no to {name}',
    joinTitle: 'Join a game',
    joinWhy: 'A friend sent you a link. They will see your nickname and can let you in.',
    ask: 'Ask to join',
    askFriends: 'Join and be friends',
    joinFriends: 'If they let you in, you’ll be friends, and can play together again.',
    askedTitle: 'Waiting to be let in',
    asked: 'Waiting for {name} to let you in…',
    signedOutTitle: 'Sign in first',
    signedOut: 'You need to be signed in to play with friends.',
    signIn: 'Sign in (opens a new tab)',
    signedIn: 'I have signed in',
    sorry: 'Sorry',
    again: 'Try again',
    reload: 'Reload the page',
    noNews: 'Something went wrong. Check your connection and try again.',
    end_left: 'You’ve left this game.',
    playersButton: 'Players',
    playersTitle: 'Players',
    remove: 'Remove',
    removeLabel: 'Remove {name}',
    removeSure: 'Remove {name} from this game?',
    removeYes: 'Yes, remove',
    removeNo: 'No, keep them',
    ok: 'OK',
    wrong: 'Something’s wrong',
    allGone: 'Everyone else has left. Close this and make a new game.',
    end_gone: 'That game has finished.',
    end_refused: 'You can’t play in that game now. You may have it open somewhere else.',
    end_reload: 'The game has changed. Reload the page to carry on.',
    lost: 'Lost the connection. Trying again…',
    stopped: 'Still no connection.',
    away: '{names} is away.',
    awayMany: '{names} are away.',
    left: '{names} has left the game.',
    leftMany: '{names} have left the game.',
    and: '{a} and {b}',
  };
  const say = (key, values) => WORDS[key].replace(/\{(\w+)\}/g, (_, name) => String(values[name]));
  const list = names => names.length < 2 ? names.join('') : say('and', { a: names.slice(0, -1).join(', '), b: names[names.length - 1] });

  // ---------- packing numbers (Shed.pack) ----------

  const encoder = new TextEncoder();
  const decoder = new TextDecoder();
  const MOST = Number.MAX_SAFE_INTEGER;

  function whole(value, most, what) {
    if (!Number.isInteger(value) || value < 0 || value > most) throw new RangeError(what + ' is out of range');
    return value;
  }

  class Writer {
    constructor() { this.bytes = []; this.part = 0; this.used = 0; }
    // Any whole-byte field first finishes the byte that bits() began, with zeros.
    align() {
      if (this.used) { this.bytes.push((this.part << (8 - this.used)) & 255); this.part = 0; this.used = 0; }
    }
    big(value, size) {
      this.align();
      for (let i = size - 1; i >= 0; i--) this.bytes.push(Math.floor(value / 256 ** i) % 256);
      return this;
    }
    u8(value) { return this.big(whole(value, 0xff, 'u8'), 1); }
    u16(value) { return this.big(whole(value, 0xffff, 'u16'), 2); }
    u32(value) { return this.big(whole(value, 0xffffffff, 'u32'), 4); }
    varint(value) {
      whole(value, MOST, 'varint');
      this.align();
      while (value >= 128) { this.bytes.push(value % 128 + 128); value = Math.floor(value / 128); }
      this.bytes.push(value);
      return this;
    }
    bits(value, n) {
      whole(n, 32, 'the number of bits');
      whole(value, 2 ** n - 1, 'bits');
      for (let i = n - 1; i >= 0; i--) {
        this.part = this.part * 2 + Math.floor(value / 2 ** i) % 2;
        if (++this.used === 8) { this.bytes.push(this.part); this.part = 0; this.used = 0; }
      }
      return this;
    }
    fixed(value, scale, size) {
      if (whole(size, 6, 'the size') === 0) throw new RangeError('the size is out of range');
      const half = 256 ** size / 2;
      let n = Math.round(value * scale);
      n = Number.isNaN(n) ? 0 : Math.max(-half, Math.min(half - 1, n));
      return this.big(n < 0 ? n + 2 * half : n, size);
    }
    text(value) {
      const b = encoder.encode(String(value));
      this.varint(b.length);
      for (const x of b) this.bytes.push(x);
      return this;
    }
    raw(b) { this.align(); for (const x of b) this.bytes.push(x); return this; }
    done() { this.align(); return Uint8Array.from(this.bytes); }
  }

  class Reader {
    constructor(bytes) {
      this.b = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
      this.at = 0;
      this.used = 0; // bits taken from the byte before `at`
    }
    take(n) {
      this.used = 0;
      if (n > this.b.length - this.at) throw new RangeError('past the end');
      const out = this.b.subarray(this.at, this.at + n);
      this.at += n;
      return out;
    }
    big(size) { let v = 0; for (const x of this.take(size)) v = v * 256 + x; return v; }
    u8() { return this.big(1); }
    u16() { return this.big(2); }
    u32() { return this.big(4); }
    // Only the shortest form is read, as the service writes it.
    varint() {
      let value = 0;
      for (let i = 0, scale = 1; i < 8; i++, scale *= 128) {
        const x = this.take(1)[0];
        value += (x % 128) * scale;
        if (x < 128) {
          if ((i > 0 && x === 0) || value > MOST) break;
          return value;
        }
      }
      throw new RangeError('not a number');
    }
    bits(n) {
      let v = 0;
      whole(n, 32, 'the number of bits');
      for (let i = 0; i < n; i++) {
        if (!this.used) {
          if (this.at >= this.b.length) throw new RangeError('past the end');
          this.at++;
        }
        v = v * 2 + ((this.b[this.at - 1] >> (7 - this.used)) & 1);
        this.used = (this.used + 1) % 8;
      }
      return v;
    }
    fixed(scale, size) {
      const v = this.big(size), half = 256 ** size / 2;
      return (v >= half ? v - 2 * half : v) / scale;
    }
    text() { return decoder.decode(this.take(this.varint())); }
    rest() { return this.take(this.b.length - this.at).slice(); }
    done() { if (this.at !== this.b.length) throw new RangeError('bytes left over'); }
  }

  const pack = { writer: () => new Writer(), reader: bytes => new Reader(bytes) };

  // FNV-1a, 32 bits.
  function checksum(bytes) {
    let h = 0x811c9dc5;
    for (const x of bytes) h = Math.imul(h ^ x, 0x01000193) >>> 0;
    return h;
  }

  // ---------- messages (multiplayer/SPEC.md §4) ----------

  const HELLO = 1, ACT = 2, CAST = 3, SAVE = 4, RESTORE = 5, LEAVE = 6, CHECK = 7, RESYNC = 8, RENEW = 9, REMOVE = 10;
  const WELCOME = 1, PLAYERS = 4, HOST = 5, WANT = 6, BYE = 8, ERROR = 9;
  const BAD_TICKET = 1, EXPIRED = 2, WRONG_BUILD = 3, RECOVERING = 4, SLOW_DOWN = 7, LOG_FULL = 8, REPLACED = 12, LEFT = 14;
  const EVERYONE = 15;
  const STATES = ['away', 'here', 'left'];
  const MOST_MESSAGE = 1024, MOST_SNAPSHOT = 32 * 1024;

  const message = (type, low = 0) => new Writer().u8(type * 16 + low);

  const encode = {
    hello: (build, have, ticket) => message(HELLO).raw(build).varint(have).raw(ticket).done(),
    act: (id, d) => message(ACT).varint(id).raw(d).done(),
    cast: (to, d) => message(CAST, to).raw(d).done(),
    save: (epoch, seq, d) => message(SAVE).varint(epoch).varint(seq).raw(d).done(),
    restore: (seq, d) => message(RESTORE).varint(seq).raw(d).done(),
    leave: () => message(LEAVE).done(),
    check: (seq, sum) => message(CHECK).varint(seq).u32(sum).done(),
    resync: () => message(RESYNC).done(),
    renew: ticket => message(RENEW).raw(ticket).done(),
    remove: seat => message(REMOVE, seat).done(),
  };

  function readPlayers(r) {
    const players = [];
    for (let n = r.u8(); n > 0; n--) {
      const seat = r.u8(), state = r.u8(), nickname = decoder.decode(r.take(r.u8()));
      if (seat > 7 || state > 2) throw new RangeError('no such player');
      players.push({ seat, nickname, state: STATES[state] });
    }
    return players;
  }

  // Reads a message from the service. It throws if it isn't exactly as written, and answers null for
  // a type it doesn't know.
  function decode(bytes) {
    const r = new Reader(bytes);
    const head = r.u8(), type = head >> 4, low = head & 15;
    const seat = (n = low) => { if (n > 7) throw new RangeError('no such seat'); return n; };
    const none = () => { if (low) throw new RangeError('unused bits'); };
    let m;
    switch (type) {
      case WELCOME:
        m = { type: 'welcome', seat: seat(), host: seat(r.u8()), epoch: r.varint(), id: r.varint(), seq: r.varint() };
        m.players = readPlayers(r);
        m.snapshot = r.take(r.varint()).slice();
        m.actions = [];
        while (r.at < r.b.length) {
          const from = seat(r.u8());
          m.actions.push({ from, data: r.take(r.varint()).slice() });
        }
        break;
      case ACT: m = { type: 'act', from: seat(), seq: r.varint(), id: r.varint(), data: r.rest() }; break;
      case CAST: m = { type: 'cast', from: seat(), data: r.rest() }; break;
      case PLAYERS: none(); m = { type: 'players', players: readPlayers(r) }; break;
      case HOST: m = { type: 'host', host: seat(), epoch: r.varint() }; break;
      case WANT: none(); m = { type: 'want', seq: r.varint() }; break;
      case CHECK: m = { type: 'check', from: seat(), seq: r.varint(), sum: r.u32() }; break;
      case BYE:
        none();
        m = { type: 'bye', reason: r.u8(), retry: r.u8() };
        if (m.retry > 1) throw new RangeError('unused bits');
        break;
      case ERROR: none(); m = { type: 'error', reason: r.u8() }; break;
      default: return null;
    }
    r.done();
    return m;
  }

  // A game's build as the 8 bytes hello carries.
  function buildBytes(build) {
    const b = encoder.encode(String(build));
    const out = new Uint8Array(8);
    if (b.length <= 8) out.set(b);
    else out.set(new Writer().u32(checksum(b)).u32(checksum(b.slice().reverse())).done());
    return out;
  }

  function unbase64(text) {
    const s = atob(text.replace(/-/g, '+').replace(/_/g, '/'));
    return Uint8Array.from(s, c => c.charCodeAt(0));
  }

  // ---------- timers ----------

  // Named timeouts, so that one call stops them all.
  function timers(env) {
    const set = new Map();
    let stopped = false;
    const cancel = name => { if (set.has(name)) { env.clearTimeout(set.get(name)); set.delete(name); } };
    return {
      cancel,
      after(name, ms, fn) {
        cancel(name);
        if (!stopped) set.set(name, env.setTimeout(() => { set.delete(name); fn(); }, ms));
      },
      stop() { for (const name of [...set.keys()]) cancel(name); stopped = true; },
    };
  }

  // ---------- the web server ----------

  // Calls a route and hands on (status, body). Status 0 is no answer. It uses only then(), so that a
  // pretend fetch can answer at once.
  function call(env, method, path, body, done) {
    const init = { method, credentials: 'same-origin', headers: {} };
    if (method !== 'GET') { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body || {}); }
    let answered = false;
    const answer = (status, data) => { if (!answered) { answered = true; done(status, data || {}); } };
    try {
      env.fetch(path, init).then(
        res => res.json().then(data => answer(res.status, data), () => answer(res.status, {})),
        () => answer(0));
    } catch (e) {
      if (answered) throw e;
      answer(0);
    }
  }

  // ---------- one seat in one room ----------

  // Keeps one browser in one room: the socket, the numbering, the resending and the game's handlers.
  function session(env, options) {
    const { code, build, handlers, changed, ended } = options;
    const clock = timers(env);
    const url = '/play/rooms/' + encodeURIComponent(code);
    let pass = options.pass || null; // the ticket that came with making the room, used once
    let ws = null, attempt = 0, open = false, welcomed = false, over = false, resolved = false;
    let seat = null, host = null, epoch = 0, players = [];
    let held = null;              // the number of the last action in the game this browser holds
    let nextId = 0, pending = []; // actions not yet seen to come back
    let paused = false;           // refused: waiting before sending them all again
    let tries = 0, lostSince = null, welcomedAt = 0, stopped = false, resyncing = false;
    let savedSeq = 0, unsaved = 0, inHandler = 0, saveWanted = false, finishedOnce = false;
    const sums = new Map();       // this game's checksum after each recent action
    const removals = new Set();   // seats the maker has put out, to tell the service
    const told = { host: false, connected: true };
    const offs = [];

    const isHost = () => host !== null && host === seat;

    // A handler that throws is reported and skipped, never fatal.
    function tell(name, ...args) {
      if (!handlers[name]) return undefined;
      inHandler++;
      try {
        return handlers[name](...args);
      } catch (e) {
        env.report(e);
        return undefined;
      } finally {
        inHandler--;
      }
    }

    const tellPlayers = () => tell('players', players.map(p => ({ ...p })));

    function tellChanges() {
      if (!resolved || over) return;
      if (told.connected !== welcomed) { told.connected = welcomed; tell('connected', welcomed); }
      if (!over && told.host !== isHost()) { told.host = isHost(); tell('host', told.host); }
    }

    function update() {
      if (over) return;
      tellChanges();
      if (!over) changed();
    }

    function send(bytes) {
      if (ws && open) { try { ws.send(bytes); } catch (e) { /* closing: the close follows */ } }
    }

    function snapshot() {
      let b = null;
      try {
        b = handlers.snapshot ? handlers.snapshot() : null;
      } catch (e) {
        env.report(e);
        return null;
      }
      b = b || new Uint8Array(0);
      // Over the limit would close the connection, again and again.
      if (b.length > MOST_SNAPSHOT - 24) { env.report(new RangeError('the game is too big to save')); return null; }
      return b;
    }

    function doSave() {
      saveWanted = false;
      if (!welcomed || !isHost()) return;
      const b = snapshot();
      if (!b) return;
      send(encode.save(epoch, held, b));
      savedSeq = held;
      unsaved = 0;
    }

    // What waits until no handler is running, so that a snapshot is never of half a change.
    function settle() {
      if (inHandler || over || !welcomed || !isHost()) return;
      if (saveWanted || held - savedSeq >= 128 || unsaved >= 16 * 1024) doSave();
    }

    // This game's checksum now, kept by the number of the last action in it.
    function sum() {
      const got = handlers.checksum ? tell('checksum') : undefined;
      if (got === undefined) return undefined;
      sums.set(held, got >>> 0);
      sums.delete(held - 64);
      return got >>> 0;
    }

    // The host says what its game comes to, for the others to compare theirs.
    function vouch() {
      if (over || !welcomed || !isHost() || !held) return;
      const got = sum();
      if (got !== undefined) send(encode.check(held, got));
    }

    function apply(from, data, live) {
      held++;
      unsaved += data.length;
      tell('action', from, data);
      if (over) return;
      if (live) vouch();
      if (!live || !isHost()) sum();
    }

    function resend() {
      if (!welcomed || paused) return;
      for (const p of pending) send(encode.act(p.id, p.data));
    }

    function pause(ms) {
      paused = true;
      clock.after('resume', ms, () => { paused = false; resend(); });
    }

    // Asks for the game afresh, and again if nothing comes: the service drops one asked too soon.
    function resync() {
      send(encode.resync());
      clock.after('resync', 7000, resync);
    }

    function welcome(m) {
      for (const name of ['welcome', 'resync', 'resume', 'note']) clock.cancel(name);
      // In a room before, lost it, and here again: the site counts these, and nothing about who.
      if (lostSince !== null && seat !== null) call(env, 'POST', url + '/back', null, () => {});
      paused = true; // whatever a handler does now waits its turn, behind what hasn't come back
      resyncing = false;
      welcomed = true;
      welcomedAt = env.now();
      lostSince = null;
      stopped = false;
      seat = m.seat;
      host = m.host;
      epoch = m.epoch;
      players = m.players;
      pending = pending.filter(p => p.id > m.id);
      if (!pending.length) nextId = m.id;
      // The game as the room has it replaces ours, even where we held these actions already.
      held = m.seq;
      savedSeq = m.seq;
      unsaved = 0;
      sums.clear();
      tell('load', m.snapshot.length ? m.snapshot : null);
      if (!over) sum();
      for (const a of m.actions) {
        if (over) return;
        apply(a.from, a.data, false);
      }
      if (over) return;
      // A new game's host saves at once, so that whoever comes next starts from the same one.
      if (isHost() && !m.seq && !m.actions.length && !m.snapshot.length) saveWanted = true;
      vouch(); // whoever was away while we were has something to compare with
      tellRemovals();
      paused = false;
      resend();
      settle();
      tellPlayers();
      update();
    }

    function receive(m) {
      if (m.type === 'welcome') { welcome(m); return; }
      if (m.type === 'want') {
        // Asked for before any welcome when the room is recovering: answer from what we hold.
        if (held === null || held < m.seq) return;
        const b = snapshot();
        if (!b) return;
        send(encode.restore(held, b));
        savedSeq = held;
        unsaved = 0;
        return;
      }
      if (m.type === 'error') { refusedBecause(m.reason); return; }
      if (m.type === 'bye') {
        if (m.retry) disconnect();
        else end(m.reason === WRONG_BUILD ? 'reload' : m.reason === LEFT ? 'left' : m.reason === REPLACED || m.reason === BAD_TICKET ? 'refused' : 'reload');
        return;
      }
      if (!welcomed) return;
      switch (m.type) {
        case 'act':
          if (m.seq !== held + 1) { disconnect(); return; } // something is missing: start again
          if (m.from === seat) {
            pending = pending.filter(p => p.id > m.id);
            nextId = Math.max(nextId, m.id);
          }
          apply(m.from, m.data, true);
          settle();
          break;
        case 'cast':
          if (resolved) tell('cast', m.from, m.data);
          settle();
          break;
        case 'check':
          if (!resyncing && m.from === host && m.from !== seat) {
            const mine = m.seq === held ? sum() : sums.get(m.seq);
            if (mine !== undefined && mine !== m.sum) {
              resyncing = true;
              resync();
            }
          }
          break;
        case 'players': {
          const back = m.players.some(p => p.state === 'here' && !players.some(q => q.seat === p.seat && q.state === 'here'));
          players = m.players;
          tellRemovals(); // the service ignores a seat it has never seen, so say again once it has
          tellPlayers();
          update();
          if (back) vouch();
          break;
        }
        case 'host':
          host = m.host;
          epoch = m.epoch;
          update();
          vouch();
          settle();
          break;
      }
    }

    // Tells the service until its list of players shows them gone.
    function tellRemovals() {
      for (const s of removals) {
        if (players.some(p => p.seat === s && p.state === 'left')) removals.delete(s);
        else if (welcomed) send(encode.remove(s));
      }
    }

    function refusedBecause(reason) {
      switch (reason) {
        case RECOVERING:
          clock.cancel('welcome'); // one will come when the room is ready
          if (welcomed) pause(5000);
          break;
        case SLOW_DOWN:
          pause(1000);
          break;
        case LOG_FULL:
          if (isHost()) { doSave(); pause(200); } else pause(1000);
          break;
        case BAD_TICKET:
        case EXPIRED: // a renewal was refused: the old ticket still stands
          clock.after('renew', 30000, renew);
          break;
      }
    }

    // Gets a ticket. A refusal ends it all; anything else may be tried again.
    function ticket(done, failed) {
      const mine = attempt;
      call(env, 'POST', url + '/ticket', null, (status, body) => {
        if (over || mine !== attempt) return;
        if (status === 200 && typeof body.ticket === 'string') done(body);
        else if (status === 404) end('gone', body.message);
        else if (status === 401 || status === 403 || status === 409) end('refused', body.message);
        else failed();
      });
    }

    function renew() {
      if (!welcomed) return;
      ticket(p => {
        send(encode.renew(unbase64(p.ticket)));
        clock.after('renew', 600000, renew);
      }, () => clock.after('renew', 30000, renew));
    }

    function connect() {
      if (over || ws) return;
      clock.cancel('retry');
      attempt++;
      clock.after('connect', 10000, disconnect);
      const go = p => {
        const mine = attempt;
        let socket;
        try {
          socket = env.socket(p.address);
          socket.binaryType = 'arraybuffer';
        } catch (e) {
          disconnect();
          return;
        }
        ws = socket;
        socket.onopen = () => {
          if (mine !== attempt) return;
          open = true;
          clock.cancel('connect');
          clock.after('welcome', 20000, disconnect);
          clock.after('renew', 600000, renew);
          send(encode.hello(build, held === null ? 0 : held + 1, unbase64(p.ticket)));
        };
        socket.onmessage = event => {
          if (mine !== attempt) return;
          let m;
          try {
            if (typeof event.data === 'string') throw new RangeError('not binary');
            m = decode(new Uint8Array(event.data));
          } catch (e) {
            disconnect(); // what the service says must be exactly right
            return;
          }
          if (m) receive(m);
        };
        socket.onclose = () => { if (mine === attempt) disconnect(); };
        socket.onerror = () => {};
      };
      if (pass) {
        const p = pass;
        pass = null;
        go(p);
      } else {
        ticket(go, disconnect);
      }
    }

    function close() {
      attempt++;
      const socket = ws;
      ws = null;
      open = false;
      welcomed = false;
      paused = false;
      for (const name of ['connect', 'welcome', 'renew', 'resume', 'resync']) clock.cancel(name);
      if (socket) {
        socket.onopen = socket.onmessage = socket.onclose = null;
        try { socket.close(); } catch (e) { /* gone already */ }
      }
    }

    // The connection is lost. Try again, waiting a little longer each time.
    function disconnect() {
      if (over) return;
      const steady = welcomed && env.now() - welcomedAt > 5000;
      close();
      if (steady) tries = 0;
      if (lostSince === null) {
        lostSince = env.now();
        clock.after('note', 1000, () => changed());
      }
      if (env.now() - lostSince >= 120000) {
        stopped = true;
      } else {
        const wait = [500, 1000, 2000, 4000][tries] || 5000;
        tries++;
        clock.after('retry', wait * (0.75 + env.random() / 2), connect);
      }
      update();
    }

    // Now, rather than when the wait is over.
    function reconnect() {
      if (over || ws) return;
      tries = 0;
      stopped = false;
      lostSince = env.now();
      clock.after('note', 1000, () => changed());
      connect();
      update();
    }

    function stop() {
      if (over) return;
      over = true;
      close();
      clock.stop();
      for (const off of offs.splice(0)) off();
      pending = [];
    }

    function end(reason, words) {
      if (over) return;
      stop();
      ended(reason, words);
      if (resolved) tell('over', reason);
    }

    offs.push(env.listen('online', () => { if (lostSince !== null) reconnect(); }));
    offs.push(env.listen('offline', () => { if (ws) disconnect(); }));
    offs.push(env.listen('visibilitychange', () => { if (!env.hidden() && lostSince !== null && !stopped) reconnect(); }));

    const bytesFor = (bytes, what) => {
      if (!(bytes instanceof Uint8Array)) throw new TypeError(what + ' takes a Uint8Array');
      if (bytes.length > MOST_MESSAGE - 12) throw new RangeError(what + ' is over 1 KB');
      return bytes.slice();
    };

    return {
      start: connect,
      stop,
      reconnect,
      // From here on the game hears of the host, the connection and casts.
      resolve() { resolved = true; told.host = isHost(); told.connected = welcomed; },
      get welcomed() { return welcomed; },
      get over() { return over; },
      get seat() { return seat; },
      get players() { return players.map(p => ({ ...p })); },
      get isHost() { return isHost(); },
      get trouble() { return lostSince !== null && env.now() - lostSince >= 1000; },
      get stopped() { return stopped; },

      act(bytes) {
        if (over) return;
        const p = { id: ++nextId, data: bytesFor(bytes, 'act') };
        pending.push(p);
        if (welcomed && !paused) send(encode.act(p.id, p.data));
      },
      cast(bytes, to) {
        if (over) return;
        const data = bytesFor(bytes, 'cast');
        if (to !== undefined && to !== null) whole(to, 7, 'the seat');
        // A slow connection drops casts rather than queueing them.
        if (welcomed && !(ws.bufferedAmount > 16 * 1024)) send(encode.cast(to ?? EVERYONE, data));
      },
      save() {
        if (over || !isHost()) return;
        saveWanted = true;
        settle();
      },
      finished() {
        if (over || finishedOnce) return;
        finishedOnce = true;
        const post = again => call(env, 'POST', url + '/finished', null, status => {
          if ((status === 0 || status >= 500) && again && !over) clock.after('finished', 5000, () => post(false));
        });
        post(true);
      },
      // Seats the web server says are given up. Only the maker's word counts with the service, which
      // may not have heard: a page that was reloaded, or a player who hadn't connected yet.
      gone(seats) {
        const fresh = seats.filter(s => s !== 0 && !removals.has(s) && !players.some(p => p.seat === s && p.state === 'left'));
        if (over || !fresh.length) return;
        for (const s of fresh) removals.add(s);
        tellRemovals();
      },
      // Only the maker, in seat 0, can put somebody out. The web server is told first, so that they get
      // no more tickets.
      remove(who, done) {
        if (over || seat !== 0 || who === 0) return;
        call(env, 'POST', url + '/remove', { seat: who }, (status, body) => {
          if (over) return;
          if (status === 200) {
            removals.add(who);
            tellRemovals();
          }
          done?.(status, body);
        });
      },
      leave() {
        if (over) return;
        send(encode.leave());
        call(env, 'POST', url + '/leave', null, () => {});
        end('left');
      },
    };
  }

  // ---------- the lobby ----------

  // Gets somebody into a room, then hands over to the session. It asks the web server for news every
  // 2 seconds while it is open and visible, and never otherwise. The screen is env.view's.
  function lobby(env, options, done) {
    const folder = env.path().split('/')[1] || '';
    const fewest = options.seats?.[0] ?? 2, most = options.seats?.[1] ?? fewest;
    const clock = timers(env);
    let screen = { screen: 'loading' }, room = null, code = null, seated = null;
    let returning = false, open = true, news = 0, busy = false, leaving = false;
    // Asking friends (specs/friends.md): the list once it has come, what was said, and whether two
    // minutes have gone by since the first asking.
    let friends = null, fetched = false, asking = false, said = '', askedTimes = 0, lonely = false, waitingSince = false;

    const address = c => '/play/rooms/' + encodeURIComponent(c);
    const fromHash = () => (/^#room=([A-Za-z0-9]{1,16})$/.exec(env.hash()) || [])[1]?.toUpperCase() || null;

    const view = env.view({
      make,
      goBack(c) { code = c; env.setHash('#room=' + c); enterByCode(); },
      ask,
      letIn: id => decide('let-in', id),
      refuse: id => decide('refuse', id),
      invite,
      again() { env.setHash(code ? '#room=' + code : ''); begin(); },
      reconnect() { seated?.reconnect(); },
      close: () => finish(null),
      // The shared script's form for telling a grown-up (specs/feedback.md), about this room.
      concern: env.concern && (() => env.concern(code)),
      remove(seat) {
        seated?.remove(seat, (status, body) => {
          if (status !== 200) view.problem(body.message || WORDS.noNews);
          else if (open && polls()) poll();
        });
      },
    });
    const offVisible = env.listen('visibilitychange', () => {
      if (!open || !polls()) return;
      if (env.hidden()) clock.cancel('poll');
      else poll();
    });
    // What a game gets back. The lobby's own screen is done with by then.
    const handle = {
      get seat() { return seated.seat; },
      get seats() { return room.seats; },
      get players() { return seated.players; },
      get isHost() { return seated.isHost; },
      act: bytes => seated.act(bytes),
      cast: (bytes, to) => seated.cast(bytes, to),
      save: () => seated.save(),
      finished: () => seated.finished(),
      leave: () => { leaving = true; seated.leave(); },
    };

    function show(next) {
      if (!open) return;
      screen = next;
      view.show(screen);
    }

    // The screens that wait for something to happen elsewhere.
    const polls = () => screen.screen === 'waiting' || screen.screen === 'asked';

    function failed(status, body, again) {
      clock.cancel('poll');
      seated?.stop();
      seated = null;
      if (status === 401) { show({ screen: 'signedOut' }); return; }
      const final = status >= 400 && status < 500 && status !== 429;
      if (status === 404) { code = null; env.setHash(''); }
      show({ screen: 'message', text: body.message || WORDS.noNews, retry: !final && again });
    }

    function begin() {
      clock.cancel('poll');
      seated?.stop();
      seated = null;
      room = null;
      returning = false;
      code = fromHash();
      show({ screen: 'loading' });
      if (code) { enterByCode(); return; }
      call(env, 'GET', '/play/rooms?game=' + encodeURIComponent(folder), null, (status, body) => {
        if (!open) return;
        if (status !== 200) { failed(status, body, true); return; }
        const seats = [];
        for (let n = fewest; n <= most; n++) seats.push(n);
        show({
          screen: 'start', seats,
          games: (body.rooms || []).map(r => ({
            code: r.code,
            friends: r.players.filter(p => p.seat !== r.you.seat).map(p => p.nickname),
          })),
        });
      });
    }

    function enterByCode() {
      show({ screen: 'loading' });
      call(env, 'GET', address(code), null, (status, body) => {
        if (!open) return;
        if (status === 404) offer(); // not one of ours yet: ask, or hear it's gone
        else if (status !== 200) failed(status, body, true);
        else {
          returning = body.you.state === 'in';
          looked(body);
        }
      });
    }

    // The join button, which says first whether being let in would make the two friends. The web
    // server says only yes or no, and no to anything it doesn't answer.
    function offer() {
      call(env, 'POST', address(code) + '/friends', null, (status, body) => {
        if (open) show({ screen: 'join', friends: status === 200 && !!body.friends });
      });
    }

    function make(seats) {
      if (busy) return;
      busy = true;
      call(env, 'POST', '/play/rooms', { game: folder, seats }, (status, body) => {
        busy = false;
        if (!open) return;
        if (status !== 200) { failed(status, body, true); return; }
        code = body.room.code;
        env.setHash('#room=' + code);
        looked(body.room, body.pass);
      });
    }

    function ask() {
      if (busy) return;
      busy = true;
      call(env, 'POST', address(code) + '/ask', null, (status, body) => {
        busy = false;
        if (!open) return;
        if (status !== 200) failed(status, body, true);
        else looked(body);
      });
    }

    function decide(what, id) {
      call(env, 'POST', address(code) + '/' + what, { id }, (status, body) => {
        if (!open) return;
        if (status === 200) looked(body);
        else if (status === 401 || status === 404) failed(status, body, false);
      });
    }

    // The maker's list, asked for once. Nothing is shown if the feature is closed or it is empty.
    function fetchFriends() {
      if (fetched || !env.can('friends')) return;
      fetched = true;
      call(env, 'GET', '/play/friends', null, (status, body) => {
        if (!open || status !== 200 || !Array.isArray(body.friends)) return;
        friends = body.friends;
        if (screen.screen === 'waiting') waiting();
      });
    }

    // The answer is the same whatever becomes of it, so the words are made from the ticks.
    function invite(refs) {
      if (asking || !code) return;
      if (!refs.length) { said = WORDS.pickFirst; waiting(); return; }
      asking = true;
      said = '';
      const names = refs.map(ref => friends.find(f => f.ref === ref)?.nickname).filter(Boolean);
      call(env, 'POST', address(code) + '/invite', { to: refs }, (status, body) => {
        asking = false;
        if (!open) return;
        if (status !== 200) said = body.message || WORDS.noNews;
        else {
          said = say('weAsked', { names: list(names) });
          askedTimes++;
          if (!waitingSince) {
            waitingSince = true;
            clock.after('lonely', 120000, () => { lonely = true; if (screen.screen === 'waiting') waiting(); });
          }
        }
        waiting();
      });
    }

    function poll() {
      clock.cancel('poll');
      if (!open || env.hidden() || !polls()) return;
      const mine = ++news;
      clock.after('poll', 10000, poll); // if this one is never answered
      call(env, 'GET', address(code), null, (status, body) => {
        if (!open || mine !== news || !polls()) return;
        if (status === 200) looked(body);
        else if (status === 0 || status === 429 || status >= 500) next();
        else failed(status, body, false);
      });
    }

    const next = () => { if (!env.hidden()) clock.after('poll', 2000, poll); else clock.cancel('poll'); };

    function looked(news_, pass) {
      room = news_;
      if (room.game !== folder || room.you.state === 'refused') {
        failed(403, { message: WORDS.end_refused }, false);
        return;
      }
      if (room.you.state === 'waiting') {
        show({ screen: 'asked', name: room.players[0]?.nickname || '' });
        next();
        return;
      }
      if (!seated) {
        seated = session(env, {
          code, pass, build: buildBytes(options.build ?? ''), handlers: options,
          changed: sessionChanged,
          ended: sessionEnded,
        });
        waiting();
        seated.start();
      } else {
        if (room.you.seat === 0) seated.gone(room.players.filter(p => p.left).map(p => p.seat));
        waiting();
        started();
      }
      if (open && polls()) next();
    }

    // Who is in: the web server knows the seats given, the service who is connected.
    function waiting() {
      if (!open || !seated) return;
      const connected = new Map(seated.players.map(p => [p.seat, p]));
      const seats = [];
      for (let seat = 0; seat < room.seats; seat++) {
        const web = room.players.find(p => p.seat === seat), live = connected.get(seat);
        if (!web && !live) { seats.push({ seat, state: 'empty' }); continue; }
        seats.push({
          seat,
          nickname: (web || live).nickname,
          you: seat === room.you.seat,
          state: web?.left || live?.state === 'left' ? 'left' : live?.state === 'here' ? 'here' : 'away',
        });
      }
      const maker = room.you.seat === 0;
      if (maker) fetchFriends();
      const nobody = seats.every(s => s.you || s.state === 'empty');
      show({
        screen: 'waiting', link: env.link(code), seats, maker,
        friends: maker && seats.some(s => s.state === 'empty') ? friends || [] : [], said, askedTimes,
        lonely: lonely && nobody && !(room.asking || []).length,
        alone: seats.every(s => s.you || s.state === 'left'),
        asking: (room.asking || []).map(a => ({ id: a.id, nickname: a.nickname, friends: !!a.friends })),
        trouble: seated.trouble, stopped: seated.stopped,
      });
    }

    // Everybody is in their seat and connected. A game gone back to needn't wait for them all.
    function started() {
      if (!open || !seated?.welcomed) return;
      // A seat somebody left, or was put out of, is never filled again, so it isn't waited for.
      const players = seated.players, gone = new Set(room.players.filter(p => p.left).map(p => p.seat));
      for (const p of players) if (p.state === 'left') gone.add(p.seat);
      if (gone.size >= room.seats - 1) return;
      if (room.you.seat === 0) seated.gone([...gone]);
      for (let seat = 0; seat < room.seats; seat++) {
        const p = players.find(x => x.seat === seat);
        if (!gone.has(seat) && (!p || (!returning && p.state === 'away'))) return;
      }
      finish(handle);
    }

    function sessionChanged() {
      if (open) {
        if (polls()) { waiting(); started(); }
      } else if (seated && !seated.over) {
        const others = state => seated.players.filter(p => p.state === state && p.seat !== seated.seat).map(p => p.nickname);
        view.status({
          away: others('away'), left: others('left'), trouble: seated.trouble, stopped: seated.stopped,
          seat: seated.seat, players: seated.players,
        });
      }
    }

    function sessionEnded(reason, words) {
      if (!open) {
        // Whoever didn't ask to leave is told why it stopped.
        if (leaving) view.destroy();
        else view.notice(words || WORDS['end_' + reason]);
        options.closed?.();
        return;
      }
      clock.cancel('poll');
      seated = null;
      env.setHash('');
      code = null;
      show({ screen: 'message', text: words || WORDS['end_' + reason], reload: reason === 'reload' });
    }

    function finish(result) {
      if (!open) return;
      open = false;
      clock.stop();
      offVisible();
      view.closeLobby();
      // The code comes out of the address, unless it is wanted to come back with after signing in.
      if (result || screen.screen !== 'signedOut') env.setHash('');
      if (result) {
        seated.resolve();
        sessionChanged();
        env.opened?.(result);
      } else {
        seated?.stop();
        seated = null;
        view.destroy();
        options.closed?.();
      }
      done(result);
    }

    begin();
  }

  // ---------- what games use ----------

  function library(env) {
    let current = null;
    const multiplayer = {
      // Whether to show a button at all.
      available() {
        return env.ready().then(() => !!env.can('multiplayer'), () => false);
      },
      // Shows the lobby. Resolves with the room, or null if they closed the window.
      open(options) {
        if (current) return current;
        let resolve, reject;
        const mine = new Promise((yes, no) => { resolve = yes; reject = no; });
        current = mine;
        const own = Object.create(options);
        own.closed = () => { current = null; };
        try {
          lobby(env, own, resolve);
        } catch (e) {
          current = null;
          reject(e);
        }
        return mine;
      },
    };
    return { multiplayer, pack, checksum };
  }

  // ---------- the browser ----------

  function browser(shed) {
    const env = {
      fetch: (path, init) => root.fetch(path, init),
      socket: address => new root.WebSocket(address),
      now: () => root.performance.now(),
      setTimeout: (fn, ms) => root.setTimeout(fn, ms),
      clearTimeout: handle => root.clearTimeout(handle),
      random: () => Math.random(),
      path: () => root.location.pathname,
      hash: () => root.location.hash,
      setHash(hash) {
        root.history.replaceState(root.history.state, '', root.location.pathname + root.location.search + hash);
      },
      link: code => root.location.origin + root.location.pathname + '#room=' + code,
      hidden: () => root.document.visibilityState === 'hidden',
      listen(type, fn) {
        const target = type === 'visibilitychange' ? root.document : root;
        target.addEventListener(type, fn);
        return () => target.removeEventListener(type, fn);
      },
      report(e) {
        if (root.reportError) root.reportError(e); else root.setTimeout(() => { throw e; });
      },
      ready: () => shed.ready || Promise.resolve(),
      concern: shed.concern && (code => shed.concern({ room: code })),
      can: name => !!shed.can?.(name),
    };
    env.view = actions => view(root, actions);
    return env;
  }

  // ---------- the screen ----------

  const STYLE = `
  :host { all: initial; }
  * { box-sizing: border-box; margin: 0; padding: 0; }
  [hidden] { display: none !important; }
  dialog, .line { color: #2b1710; font: 1.0625rem/1.45 "Chalkboard SE", "Comic Sans MS", "Comic Neue", "Trebuchet MS", ui-rounded, system-ui, sans-serif; }
  dialog {
    position: fixed; inset: 0; margin: auto; width: min(26rem, calc(100vw - 16px)); height: fit-content;
    max-width: calc(100vw - 16px); max-height: calc(100vh - 16px); max-height: calc(100dvh - 16px);
    overflow: auto; background: #f8e7bd; border: 3px solid #2b1710; border-radius: 10px 16px 9px 18px / 16px 9px 18px 10px;
    box-shadow: 0 8px 0 rgb(43 23 16 / .4); padding: 1rem; overflow-wrap: anywhere; text-align: left;
  }
  dialog::backdrop { background: rgb(20 12 30 / .7); }
  header { display: flex; gap: .5rem; align-items: start; justify-content: space-between; margin-bottom: .75rem; }
  h2 { font-size: 1.35rem; line-height: 1.2; align-self: center; }
  h2:focus { outline: none; }
  h3 { font-size: 1.1rem; margin: 1rem 0 .4rem; }
  p { margin: .5rem 0; }
  button, a.button {
    font: inherit; font-weight: 700; color: #2b1710; background: #fff8e4; border: 3px solid #2b1710;
    border-radius: 6px 10px 5px 11px; min-height: 44px; min-width: 44px; padding: .35rem .8rem; cursor: pointer;
    text-decoration: none; display: inline-flex; align-items: center; justify-content: center; text-align: center;
  }
  button.main, a.main { background: #ffd24a; }
  button:hover, a.button:hover { filter: brightness(1.06); }
  :focus-visible { outline: 4px solid #2f3561; outline-offset: 2px; }
  .row { display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; margin: .5rem 0; }
  fieldset { border: 0; margin: .5rem 0; }
  legend { font-weight: 700; margin-bottom: .4rem; }
  fieldset label { display: inline-flex; align-items: center; gap: .4rem; min-height: 44px; margin-right: 1rem; }
  input[type=radio] { width: 1.3rem; height: 1.3rem; accent-color: #2f3561; }
  input[type=text] { font: inherit; font-size: 1rem; color: #2b1710; background: #fff; border: 2px solid #2b1710; border-radius: 4px; width: 100%; min-height: 44px; padding: .3rem .5rem; }
  ul { list-style: none; }
  li { display: flex; flex-wrap: wrap; gap: .4rem; align-items: center; justify-content: space-between; padding: .35rem 0; border-bottom: 2px dashed #b08a5a; }
  li .state { font-size: .95rem; }
  li.empty { color: #6b4a30; }
  .picks { max-height: 10rem; overflow-y: auto; overscroll-behavior: contain; border: 2px solid #b08a5a; border-radius: 6px; padding: 0 .5rem; }
  .picks li { padding: 0; }
  .picks li:last-child { border: 0; }
  .picks label { display: flex; flex: 1; gap: .6rem; align-items: center; min-height: 44px; cursor: pointer; }
  input[type=checkbox] { width: 1.35rem; height: 1.35rem; flex: none; accent-color: #2f3561; }
  .games li { border: 0; }
  .games button { width: 100%; }
  .note { font-size: .95rem; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .line {
    position: fixed; z-index: 2147483000; top: calc(6px + env(safe-area-inset-top)); left: 50%; transform: translateX(-50%);
    width: max-content; max-width: calc(100vw - 16px); font-size: .9rem; background: #f8e7bd; border: 2px solid #2b1710;
    border-radius: 8px; padding: .2rem .7rem; display: flex; gap: .5rem; align-items: center; pointer-events: none; overflow-wrap: anywhere;
  }
  .line button { pointer-events: auto; min-height: 32px; padding: .1rem .6rem; border-width: 2px; }
  .line.quiet { background: none; border: 0; padding: 0; }
  `;

  // Draws the lobby and the line a game shows. Everything from elsewhere is set as text.
  function view(win, actions) {
    const doc = win.document;
    const el = (name, props, ...children) => {
      const e = doc.createElement(name);
      for (const [k, v] of Object.entries(props || {})) {
        if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
        else if (k === 'text') e.textContent = v;
        else e.setAttribute(k, v);
      }
      e.append(...children.filter(Boolean));
      return e;
    };
    const button = (text, onclick, props) => el('button', { type: 'button', text, onclick, ...props });

    const host = el('div', { 'data-shed-multiplayer': '' });
    const shadow = host.attachShadow({ mode: 'open' });
    // What is typed or pressed in here is not for the game underneath.
    for (const type of ['keydown', 'keyup', 'keypress', 'click', 'pointerdown', 'pointerup', 'mousedown', 'mouseup', 'touchstart', 'touchend', 'wheel']) {
      host.addEventListener(type, e => e.stopPropagation());
    }
    const heading = el('h2', { id: 'title', tabindex: '-1' });
    const body = el('div');
    const news = el('p', { class: 'sr', role: 'status' });
    const dialog = el('dialog', { 'aria-labelledby': 'title' },
      el('header', null, heading, button('✕', () => actions.close(), { 'aria-label': WORDS.close })), body, news);
    dialog.addEventListener('cancel', e => { e.preventDefault(); actions.close(); });
    const lineText = el('span', { role: 'status' });
    const lineButton = button(WORDS.again, () => actions.reconnect(), { hidden: '' });
    const who = button(WORDS.playersButton, () => openPlayers(), { 'aria-haspopup': 'dialog' });
    const line = el('div', { class: 'line', hidden: '' }, lineText, lineButton, who);

    // The list of players, during a game.
    const names = el('ul');
    const problem = el('p', { role: 'alert' });
    const wrong = () => actions.concern && button(WORDS.wrong, () => actions.concern());
    const more = el('div', { class: 'row' }, wrong());
    const playersTitle = el('h2', { id: 'players', tabindex: '-1', text: WORDS.playersTitle });
    const list_ = el('dialog', { 'aria-labelledby': 'players' },
      el('header', null, playersTitle, button('✕', () => closePlayers(), { 'aria-label': WORDS.close })), names, problem, more);
    list_.addEventListener('cancel', e => { e.preventDefault(); closePlayers(); });
    let latest = null, sure = null;
    function openPlayers() {
      sure = null;
      problem.textContent = '';
      drawPlayers();
      if (list_.showModal) list_.showModal(); else list_.setAttribute('open', '');
      playersTitle.focus();
    }
    function closePlayers() {
      if (list_.close) list_.close(); else list_.removeAttribute('open');
      who.focus();
    }

    // Remove, which asks once before it does.
    function removing(seat, name, redraw) {
      if (sure !== seat) {
        return button(WORDS.remove, () => { sure = seat; redraw(); }, { 'data-remove': String(seat), 'aria-label': say('removeLabel', { name }) });
      }
      return el('span', { class: 'row', role: 'group' }, el('span', { text: say('removeSure', { name }) }),
        button(WORDS.removeYes, () => { sure = null; actions.remove(seat); redraw(); }, { class: 'main', 'data-yes': '' }),
        button(WORDS.removeNo, () => { sure = null; redraw(); names.querySelector('[data-remove]')?.focus(); }));
    }
    const redrawPlayers = () => { drawPlayers(); (names.querySelector('[data-yes]') || playersTitle).focus(); };
    function drawPlayers() {
      if (!latest) return;
      keyed(names, latest.players.map(p => ({
        ...p, you: p.seat === latest.seat, sure: sure === p.seat, maker: latest.seat === 0,
      })), p => String(p.seat), p => el('li', null,
        el('span', { text: p.you ? say('you', { name: p.nickname }) : p.nickname }),
        el('span', { class: 'state', text: WORDS[p.state === 'here' ? 'here' : p.state === 'left' ? 'gone' : 'isAway'] }),
        p.maker && !p.you && p.state !== 'left' && removing(p.seat, p.nickname, redrawPlayers)));
    }
    shadow.append(el('style', { text: STYLE }), dialog, list_, line);
    for (const old of doc.querySelectorAll('[data-shed-multiplayer]')) old.remove();
    const before = doc.activeElement;
    doc.body.append(host);
    if (dialog.showModal) dialog.showModal(); else dialog.setAttribute('open', '');

    let shown = null, patch = () => {};

    // Makes a list match what it should hold, leaving alone what hasn't changed, and so the focus.
    function keyed(ul, items, key, draw) {
      const had = new Map([...ul.children].map(li => [li.dataset.key, li]));
      items.forEach((item, i) => {
        const k = key(item), sign = JSON.stringify(item);
        let li = had.get(k);
        had.delete(k);
        if (!li || li.dataset.sign !== sign) {
          const fresh = draw(item);
          fresh.dataset.key = k;
          fresh.dataset.sign = sign;
          if (li) li.replaceWith(fresh);
          li = fresh;
        }
        if (ul.children[i] !== li) ul.insertBefore(li, ul.children[i] || null);
      });
      for (const li of had.values()) li.remove();
    }

    const seatText = s => s.state === 'empty' ? WORDS.emptySeat : s.you ? say('you', { name: s.nickname }) : s.nickname;

    function waitingScreen() {
      const input = el('input', { type: 'text', readonly: '', 'aria-label': WORDS.linkLabel });
      input.addEventListener('focus', () => input.select());
      const note = el('p', { class: 'note', role: 'status' });
      const copy = button(WORDS.copy, () => {
        const byHand = () => { input.focus(); input.select(); note.textContent = WORDS.copyByHand; };
        const clip = win.navigator.clipboard;
        if (clip?.writeText) clip.writeText(input.value).then(() => { note.textContent = WORDS.copied; }, byHand);
        else byHand();
      }, { class: 'main' });
      const share = win.navigator.share && button(WORDS.share, () => {
        win.navigator.share({ url: input.value }).catch(() => {});
      });
      const seats = el('ul');
      const askers = el('ul');
      const trouble = el('p');
      const retry = button(WORDS.again, () => actions.reconnect());
      // Asking a friend: tick boxes in a list that scrolls, and one button.
      const picks = el('ul', { class: 'picks', 'aria-label': WORDS.askFriend });
      const saidWords = el('p', { class: 'note', role: 'status' });
      const askRow = el('div', { class: 'row' }, button(WORDS.askThem, () => {
        actions.invite([...picks.querySelectorAll('input')].filter(box => box.checked).map(box => box.value));
      }));
      const friendsPart = el('div', { hidden: '' }, el('h3', { text: WORDS.askFriend }), picks, askRow, saidWords);
      const lonely = el('p', { role: 'status' });
      let listed = '', ticked = 0;
      body.append(el('p', { text: WORDS.send }), input, el('div', { class: 'row' }, copy, share), note, lonely, friendsPart,
        el('h3', { text: WORDS.who }), seats, askers, el('p', { class: 'note', text: WORDS.known }), trouble, retry,
        el('div', { class: 'row' }, wrong()));
      let asked = new Set(), ready = null, last = null;
      const draw = s => {
        last = s;
        if (input.value !== s.link) input.value = s.link;
        const sign = JSON.stringify(s.friends);
        if (sign !== listed) {
          listed = sign;
          keyed(picks, s.friends, f => f.ref, f => {
            const box = el('input', { type: 'checkbox', value: f.ref });
            return el('li', null, el('label', null, box,
              el('span', { text: f.family ? say('game_family', { name: f.nickname }) : f.nickname })));
          });
          friendsPart.hidden = !s.friends.length;
        }
        if (s.askedTimes !== ticked) {
          ticked = s.askedTimes;
          for (const box of picks.querySelectorAll('input')) box.checked = false;
        }
        if (saidWords.textContent !== s.said) saidWords.textContent = s.said;
        const nobody = s.lonely ? WORDS.nobodyCame : '';
        if (lonely.textContent !== nobody) lonely.textContent = nobody;
        lonely.hidden = !nobody;
        keyed(seats, s.seats.map(x => ({ ...x, maker: s.maker, sure: sure === x.seat })), x => String(x.seat),
          x => el('li', x.state === 'empty' ? { class: 'empty' } : null,
            el('span', { text: seatText(x) }),
            x.state !== 'empty' && el('span', { class: 'state', text: WORDS[x.state === 'here' ? 'here' : x.state === 'left' ? 'gone' : 'notHere'] }),
            x.maker && !x.you && x.state !== 'empty' && x.state !== 'left' && removing(x.seat, x.nickname, () => {
              draw(last);
              (seats.querySelector('[data-yes]') || heading).focus();
            })));
        keyed(askers, s.asking, a => a.id, a => el('li', null,
          el('span', { text: say('asking', { name: a.nickname }) }),
          a.friends && el('span', { class: 'note', text: say('makesFriends', { name: a.nickname }) }),
          el('span', { class: 'row' },
            button(WORDS.letIn, () => actions.letIn(a.id), { class: 'main', 'aria-label': say('letInLabel', { name: a.nickname }) }),
            button(WORDS.no, () => actions.refuse(a.id), { 'aria-label': say('noLabel', { name: a.nickname }) }))));
        // A screen reader hears who has asked, and who has arrived.
        const newcomers = s.asking.filter(a => !asked.has(a.id))
          .map(a => say('asking', { name: a.nickname }) + (a.friends ? ' ' + say('makesFriends', { name: a.nickname }) : ''));
        const here = s.seats.filter(x => x.state === 'here' && !x.you).map(x => x.nickname);
        const arrived = ready ? here.filter(n => !ready.includes(n)).map(n => n + ': ' + WORDS.here) : [];
        if (newcomers.length || arrived.length) news.textContent = [...newcomers, ...arrived].join(' ');
        asked = new Set(s.asking.map(a => a.id));
        ready = here;
        trouble.textContent = s.alone ? WORDS.allGone : s.stopped ? WORDS.stopped : s.trouble ? WORDS.lost : '';
        trouble.hidden = !s.alone && !s.trouble && !s.stopped;
        retry.hidden = !s.stopped;
      };
      return draw;
    }

    const screens = {
      loading: () => [WORDS.title, () => body.append(el('p', { text: WORDS.loading, role: 'status' }))],
      start: s => [WORDS.title, () => {
        if (s.seats.length > 1) {
          const set = el('fieldset', null, el('legend', { text: WORDS.howMany }));
          s.seats.forEach((n, i) => {
            const radio = el('input', { type: 'radio', name: 'seats', value: String(n) });
            radio.checked = i === 0;
            set.append(el('label', null, radio, say('players', { n })));
          });
          body.append(set);
        }
        body.append(el('div', { class: 'row' }, button(WORDS.make, () => {
          actions.make(Number(body.querySelector('input:checked')?.value ?? s.seats[0]));
        }, { class: 'main' })));
        if (s.games.length) {
          body.append(el('h3', { text: WORDS.goBack }), el('ul', { class: 'games' }, ...s.games.map(g => el('li', null,
            button(g.friends.length ? say('game_with', { names: list(g.friends) }) : WORDS.game_alone, () => actions.goBack(g.code))))));
        }
      }],
      waiting: () => [WORDS.waitingTitle, () => { patch = waitingScreen(); }],
      join: s => [WORDS.joinTitle, () => body.append(el('p', { text: WORDS.joinWhy }),
        s.friends ? el('p', { text: WORDS.joinFriends }) : '',
        el('div', { class: 'row' }, button(s.friends ? WORDS.askFriends : WORDS.ask, () => actions.ask(), { class: 'main' })),
        el('p', { class: 'note', text: WORDS.known }))],
      asked: s => [WORDS.askedTitle, () => body.append(el('p', { text: say('asked', { name: s.name }), role: 'status' }),
        el('div', { class: 'row' }, wrong()))],
      signedOut: () => [WORDS.signedOutTitle, () => body.append(el('p', { text: WORDS.signedOut }),
        el('div', { class: 'row' },
          el('a', { class: 'button main', href: '/sign-in', target: '_blank', rel: 'noopener', text: WORDS.signIn }),
          button(WORDS.signedIn, () => actions.again())))],
      message: s => [WORDS.sorry, () => body.append(el('p', { text: s.text, role: 'alert' }),
        el('div', { class: 'row' },
          s.reload && button(WORDS.reload, () => win.location.reload(), { class: 'main' }),
          s.retry && button(WORDS.again, () => actions.again(), { class: 'main' }),
          button(WORDS.close, () => actions.close())))],
    };

    return {
      show(state) {
        if (shown !== state.screen) {
          shown = state.screen;
          patch = () => {};
          body.textContent = '';
          news.textContent = '';
          const [title, draw] = screens[state.screen](state);
          heading.textContent = title;
          draw();
          heading.focus();
        }
        patch(state);
      },
      closeLobby() {
        if (dialog.close && dialog.open) dialog.close();
        dialog.remove();
        before?.focus?.();
      },
      status(s) {
        const words = [];
        if (s.stopped) words.push(WORDS.stopped);
        else if (s.trouble) words.push(WORDS.lost);
        else {
          if (s.away.length) words.push(say(s.away.length > 1 ? 'awayMany' : 'away', { names: list(s.away) }));
          if (s.left.length) words.push(say(s.left.length > 1 ? 'leftMany' : 'left', { names: list(s.left) }));
        }
        const text = words.join(' ');
        if (lineText.textContent !== text) lineText.textContent = text;
        lineText.hidden = !text;
        line.hidden = false;
        line.classList.toggle('quiet', !text);
        lineButton.hidden = !s.stopped;
        latest = s;
        if (list_.open) drawPlayers();
      },
      problem(text) { problem.textContent = text; news.textContent = text; },
      // The room is over for this player: say so, until they press OK.
      notice(text) {
        if (list_.open) closePlayers();
        lineText.textContent = text;
        lineText.hidden = false;
        line.hidden = false;
        line.classList.remove('quiet');
        who.remove();
        lineButton.replaceWith(button(WORDS.ok, () => host.remove()));
      },
      destroy() { host.remove(); },
    };
  }

  // ---------- installing ----------

  const api = { library, pack, checksum, decode, encode, buildBytes, WORDS };
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  } else {
    const Shed = root.Shed = root.Shed || {};
    Shed.multiplayer = library(browser(Shed)).multiplayer;
    Shed.pack = pack;
    Shed.checksum = checksum;
    Shed.multiplayerLibrary = api; // for pretend.js
  }
})(typeof window === 'object' ? window : globalThis);
