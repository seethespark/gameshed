
// ===== PLAYING WITH FRIENDS (SPEC.md §8): no DOM =====
// The shared record, the actions that change it, and one player's clock. Nothing here knows where a
// scrap is: each page judges its own duck, and says only that it has one.
const Together = (function () {
  const RULES = {
    most: 4,
    rounds: 5,
    finish: 20,      // s the others have once the first duck is in
    grace: 3,        // s after the bell before the host calls time, for a duck already on its way
    awayWait: 10,    // s, when only players who are away are still making
    card: 8,         // s the card shows before the next round
    firstStars: 3,
    duckStars: 1,
  };
  const SAY = { round: 1, duck: 2, time: 3, gone: 4, again: 5, quack: 6, clock: 7 };
  const WAITING = 0, MAKING = 1, CARD = 2, OVER = 3;
  const NOBODY = 255;

  const eachSeat = f => Array.from({ length: RULES.most }, (_, i) => f(i));
  const bit = (mask, seat) => (mask & (1 << seat)) !== 0;
  const fresh = () => ({ seats: 0, match: 1, round: 0, phase: WAITING, seed: 0, types: [], first: NOBODY, done: 0, quacked: 0, gone: 0, stars: eachSeat(() => 0) });

  const seatsIn = g => eachSeat(i => i).filter(i => i < g.seats && !bit(g.gone, i));
  const winners = g => {
    const most = Math.max.apply(null, seatsIn(g).map(i => g.stars[i]));
    return seatsIn(g).filter(i => g.stars[i] === most);
  };

  function pack_(pack, Rules, g) {
    const type = i => g.types[i] ? Rules.ORDERS.indexOf(g.types[i]) + 1 : 0;
    const w = pack.writer().u8(1).u8(g.seats).varint(g.match).u8(g.round).u8(g.phase).u32(g.seed)
      .u8(type(0)).u8(type(1)).u8(g.first).u8(g.done).u8(g.quacked).u8(g.gone);
    g.stars.forEach(n => w.u8(n));
    return w.done();
  }
  function unpack(pack, Rules, bytes) {
    const r = pack.reader(bytes), g = fresh();
    if (r.u8() !== 1) throw new RangeError('another version');
    g.seats = r.u8(); g.match = r.varint(); g.round = r.u8(); g.phase = r.u8(); g.seed = r.u32();
    g.types = [r.u8(), r.u8()].filter(n => n).map(n => Rules.ORDERS[n - 1]);
    g.first = r.u8(); g.done = r.u8(); g.quacked = r.u8(); g.gone = r.u8();
    g.stars = eachSeat(() => r.u8());
    r.done();
    if (g.seats > RULES.most || g.round > RULES.rounds || g.phase > OVER || g.types.some(t => !t)) throw new RangeError('no such game');
    return g;
  }

  const over = g => g.round >= RULES.rounds ? OVER : CARD;
  // The round ends by itself once everybody still in the game has a duck.
  function settle(g) {
    const left = seatsIn(g);
    if (g.seats && left.length < 2) g.phase = OVER;
    else if (g.phase === MAKING && left.every(i => bit(g.done, i))) g.phase = over(g);
  }

  /* One action, the same in every browser. An illegal, late or repeated one changes nothing and
     answers null; otherwise what happened, for the screen. Only the record and the bytes decide. */
  function apply(pack, Rules, rng, g, seat, bytes) {
    let kind, a = {};
    try {
      const r = pack.reader(bytes);
      kind = r.u8();
      if (kind === SAY.gone) a.who = r.u8();
      else {
        a.match = r.varint();
        if (kind === SAY.round) { a.round = r.u8(); a.seats = r.u8(); a.seed = r.u32(); }
        else if (kind === SAY.duck || kind === SAY.time || kind === SAY.quack) a.round = r.u8();
        else if (kind !== SAY.again) return null;
      }
      r.done();
    } catch (e) {
      return null;
    }

    if (kind === SAY.round) {
      if (a.match !== g.match || (g.phase !== WAITING && g.phase !== CARD) || a.round !== g.round + 1 || a.round > RULES.rounds) return null;
      if (g.seats ? a.seats !== g.seats : a.seats < 2 || a.seats > RULES.most) return null;
      if (!(seat >= 0 && seat < a.seats)) return null;
      g.seats = a.seats;
      g.round = a.round;
      g.seed = a.seed;
      g.types = Rules.chooseOrder(a.round, g.types, rng((a.seed ^ 0x3c3c) >>> 0));
      g.first = NOBODY;
      g.done = g.quacked = 0;
      g.phase = MAKING;
      return { t: 'round' };
    }
    if (!(seat >= 0 && seat < g.seats) || bit(g.gone, seat)) return null;
    if (kind === SAY.gone) {
      if (a.who >= g.seats || a.who === seat || bit(g.gone, a.who)) return null;
      g.gone |= 1 << a.who;
      settle(g);
      return { t: 'gone', seat: a.who };
    }
    if (a.match !== g.match) return null;
    if (kind === SAY.again) {
      if (g.phase !== OVER || seatsIn(g).length < 2) return null;
      Object.assign(g, fresh(), { seats: g.seats, match: g.match + 1, gone: g.gone });
      return { t: 'again' };
    }
    if (a.round !== g.round) return null;
    if (kind === SAY.quack) {
      if (g.phase === WAITING || !bit(g.done, seat) || bit(g.quacked, seat)) return null;
      g.quacked |= 1 << seat;
      return { t: 'quack', seat: seat };
    }
    if (g.phase !== MAKING) return null;
    if (kind === SAY.time) {
      g.phase = over(g);
      return { t: 'time' };
    }
    if (bit(g.done, seat)) return null;
    const first = g.first === NOBODY;
    if (first) g.first = seat;
    g.done |= 1 << seat;
    g.stars[seat] = Math.min(255, g.stars[seat] + (first ? RULES.firstStars : RULES.duckStars));
    settle(g);
    return { t: 'duck', seat: seat, first: first };
  }

  /* One player's part. `shed` is the shared script, `now` gives milliseconds and `random` is 0 to 1. */
  function create(shed, now, Rules, rng, random) {
    const pack = shed.pack;
    let game = fresh(), room = null, clock = null, cast = 0;
    const said = {};
    const F = { events: [], players: [], onOver: null };

    const head = kind => pack.writer().u8(kind);
    const about = kind => head(kind).varint(game.match).u8(game.round);
    const send = w => room.act(w.done());
    const key = () => game.match + ':' + game.round;
    /* The host says some things itself, and says them again only after a while. */
    const saidLately = (what, t) => { if (t - (said[what] || -1e9) < 3000) return true; said[what] = t; return false; };
    const away = seat => { const p = F.players.find(x => x.seat === seat); return !p || p.state !== 'here'; };

    /* This browser's clock for the round, started when it first hears of it. */
    function watch() {
      const t = now();
      if (game.phase === OVER || game.phase === CARD) {
        if (!clock || clock.ended !== key()) clock = { ended: key(), at: t };
        return;
      }
      if (game.phase !== MAKING) return;
      if (!clock || clock.key !== key()) clock = { key: key(), end: t + Rules.spec(game.round).time * 1000, first: false, alone: 0 };
      if (game.first !== NOBODY && !clock.first) { clock.first = true; clock.end = Math.min(clock.end, t + RULES.finish * 1000); }
    }

    F.handlers = {
      seats: [2, 4],
      build: 'duck-1',
      load(bytes) {
        let g = fresh();
        if (bytes) { try { g = unpack(pack, Rules, bytes); } catch (e) { g = fresh(); } }
        game = g;
        F.events.length = 0;
        watch();
      },
      action(seat, bytes) {
        const ev = apply(pack, Rules, rng, game, seat, bytes);
        if (!ev) return;
        F.events.push(ev);
        F.dirty = true;
        watch();
      },
      cast(seat, bytes) {
        try {
          const r = pack.reader(bytes);
          if (r.u8() !== SAY.clock) return;
          const match = r.varint(), round = r.u8(), left = r.u8();
          r.done();
          watch();
          // Everybody takes the shortest clock, so one opened again mid-round soon agrees.
          if (game.phase === MAKING && match === game.match && round === game.round) clock.end = Math.min(clock.end, now() + left * 1000);
        } catch (e) { /* not for us */ }
      },
      snapshot: () => pack_(pack, Rules, game),
      checksum: () => shed.checksum(pack_(pack, Rules, game)),
      players(list) { F.players = list; },
      over(reason) { room = null; if (F.onOver) F.onOver(reason); }
    };

    F.attach = r => { room = r; F.players = r.players; watch(); };

    function hostDuties(t) {
      const gone = F.players.find(p => p.state === 'left' && p.seat < game.seats && !bit(game.gone, p.seat));
      if (gone && !saidLately('gone' + gone.seat, t)) send(head(SAY.gone).u8(gone.seat));
      const next = () => head(SAY.round).varint(game.match).u8(game.round + 1).u8(game.seats || room.seats).u32(Math.floor(random() * 4294967296));
      if (game.phase === WAITING) { if (!saidLately('round' + key(), t)) send(next()); }
      else if (game.phase === CARD) { if (t - clock.at >= RULES.card * 1000 && !saidLately('round' + key(), t)) send(next()); }
      else if (game.phase === MAKING) {
        const making = seatsIn(game).filter(i => !bit(game.done, i));
        const onlyAway = making.length < seatsIn(game).length && making.every(away);
        clock.alone = onlyAway ? clock.alone || t : 0;
        const bell = t >= clock.end + RULES.grace * 1000;
        if ((bell || (clock.alone && t - clock.alone >= RULES.awayWait * 1000)) && !saidLately('time' + key(), t)) send(about(SAY.time));
      }
    }

    /* Call a few times a second. */
    F.update = () => {
      if (!room) return;
      const t = now();
      watch();
      if (room.isHost) {
        hostDuties(t);
        if (F.dirty) { F.dirty = false; room.save(); }
      }
      if (game.phase === MAKING && t - cast >= 1000) {
        cast = t;
        room.cast(head(SAY.clock).varint(game.match).u8(game.round).u8(Math.min(255, F.left())).done());
      }
      if (game.phase === OVER && F.finished !== game.match) { F.finished = game.match; room.finished(); }
    };

    /* Whole seconds, or with a fraction for the page's own clock. */
    F.secondsLeft = () => game.phase === MAKING && clock && clock.key === key() ? Math.max(0, (clock.end - now()) / 1000) : 0;
    F.left = () => Math.ceil(F.secondsLeft());
    F.nextIn = () => game.phase === CARD && clock ? Math.max(0, Math.ceil(RULES.card - (now() - clock.at) / 1000)) : null;
    F.done = seat => bit(game.done, seat);
    F.hasQuacked = () => !!room && bit(game.quacked, room.seat);
    F.making = () => seatsIn(game).filter(i => !bit(game.done, i));

    /* The judge has accepted our duck. There is nothing more to send than that. */
    F.duck = () => { if (room && game.phase === MAKING && !bit(game.done, room.seat)) send(about(SAY.duck)); };
    F.quack = () => { if (room && game.phase !== WAITING && bit(game.done, room.seat) && !bit(game.quacked, room.seat)) send(about(SAY.quack)); };
    F.again = () => { if (room && game.phase === OVER) send(head(SAY.again).varint(game.match)); };
    F.leave = () => { if (room) room.leave(); };
    F.nameOf = seat => { const p = F.players.find(x => x.seat === seat); return p ? p.nickname : 'Player ' + (seat + 1); };

    Object.defineProperties(F, {
      game: { get: () => game },
      room: { get: () => room },
      seat: { get: () => room ? room.seat : -1 }
    });
    return F;
  }

  return { RULES, SAY, WAITING, MAKING, CARD, OVER, NOBODY, fresh, apply, pack: pack_, unpack, create, seatsIn, winners };
})();
if (typeof module !== 'undefined') module.exports = Together;
