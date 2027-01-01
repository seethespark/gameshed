// A pretend multiplayer service, web server, network and clock, for tests. It is never deployed.
// specs/multiplayer-library.md says how to use it. The real library runs on top: this only stands in
// for WebSocket, fetch and the clock, and presses the lobby's buttons.
//
// The service here follows multiplayer/SPEC.md, as multiplayer/room in Go does.
(function (root) {
  'use strict';

  const NAMES = ['Ada', 'Bo', 'Cy', 'Dee', 'Eve', 'Fin', 'Gus', 'Hal'];
  const CODE = 'PRETEND2';
  const realTimeout = root.setTimeout.bind(root); // kept in case a test replaces it

  // mulberry32: small, and the same everywhere.
  function random(seed) {
    let a = seed >>> 0;
    return () => {
      a = (a + 0x6d2b79f5) >>> 0;
      let t = Math.imul(a ^ (a >>> 15), a | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  const settled = value => ({ then(ok) { const next = ok ? ok(value) : value; return next?.then ? next : settled(next); } });
  const same = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);

  function make(library) {
    const { pack, checksum } = library;
    const writer = (type, low = 0) => pack.writer().u8(type * 16 + low);

    return function pretend(options = {}) {
      const count = options.players ?? 2;
      if (!(count >= 2 && count <= 8)) throw new RangeError('pretend: players is 2 to 8');
      const lose = options.lose ?? 0;
      const [soonest, latest] = options.delay ?? [20, 80];
      const chance = random(options.seed ?? 1);
      const lag = () => soonest + Math.floor(chance() * (latest - soonest + 1));

      // ---------- the clock ----------

      let now = 0, order = 0;
      const queue = []; // a heap of events, by time and then by the order they were made
      const before = (a, b) => a.at < b.at || (a.at === b.at && a.order < b.order);
      function later(ms, fn) {
        const event = { at: now + Math.max(0, ms), order: order++, fn, off: false };
        let i = queue.push(event) - 1;
        for (let up; i > 0 && before(event, queue[up = (i - 1) >> 1]); i = up) queue[i] = queue[up];
        queue[i] = event;
        return event;
      }
      function first() {
        const top = queue[0], last = queue.pop();
        if (queue.length) {
          let i = 0;
          for (;;) {
            let c = 2 * i + 1;
            if (c >= queue.length) break;
            if (c + 1 < queue.length && before(queue[c + 1], queue[c])) c++;
            if (!before(queue[c], last)) break;
            queue[i] = queue[c];
            i = c;
          }
          queue[i] = last;
        }
        return top;
      }

      const errors = [];
      const net = { errors, finished: 0, cameBacks: 0, asked: [], largest: { act: 0, cast: 0, save: 0 } };

      // ---------- the service (multiplayer/SPEC.md) ----------

      const fresh = () => ({
        players: Array.from({ length: 8 }, () => ({ known: false, left: false, nickname: '', lastID: 0 })),
        host: -1, epoch: 0, snapshot: new Uint8Array(0), snapSeq: 0, log: [], build: null,
      });
      const copy = s => ({
        ...s, players: s.players.map(p => ({ known: p.known, left: p.left, nickname: p.nickname, lastID: p.lastID })), log: s.log.slice(),
      });
      let room = fresh(), disk = fresh(), written = -1e9, writing = null, serviceDown = false;
      let recovering = false, recoverBy = null, asked = -1, wanted = 0, resyncBy = null, moveHost = null;
      const conns = new Set();

      const seated = i => [...conns].find(c => c.seat === i && !c.shut);
      const connected = () => [...conns].filter(c => c.seat !== null && !c.shut).length;
      const lowest = () => { for (let i = 0; i < 8; i++) if (seated(i)) return i; return -1; };
      const newest = () => room.snapSeq + room.log.length;

      function changed() {
        if (writing) return;
        writing = later(Math.max(0, written + 5000 - now), () => { writing = null; written = now; disk = copy(room); });
      }

      const error = reason => writer(9).u8(reason).done();
      const want = seq => writer(6).varint(seq).done();
      const list = w => {
        const known = room.players.map((p, seat) => ({ p, seat })).filter(x => x.p.known);
        w.u8(known.length);
        for (const { p, seat } of known) {
          const name = new TextEncoder().encode(p.nickname);
          w.u8(seat).u8(p.left ? 2 : seated(seat) ? 1 : 0).u8(name.length).raw(name);
        }
        return w;
      };
      function welcome(c) {
        const p = room.players[c.seat];
        const w = writer(1, c.seat).u8(room.host).varint(room.epoch).varint(p.lastID).varint(room.snapSeq);
        list(w).varint(room.snapshot.length).raw(room.snapshot);
        for (const a of room.log) w.u8(a.from).varint(a.data.length).raw(a.data);
        c.welcomed = true;
        c.resync = false;
        c.toClient(w.done());
      }
      const toWelcomed = (except, bytes) => {
        for (const c of conns) if (!c.shut && c.welcomed && c.seat !== except) c.toClient(bytes);
      };
      const tellPlayers = except => toWelcomed(except, list(writer(4)).done());
      const tellHost = except => toWelcomed(except, writer(5, room.host).varint(room.epoch).done());

      function setHost(i) {
        room.host = i;
        room.epoch++;
        moveHost = stop(moveHost);
        changed();
      }
      const stop = event => { if (event) event.off = true; return null; };

      function settleHost() {
        if (room.host < 0) return false;
        const next = lowest();
        if (seated(room.host) || next < 0) moveHost = stop(moveHost);
        else if (room.players[room.host].left) { setHost(next); return true; } else if (!moveHost) {
          moveHost = later(10000, () => {
            moveHost = null;
            const n = lowest();
            if (n < 0) return;
            setHost(n);
            tellHost(-1);
            answerResyncs();
          });
        }
        return false;
      }

      function bye(c, reason) {
        const retry = [2, 10, 11, 13].includes(reason) ? 1 : 0;
        c.toClient(writer(8).u8(reason).u8(retry).done());
        c.shutdown();
      }

      // A connection that has ended, by dropping or leaving.
      function gone(c) {
        const i = c.seat;
        c.seat = null;
        c.welcomed = false;
        if (i === null || seated(i)) return;
        if (!connected()) {
          recoverBy = stop(recoverBy);
          resyncBy = stop(resyncBy);
          asked = -1;
        }
        const moved = settleHost();
        tellPlayers(i);
        if (moved) { tellHost(i); answerResyncs(); }
        if (asked === i) { room.players[i].tried = true; asked = -1; choose(); } else recover();
        if (resyncBy && i === room.host) answerResyncs();
      }

      function answerResyncs() {
        resyncBy = stop(resyncBy);
        for (const c of conns) if (c.resync && !c.shut) welcome(c);
      }

      function recover() {
        if (!recovering || asked >= 0 || !connected()) return;
        const waiting = room.players.some((p, i) => p.known && !p.left && !seated(i));
        if (waiting && recoverBy && !recoverBy.fired) return;
        choose();
      }

      function choose() {
        if (!recovering || !connected()) return;
        let best = null;
        for (const c of conns) {
          if (!c.shut && c.seat !== null && !room.players[c.seat].tried && c.have > 0 && c.have - 1 > newest() && (!best || c.have > best.have)) best = c;
        }
        if (!best) { recovered(); return; }
        asked = best.seat;
        wanted = best.have - 1;
        stop(recoverBy);
        recoverBy = later(5000, () => {
          recoverBy.fired = true;
          if (asked >= 0) { room.players[asked].tried = true; asked = -1; }
          choose();
        });
        best.toClient(want(wanted));
      }

      function recovered() {
        recovering = false;
        recoverBy = stop(recoverBy);
        asked = -1;
        changed();
        for (const c of conns) if (!c.shut && c.seat !== null) welcome(c);
      }

      function hello(c, r) {
        const build = r.take(8).slice();
        const have = r.varint();
        const t = JSON.parse(new TextDecoder().decode(r.rest()));
        const p = room.players[t.s];
        if (t.e < now) { bye(c, 2); return; }
        if (p.left) { bye(c, 14); return; }
        const others = connected() - (seated(t.s) ? 1 : 0);
        if (room.build && !same(build, room.build) && others > 0) { bye(c, 3); return; }
        const old = seated(t.s);
        if (old) { old.seat = null; old.welcomed = false; bye(old, 12); }
        room.build = build;
        Object.assign(p, { known: true, nickname: t.n, tried: false });
        Object.assign(c, { seat: t.s, welcomed: false, expect: 0, have, resync: false });
        c.renewed = now;
        renewBy(c);
        changed();
        let moved = false;
        if (room.host < 0) room.host = t.s;
        else moved = settleHost();
        if (recovering) {
          c.toClient(error(4));
          if (!recoverBy) recoverBy = later(10000, () => { recoverBy.fired = true; recover(); });
          if (asked === t.s) c.toClient(want(wanted));
        } else {
          welcome(c);
        }
        tellPlayers(t.s);
        if (moved) tellHost(t.s);
        recover();
      }

      function renewBy(c) {
        stop(c.expiry);
        c.expiry = later(15 * 60000, () => { if (!c.shut && c.seat !== null) { bye(c, 11); gone(c); } });
      }

      // A token bucket, as the service has.
      function allow(c, kind, each, burst) {
        const b = c.buckets[kind] || (c.buckets[kind] = { spent: 0, at: now });
        b.spent = Math.max(0, b.spent - (now - b.at) / 1000 * each);
        b.at = now;
        if (b.spent > burst - 1) return false;
        b.spent++;
        return true;
      }
      const other = c => allow(c, 'other', 20, 40);

      function keep(seq, data) {
        room.log = room.log.slice(seq - room.snapSeq);
        room.snapshot = data;
        room.snapSeq = seq;
        changed();
      }

      function receive(c, bytes) {
        if (c.shut) return;
        const r = pack.reader(bytes);
        const head = r.u8(), type = head >> 4, low = head & 15;
        const big = type === 4 || type === 5;
        if (bytes.length > (big ? 32768 : 1024)) {
          errors.push(new Error('pretend: a message is over the service\'s size limit: ' + bytes.length + ' bytes'));
          c.shutdown();
          gone(c);
          return;
        }
        if (c.seat === null) { if (type === 1) hello(c, r); return; }
        const i = c.seat, p = room.players[i];
        switch (type) {
          case 2: {
            const id = r.varint(), data = r.rest();
            if (id <= p.lastID || (c.expect && id !== c.expect)) return;
            c.expect = id;
            const why = recovering || !c.welcomed ? 4 : !allow(c, 'act', 10, 20) ? 7
              : room.log.length >= 256 || room.log.reduce((n, a) => n + a.data.length, data.length) > 32768 ? 8 : 0;
            if (why) { c.toClient(error(why)); return; }
            room.log.push({ from: i, data });
            p.lastID = id;
            c.expect = id + 1;
            changed();
            toWelcomed(-1, writer(2, i).varint(newest()).varint(id).raw(data).done());
            break;
          }
          case 3: {
            if (recovering || !c.welcomed || !allow(c, 'cast', 30, 30)) return;
            const data = r.rest();
            for (const to of conns) {
              if (to !== c && !to.shut && to.welcomed && (low === 15 || low === to.seat)) to.toClient(writer(3, i).raw(data).done(), true);
            }
            break;
          }
          case 4: {
            if (!other(c)) return;
            const epoch = r.varint(), seq = r.varint(), data = r.rest();
            if (recovering) c.toClient(error(4));
            else if (i !== room.host) c.toClient(error(5));
            else if (epoch !== room.epoch || seq < room.snapSeq || seq > newest()) c.toClient(error(6));
            else keep(seq, data);
            break;
          }
          case 5: {
            if (!other(c)) return;
            const seq = r.varint(), data = r.rest();
            if (recovering && i === asked && seq >= wanted && seq - wanted <= 256) {
              room.snapshot = data;
              room.snapSeq = seq;
              room.log = [];
              recovered();
            } else if (!recovering && resyncBy && i === room.host && seq >= wanted && seq >= room.snapSeq && seq <= newest()) {
              keep(seq, data);
              answerResyncs();
            } else {
              c.toClient(error(6));
            }
            break;
          }
          case 6:
            p.left = true;
            changed();
            bye(c, 14);
            gone(c);
            break;
          case 10: {
            // Seat 0 only, never rate limited, and ignored for a seat never seen.
            if (i !== 0) { c.toClient(error(5)); return; }
            if (low === 0 || low > 7 || !room.players[low].known || room.players[low].left) return;
            const gonner = seated(low);
            room.players[low].left = true;
            changed();
            if (gonner) { bye(gonner, 14); gone(gonner); } else {
              const moved = settleHost();
              tellPlayers(-1);
              if (moved) tellHost(-1);
            }
            break;
          }
          case 7: {
            const seq = r.varint(), sum = r.u32();
            if (!recovering && c.welcomed && other(c)) toWelcomed(i, writer(7, i).varint(seq).u32(sum).done());
            break;
          }
          case 8: {
            if (recovering || !c.welcomed || !allow(c, 'resync', 0.5, 1)) return;
            const h = seated(room.host);
            if (i === room.host || !h?.welcomed) { welcome(c); return; }
            c.resync = true;
            if (!resyncBy) {
              wanted = newest();
              resyncBy = later(5000, answerResyncs);
              h.toClient(want(wanted));
            }
            break;
          }
          case 9: {
            if (!other(c)) return;
            const t = JSON.parse(new TextDecoder().decode(r.rest()));
            if (t.e < now) { c.toClient(error(2)); return; }
            renewBy(c);
            break;
          }
        }
      }

      // ---------- the network ----------

      // One WebSocket. Each way arrives in the order it was sent. A reliable message that is lost
      // takes the connection with it, as losing one would over TCP; a lost cast is just lost.
      function socket(player) {
        let up = 0, down = 0;
        const s = { binaryType: 'arraybuffer', bufferedAmount: 0 };
        const c = {
          seat: null, welcomed: false, shut: false, buckets: {},
          toClient(bytes, cast) {
            if (c.shut) return;
            if (cast ? chance() < lose : chance() < lose / 20) { if (!cast) breakIt(); return; }
            down = Math.max(down, now + lag());
            later(down - now, () => { if (!c.closed) s.onmessage?.({ data: bytes.slice().buffer }); });
          },
          // The service closes, after whatever it has sent has gone.
          shutdown() {
            if (c.shut) return;
            c.shut = true;
            stop(c.expiry);
            down = Math.max(down, now + lag());
            later(down - now, clientClosed);
          },
          die: breakIt,
          player,
        };
        function clientClosed() {
          player.sockets.delete(c);
          if (c.closed) return;
          c.closed = true;
          s.onclose?.({});
        }
        // The network fails: both ends find out a little later, and what was on the way is gone.
        function breakIt() {
          if (c.shut) return;
          c.shut = true;
          c.broken = true;
          stop(c.expiry);
          later(lag(), () => { clientClosed(); });
          later(lag(), () => { conns.delete(c); gone(c); });
        }
        s.send = bytes => {
          if (c.closed || c.shut) return;
          const data = new Uint8Array(bytes).slice(), type = data[0] >> 4;
          const name = { 2: 'act', 3: 'cast', 4: 'save', 5: 'save' }[type];
          if (name) net.largest[name] = Math.max(net.largest[name], data.length);
          if (type === 3 ? chance() < lose : chance() < lose / 20) { if (type !== 3) breakIt(); return; }
          up = Math.max(up, now + lag());
          later(up - now, () => { if (!c.broken) receive(c, data); });
        };
        s.close = () => {
          if (c.closed) return;
          c.closed = true;
          player.sockets.delete(c);
          if (c.shut) return;
          up = Math.max(up, now + lag());
          later(up - now, () => { if (c.shut) return; c.shut = true; stop(c.expiry); conns.delete(c); gone(c); });
        };
        player.sockets.add(c);
        later(lag(), () => {
          if (c.closed || c.shut) return;
          if (player.down || serviceDown) { c.shut = true; clientClosed(); return; }
          conns.add(c);
          s.onopen?.({});
        });
        return s;
      }

      // ---------- the web server (multiplayer/SPEC.md §3) ----------

      const members = new Map(); // player -> { state: 'in' | 'waiting' | 'refused' | 'left', id }
      let made = false;
      const view = who => {
        const me = members.get(who);
        const v = {
          code: CODE, game: 'game', seats: count,
          you: { state: me.state === 'in' ? 'in' : me.state, seat: me.state === 'in' ? who.index : 0 },
          players: [],
        };
        for (const [p, m] of members) {
          if ((m.state === 'in' || m.state === 'left') && (me.state === 'in' || p.index === 0)) {
            v.players.push({ seat: p.index, nickname: p.nickname, left: m.state === 'left' || undefined });
          } else if (m.state === 'waiting' && who.index === 0) {
            (v.asking ||= []).push({ id: String(p.index), nickname: p.nickname });
          }
        }
        v.players.sort((a, b) => a.seat - b.seat);
        return v;
      };
      const pass = who => ({
        address: 'pretend:',
        ticket: btoa(String.fromCharCode(...new TextEncoder().encode(JSON.stringify({ s: who.index, n: who.nickname, e: now + 60000 }))))
          .replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''),
      });
      const notFound = [404, { code: 'rooms.not_found', message: 'That game isn\'t there.' }];

      function route(who, method, url, body) {
        const [path, query] = url.split('?');
        const [, , , code, what] = path.split('/');
        const me = members.get(who);
        // Asking a friend: `friends` is the list, and `invite` overrides the answer to asking.
        if (path === '/play/friends') return [200, { friends: options.friends ?? [] }];
        if (!code) {
          if (method === 'GET') {
            void query;
            return [200, { rooms: made && me?.state === 'in' ? [view(who)] : [] }];
          }
          made = true;
          if (!members.has(who)) members.set(who, { state: 'in' });
          return [200, { room: view(who), pass: pass(who) }];
        }
        if (code !== CODE) return notFound;
        if (what === 'ask') {
          if (me?.state === 'refused') return [403, { code: 'rooms.refused', message: 'You can\'t join that game.' }];
          if (!me) members.set(who, { state: 'waiting' });
          return [200, view(who)];
        }
        if (!me || me.state === 'left') return notFound;
        if (what === 'invite') { net.asked.push(body.to); return options.invite ?? [200, { asked: true }]; }
        if (!what) return [200, view(who)];
        if (what === 'let-in' || what === 'refuse') {
          const other = players[Number(body.id)], m = other && members.get(other);
          if (who.index !== 0 || !m) return notFound;
          if (m.state === 'waiting') m.state = what === 'let-in' ? 'in' : 'refused';
          return [200, view(who)];
        }
        if (what === 'ticket') return me.state === 'in' ? [200, pass(who)] : [409, { code: 'rooms.waiting', message: 'Not let in yet.' }];
        if (what === 'remove') {
          const other = players[body.seat], m = other && members.get(other);
          if (who.index !== 0 || !m || body.seat === 0) return notFound;
          m.state = 'left';
          return [200, view(who)];
        }
        if (what === 'leave') { me.state = 'left'; return [200, {}]; }
        if (what === 'finished') { net.finished++; return [200, {}]; }
        if (what === 'back') { net.cameBacks++; return [200, {}]; }
        return notFound;
      }

      // Answers after a while, and calls back at once when it does, so that tick() needs no promises.
      function fetch(who, url, init) {
        let ok, bad;
        const lost = who.down || chance() < lose, reached = !who.down && (!lost || chance() < 0.5);
        later(lag(), () => {
          const answer = reached ? route(who, init.method, url, init.body ? JSON.parse(init.body) : {}) : null;
          later(lag(), () => {
            if (lost || who.down || !answer) bad?.(new Error('no network'));
            else ok?.({ status: answer[0], json: () => settled(JSON.parse(JSON.stringify(answer[1]))) });
          });
        });
        return { then(yes, no) { ok = yes; bad = no; } };
      }

      // ---------- the players ----------

      function player(index) {
        const me = {
          index, nickname: options.nicknames?.[index] ?? NAMES[index], down: false, hidden: false,
          sockets: new Set(), timers: new Set(), listeners: new Set(),
          room: null, screen: null, message: null, line: null, requests: [],
          chance: random((options.seed ?? 1) * 31 + index + 1),
          baseline: null, inside: 0, game: null,
        };
        let hash = index ? '#room=' + CODE : '';
        const env = {
          fetch: (url, init) => { me.requests.push({ at: now, method: init.method, url }); return fetch(me, url, init); },
          socket: () => socket(me),
          now: () => now,
          setTimeout(fn, ms) {
            const event = later(ms, () => { me.timers.delete(event); fn(); });
            me.timers.add(event);
            return event;
          },
          clearTimeout(event) { if (event) { event.off = true; me.timers.delete(event); } },
          random: me.chance,
          path: () => '/game/',
          hash: () => hash,
          setHash: h => { hash = h; },
          link: code => 'https://pretend/game/#room=' + code,
          hidden: () => me.hidden,
          listen(type, fn) {
            const entry = { type, fn };
            me.listeners.add(entry);
            return () => me.listeners.delete(entry);
          },
          report: e => errors.push(e),
          ready: () => settled(undefined),
          can: feature => !(options.closed ?? []).includes(feature),
          opened: () => {},
        };
        me.fire = type => { for (const l of [...me.listeners]) if (l.type === type) l.fn(); };

        // Presses the lobby's buttons as a player would.
        env.view = actions => {
          let last = null;
          const press = fn => later(0, fn);
          me.actions = actions;
          return {
            show(state) {
              const moved = state.screen !== last;
              last = state.screen;
              me.screen = state;
              if (options.lobby === false) return;
              if (state.screen === 'start' && moved && index === 0) {
                if (!state.seats.includes(count)) {
                  errors.push(new Error('pretend: the game takes ' + state.seats.join(' or ') + ' players, not ' + count));
                  return;
                }
                press(() => actions.make(count));
              } else if (state.screen === 'join' && moved) {
                press(() => actions.ask());
              } else if (state.screen === 'waiting') {
                for (const a of state.asking) press(() => actions.letIn(a.id));
              } else if (state.screen === 'message' && moved) {
                me.message = state.text;
                if (state.retry) later(1000, () => actions.again());
                else press(() => actions.close());
              }
            },
            closeLobby() {},
            status(s) { me.line = s; },
            problem(text) { me.message = text; },
            notice(text) { me.message = text; },
            destroy() {},
          };
        };

        // Watches for a game changing itself where it mustn't. A game that casts runs a world of its
        // own, so it is let be; so is every game with checkState: false.
        let checking = options.checkState !== false;
        const bytes = () => Uint8Array.from(me.game.snapshot() ?? []);
        me.check = () => {
          if (!checking || me.inside || !me.baseline || net.casting || !me.game?.snapshot) return true;
          const got = bytes();
          if (same(got, me.baseline)) return true;
          me.baseline = got;
          checking = false; // once is enough
          errors.push(new Error('pretend: player ' + (index + 1) + '\'s game changed its snapshot() outside load(), action() and cast(). ' +
            'Change the game only there: call room.act() and wait for it to come back through action().'));
          return false;
        };
        const remember = () => { me.baseline = checking && me.game.snapshot ? bytes() : null; };

        function watched(game) {
          const out = {
            seats: game.seats, build: game.build,
            players: l => game.players?.(l), host: h => game.host?.(h), connected: y => game.connected?.(y),
            over: reason => { me.over = reason; game.over?.(reason); },
          };
          const change = name => (...args) => {
            if (name !== 'load') me.check();
            me.inside++;
            try {
              game[name]?.(...args);
            } finally {
              me.inside--;
              remember();
            }
          };
          out.load = change('load');
          out.action = change('action');
          out.cast = change('cast');
          if (game.snapshot) out.snapshot = () => { me.check(); return game.snapshot(); };
          if (game.checksum) out.checksum = () => game.checksum();
          return out;
        }

        const wrap = room => {
          const checked = () => { if (!me.check()) throw errors[errors.length - 1]; };
          return {
            get seat() { return room.seat; },
            get seats() { return room.seats; },
            get players() { return room.players; },
            get isHost() { return room.isHost; },
            act(b) { checked(); room.act(b); },
            cast(b, to) { net.casting = true; room.cast(b, to); },
            save() { checked(); room.save(); },
            finished: () => room.finished(),
            leave: () => room.leave(),
          };
        };

        const real = library.library(env).multiplayer;
        env.opened = room => { me.room = wrap(room); };
        const multiplayer = {
          available: () => real.available(),
          open(game) {
            me.game = game;
            me.over = null;
            me.baseline = null;
            return real.open(watched(game)).then(room => (room ? me.room : null));
          },
        };
        me.shed = { multiplayer, pack, checksum, ready: Promise.resolve(), can: () => true };
        return me;
      }

      const players = Array.from({ length: count }, (_, i) => player(i));
      const at = i => {
        if (!players[i]) throw new RangeError('pretend: there is no player ' + i);
        return players[i];
      };

      // ---------- what a test does ----------

      Object.assign(net, {
        player: at,

        tick(ms) {
          const end = now + ms;
          while (queue.length && queue[0].at <= end) {
            const event = first();
            now = event.at;
            if (!event.off) event.fn();
            if (errors.length) break;
          }
          if (!errors.length) {
            now = end;
            players.forEach(p => p.check());
          }
          if (errors.length) throw errors.shift();
        },

        // Ticks, letting promises settle, until everybody who is to play is in their seat.
        async open(games) {
          const settle = () => new Promise(done => realTimeout(done, 0));
          if (games) players.forEach((p, i) => p.shed.multiplayer.open(games(i)));
          await settle();
          for (let n = 0; n < 3000; n++) {
            if (players.every(p => p.room)) {
              await settle();
              return players.map(p => p.room);
            }
            net.tick(20);
            await settle();
          }
          throw new Error('pretend: not everybody got a room: ' + players.map((p, i) =>
            'player ' + (i + 1) + ' ' + (p.room ? 'is in' : p.game ? 'is at the ' + p.screen?.screen + ' screen' : 'never called open()')).join(', '));
        },

        // The player's network goes: the connection breaks, and nothing gets through until back().
        drop(i) {
          const p = at(i);
          p.down = true;
          for (const c of [...p.sockets]) c.die();
        },
        back(i) {
          const p = at(i);
          p.down = false;
          p.fire('online');
        },
        hide(i) { at(i).hidden = true; at(i).fire('visibilitychange'); },
        show(i) { at(i).hidden = false; at(i).fire('visibilitychange'); },

        // The maker puts a player out.
        remove(i) {
          at(i);
          at(0).actions.remove(i);
        },

        // The host's job moves to another player who is connected.
        changeHost(i) {
          const next = i ?? [...conns].filter(c => !c.shut && c.seat !== null && c.seat !== room.host).map(c => c.seat).sort()[0];
          if (next === undefined || !seated(next)) return;
          setHost(next);
          tellHost(-1);
          answerResyncs();
        },

        // The service restarts, taking `down` milliseconds. After a crash it has only what it last
        // wrote to disk, up to 5 seconds old.
        restart({ crash = false, down = 2000 } = {}) {
          serviceDown = true;
          for (const c of conns) {
            if (crash) c.die(); else bye(c, 13);
            c.seat = null;
            c.welcomed = false;
          }
          conns.clear();
          moveHost = stop(moveHost);
          recoverBy = stop(recoverBy);
          resyncBy = stop(resyncBy);
          writing = stop(writing);
          asked = -1;
          if (crash) room = copy(disk);
          else disk = copy(room);
          recovering = crash && room.players.some(p => p.known);
          later(down, () => { serviceDown = false; });
        },

        // Gives a player a wrong game behind the library's back, for checksum() to catch. Left
        // alone, `bytes` is a new game.
        wrong(i, bytes) {
          const p = at(i);
          if (!p.game?.checksum) throw new Error('pretend: only checksum() can find a wrong game, and this game has none');
          p.inside++;
          try {
            p.game.load(bytes ?? null);
          } finally {
            p.inside--;
            p.baseline = p.check && p.game.snapshot ? Uint8Array.from(p.game.snapshot() ?? []) : null;
          }
        },

        close() { queue.length = 0; conns.clear(); },
      });
      // The time, and what the service holds, for a test to look at.
      Object.defineProperties(net, {
        time: { get: () => now },
        service: { get: () => ({ host: room.host, epoch: room.epoch, seq: newest(), snapSeq: room.snapSeq, recovering }) },
      });
      return net;
    };
  }

  if (typeof module === 'object' && module.exports) module.exports = make(require('./multiplayer.js'));
  else root.pretend = make(root.Shed.multiplayerLibrary);
})(typeof window === 'object' ? window : globalThis);
