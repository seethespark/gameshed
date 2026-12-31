'use strict';
// Playing with friends (SPEC.md §16), over the pretend network (specs/multiplayer-library.md): the
// real library and the game's own record, actions and host, with no screen. SEEDS=50 runs more;
// SEED=17 runs one.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const pretend = require('../../../internal/multiplayer/lib/pretend.js');
const library = require('../../../internal/multiplayer/lib/multiplayer.js');
const makeBot = require('./bot');

const html = fs.readFileSync(path.join(__dirname, '..', 'index.html'), 'utf8');
const between = name => html.slice(html.indexOf(`/*@@${name}-START*/`), html.indexOf(`/*@@${name}-END*/`));
const G = new Function(between('CORE') + between('TOGETHER') +
  '\nreturn { THEATRES, Rules, AI, FRIENDS, SAY, createTogether, freshWar, applySaid, packWar, unpackWar, packRule, computerTurn };')();
const { pack } = library;
const bot = makeBot(G);

const THEATRES = Object.keys(G.THEATRES);
const powers = id => Object.keys(G.THEATRES[id].nations);
const SEEDS = process.env.SEED ? [Number(process.env.SEED)] : Array.from({ length: Number(process.env.SEEDS || 3) }, (_, i) => i + 1);

function random(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = Math.imul(a ^ (a >>> 15), a | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/* ---------- the record and its actions, alone ---------- */

const say = (kind, war, ...fields) => {
  const w = pack.writer().u8(kind).varint(war);
  for (const [type, v] of fields) w[type](v);
  return w.done();
};
const u8 = v => ['u8', v], vi = v => ['varint', v], u32 = v => ['u32', v];
const theatreAt = id => u8(THEATRES.indexOf(id));

function table(seats = 2, theatre = 'europe') {
  const g = G.freshWar();
  const tell = (seat, bytes) => G.applySaid(pack, g, seat, bytes);
  tell(0, say(G.SAY.setup, 1, u8(seats), theatreAt(theatre), u8(1)));
  const record = () => Buffer.from(G.packWar(pack, g)).toString('hex');
  const refused = (seat, bytes, why) => {
    const before = record();
    assert.equal(tell(seat, bytes), null, why);
    assert.equal(record(), before, why);
  };
  const rule = (seat, action, computer = false, step = g.step) => G.packRule(pack, { ...g, step }, computer, action);
  return { g, tell, record, refused, rule };
}

/* Europe, two friends: seat 0 has the nation that moves first, seat 1 the second, the computer the third. */
function started() {
  const t = table(2);
  t.tell(0, say(G.SAY.pick, 1, u8(0)));
  t.tell(1, say(G.SAY.pick, 1, u8(1)));
  assert.equal(t.tell(0, say(G.SAY.begin, 1, u32(3 * 1000))).t, 'begin');
  assert.equal(t.g.game.turn, powers('europe')[0]);
  return t;
}

test('choosing: the first to tap has the nation, and the rest are refused', () => {
  const { g, tell, refused } = table(3);
  assert.equal(tell(1, say(G.SAY.pick, 1, u8(2))).t, 'pick');
  refused(0, say(G.SAY.pick, 1, u8(2)), 'taken');
  refused(0, say(G.SAY.pick, 1, u8(7)), 'no such nation');
  refused(0, say(G.SAY.pick, 2, u8(0)), 'another war');
  refused(3, say(G.SAY.pick, 1, u8(0)), 'no such seat');
  refused(1, say(G.SAY.setup, 1, u8(3), theatreAt('americas'), u8(1)), 'only the maker changes the theatre');
  refused(0, say(G.SAY.setup, 1, u8(3), theatreAt('europe'), u8(1)), 'no change');
  assert.equal(tell(0, say(G.SAY.setup, 1, u8(3), theatreAt('americas'), u8(2))).t, 'setup');
  assert.deepEqual([g.theatre, g.level, g.picks], ['americas', 'hard', [null, null, null]]);
  tell(1, say(G.SAY.pick, 1, u8(1)));
  assert.equal(tell(0, say(G.SAY.begin, 1, u32(9))).t, 'begin');
  assert.equal(new Set(g.picks).size, 3, 'anyone who had not chosen got a free nation');
});

test('a theatre with too few powers is not offered', () => {
  const { refused } = table(5, 'seAsia');
  refused(0, say(G.SAY.setup, 1, u8(5), theatreAt('europe'), u8(1)), 'five will not fit three');
});

test('every action is checked for turn and legality, and a repeated or late one does nothing', () => {
  const { g, tell, refused, rule } = started();
  const home = Object.keys(g.game.territories).find(id => g.game.territories[id].owner === g.game.turn);
  const deploy = { type: 'deploy', to: home, count: 1 };
  refused(1, rule(1, deploy), 'not their turn');
  refused(1, rule(1, deploy, true), 'a friend’s nation is not the computer’s');
  refused(0, rule(0, deploy, true), 'nor is your own');
  refused(0, rule(0, { type: 'endTurn' }), 'illegal in the supply phase');
  refused(0, rule(0, { ...deploy, count: 1000 }), 'more than the supply');
  refused(0, rule(0, deploy, false, g.step + 1), 'out of step');
  refused(0, new Uint8Array(0), 'nothing');
  refused(0, rule(0, deploy).slice(0, 4), 'cut short');
  refused(0, Uint8Array.from([...rule(0, deploy), 0]), 'bytes left over');
  refused(0, say(99, 1), 'no such thing');
  const once = rule(0, deploy);
  assert.equal(tell(0, once).t, 'rule');
  refused(0, once, 'the same action twice');
  assert.equal(tell(0, rule(0, { type: 'endSupply' })).t, 'rule');
  assert.equal(tell(0, rule(0, { type: 'endTurn' })).t, 'rule');
  refused(0, rule(0, { type: 'endSupply' }), 'the turn has passed');
  tell(1, rule(1, { type: 'endSupply' }));
  tell(1, rule(1, { type: 'endTurn' }));
  assert.ok(G.computerTurn(g), 'nobody picked the third');
  refused(1, rule(1, { type: 'endSupply' }), 'a friend can’t move it as their own');
  assert.equal(tell(1, rule(1, { type: 'endSupply' }, true)).t, 'rule', 'whoever is host sends for the computer');
});

test('covering a turn, taking it back, leaving and a rematch', () => {
  const { g, tell, refused, rule } = started();
  const turn = () => g.game.turnCount;
  refused(0, say(G.SAY.cover, 1, vi(turn())), 'not your own turn');
  refused(0, say(G.SAY.takeback, 1, vi(turn())), 'nothing to take back');
  assert.equal(tell(1, say(G.SAY.cover, 1, vi(turn()))).t, 'cover');
  refused(0, rule(0, { type: 'endSupply' }), 'the computer has it');
  assert.equal(tell(1, rule(1, { type: 'endSupply' }, true)).t, 'rule');
  refused(1, say(G.SAY.takeback, 1, vi(turn())), 'only its owner takes it back');
  assert.equal(tell(0, say(G.SAY.takeback, 1, vi(turn()))).t, 'takeback');
  assert.equal(tell(0, rule(0, { type: 'endTurn' })).t, 'rule');
  refused(0, say(G.SAY.cover, 1, vi(turn() - 1)), 'too late');
  tell(0, say(G.SAY.cover, 1, vi(turn())));
  tell(0, rule(0, { type: 'endSupply' }, true));
  tell(0, rule(0, { type: 'endTurn' }, true));
  assert.equal(g.covered, false, 'the cover ends with the turn');

  assert.equal(tell(0, say(G.SAY.gone, 1, u8(1))).t, 'gone');
  assert.equal(g.stage, 'war');
  assert.equal(tell(1, pack.writer().u8(G.SAY.here).done()).t, 'back', 'whoever speaks is here');
  refused(0, say(G.SAY.again, 1), 'no rematch in the middle');
  // the last friend's nation left standing goes
  tell(0, say(G.SAY.gone, 1, u8(1)));
  g.game.factions[g.picks[0]].alive = false;
  for (const t of Object.values(g.game.territories)) if (t.owner === g.picks[0]) t.owner = null;
  while (g.stage === 'war') assert.ok(tell(0, rule(0, G.AI.nextAction(g.game), true)));
  assert.equal(g.stage, 'over');
  assert.equal(tell(0, say(G.SAY.again, 1)).t, 'again');
  refused(0, say(G.SAY.again, 1), 'two presses make one rematch');
  assert.deepEqual([g.war, g.stage, g.game], [2, 'choosing', null]);
});

/* ---------- the same everywhere ---------- */

test('the rules use no arithmetic that a browser may do differently', () => {
  const code = between('CORE').replace(/\/\*[\s\S]*?\*\/|\/\/.*$/gm, '');
  const used = [...new Set([...code.matchAll(/Math\.(\w+)/g)].map(m => m[1]))];
  assert.deepEqual(used.filter(f => !['abs', 'ceil', 'floor', 'imul', 'max', 'min', 'round'].includes(f)), []);
  assert.doesNotMatch(code, /\*\*|toLocale|Date\b|Intl\b|performance\./);
});

test('a state packed and unpacked is the same game, to the last key, in every theatre', () => {
  let largest = 0, battles = 0;
  for (const theatre of THEATRES) {
    for (const seed of [1, 2, 3, 4]) {
      const nations = powers(theatre);
      const state = G.Rules.create(theatre, nations[0], seed * 7919, 'medium');
      const war = { ...G.freshWar(), stage: 'war', seats: nations.length, theatre, level: 'medium', picks: [...nations], gone: nations.map(() => false), game: state };
      // long wars: large numbers, as if it had gone on for weeks
      for (let n = 0; n < 1500 && !state.over && state.round < 60; n++) {
        const bytes = G.packWar(pack, war);
        assert.equal(G.Rules.save(G.unpackWar(pack, bytes).game), G.Rules.save(state));
        largest = Math.max(largest, bytes.length);
        if (state.battle) battles++;
        G.Rules.apply(state, G.AI.nextAction(state));
      }
    }
  }
  assert.ok(battles > 0, 'some were packed in the middle of a fight');
  assert.ok(largest + 12 <= 1024, `the largest snapshot is ${largest}`);
  if (process.env.TELL) console.log('largest snapshot', largest);
});

test('a damaged snapshot is refused', () => {
  const { g } = started();
  const good = G.packWar(pack, g);
  assert.throws(() => G.unpackWar(pack, good.slice(0, -1)));
  assert.throws(() => G.unpackWar(pack, Uint8Array.from([...good, 0])));
});

/* ---------- over the pretend network ---------- */

async function friends(players, theatre, options = {}) {
  const net = pretend({ players, seed: 1, ...options });
  const seen = new Map(); // war:step -> the record there, from whoever got there first
  let n = 0;
  const all = Array.from({ length: players }, (_, i) => {
    const T = G.createTogether(net.player(i).shed, () => net.time, () => ({ theatre, level: options.level || 'medium' }), () => (options.seed || 1) * 977 + n++);
    T.handlers.seats = [2, powers(theatre).length];
    const action = T.handlers.action;
    T.handlers.action = (seat, bytes) => {
      const before = T.record.step;
      action(seat, bytes);
      if (T.record.step === before) return;
      const key = `${T.record.war}:${T.record.step}`;
      const hex = Buffer.from(G.packWar(pack, T.record)).toString('hex');
      if (!seen.has(key)) seen.set(key, hex);
      else assert.equal(hex, seen.get(key), `player ${i + 1} differs at ${key}`);
    };
    return T;
  });
  const rooms = await net.open(i => all[i].handlers);
  all.forEach((T, i) => T.attach(rooms[i]));
  const out = new Set(); // players who have left
  // what each screen would show
  const follow = () => all.forEach((T, i) => { if (!out.has(i)) while (T.next()); });
  const run = (ms, each) => {
    for (let at = 0; at < ms; at += 100) {
      net.tick(100);
      all.forEach((T, i) => { if (!out.has(i)) T.update(); });
      follow();
      if (each) each();
    }
  };
  // Whoever's turn it is plays as the runner's simple player does.
  const play = () => all.forEach((T, i) => {
    if (!out.has(i) && T.record.stage === 'war' && T.myTurn() && !T.waiting()) T.play(bot(T.record.game));
  });
  const records = () => all.filter((_, i) => !out.has(i)).map(T => Buffer.from(G.packWar(pack, T.record)).toString('hex'));
  const agree = () => {
    assert.equal(new Set(records()).size, 1, 'every browser holds the same war');
    all.forEach((T, i) => {
      if (out.has(i) || !T.record.game) return;
      // the screen's own copy, moved on action by action, comes to the same game
      assert.equal(G.Rules.save(T.view), G.Rules.save(T.record.game), `player ${i + 1}'s screen`);
    });
  };
  const choose = () => {
    run(1500);
    all.forEach((T, i) => T.pick(powers(theatre)[i]));
    run(1500);
    all[0].begin();
    run(1500);
    assert.equal(all[0].record.stage, 'war');
  };
  return { net, all, run, play, agree, choose, out, seen };
}

for (const theatre of THEATRES) {
  test(`${theatre}: the same war everywhere through loss, drops, restarts, a change of host and a friend leaving`, async () => {
    for (const seed of SEEDS) {
      const chance = random(seed * 131 + THEATRES.indexOf(theatre));
      const players = 2 + Math.floor(chance() * (powers(theatre).length - 1));
      const t = await friends(players, theatre, { seed, lose: 0.05 });
      t.choose();
      const { net, all, out } = t;
      const pickOne = () => Math.floor(chance() * players);
      let down = -1, back = 0, since = 0, actions = 0, turns = 0, turn = 0, left = false, hosted = 0, restarts = 0, covers = 0;
      const chaos = () => {
        const record = all.find((_, i) => !out.has(i)).record;
        if (record.stage !== 'war') return;
        actions = Math.max(actions, record.step);
        if (record.game.turnCount !== turn) { turn = record.game.turnCount; turns++; }
        if (down >= 0 && net.time >= back) { net.back(down); down = -1; }
        const roll = chance();
        if (down < 0 && roll < 0.01) { down = pickOne(); if (out.has(down)) down = -1; else { back = net.time + 3000 + chance() * 40000; net.drop(down); } }
        // in the middle of the computer's turn, the host's job moves
        else if (roll < 0.04 && G.computerTurn(record) && hosted < 6) { net.changeHost(); hosted++; }
        else if (roll < 0.015 && net.time - since > 20000 && restarts < 3) {
          // a killed service forgets its last few seconds, so those steps may go differently the second time
          const crash = chance() < 0.5;
          since = net.time; net.restart({ crash }); restarts++;
          if (crash) t.seen.clear();
        }
        // a friend leaves in the middle of their own turn
        if (!left && players > 2 && turns > 6) {
          const i = all.findIndex((T, k) => k > 0 && !out.has(k) && k !== down && T.myTurn() && T.record.game.phase === 'manoeuvre');
          if (i > 0) { all[i].leave(); out.add(i); left = true; }
        }
        all.forEach((T, i) => {
          if (out.has(i) || i === down) return;
          if (T.coverOffer() && chance() < 0.2) { T.cover(); covers++; }
          if (T.mayTakeBack() && chance() < 0.02) T.takeBack();
        });
      };
      const stage = () => all.find((_, i) => !out.has(i)).record.stage;
      for (let n = 0; n < 500 && stage() === 'war' && turns < 60; n++) t.run(1000, () => { chaos(); t.play(); });
      if (down >= 0) net.back(down);
      // let everything arrive, with nobody pressing anything
      t.run(40000);
      const why = `${theatre} seed ${seed}`;
      if (process.env.TELL) console.log(why, { players, turns, actions, hosted, restarts, left, covers, stage: stage(), largest: net.largest });
      t.agree();
      assert.ok(actions > 30, `${why}: ${actions} actions`);
      assert.ok(turns > 6, `${why}: ${turns} turns`);
      assert.ok(net.largest.act <= 32, `${why}: an action of ${net.largest.act} bytes`);
      assert.ok(net.largest.save <= 1024, `${why}: a save of ${net.largest.save} bytes`);
    }
  });
}

test('a whole war to its end, and a rematch', async () => {
  const t = await friends(2, 'europe', { level: 'easy' });
  t.choose();
  for (let n = 0; n < 900 && t.all[0].record.stage === 'war'; n++) t.run(1000, t.play);
  t.run(3000);
  assert.equal(t.all[1].record.stage, 'over');
  t.agree();
  assert.equal(t.net.finished, 2);
  t.all[1].again();
  t.all[0].again();
  t.run(2000);
  t.agree();
  assert.deepEqual([t.all[0].record.war, t.all[0].record.stage], [2, 'choosing']);
  assert.ok(t.all[0].record.picks.every(Boolean), 'the same nations, unless somebody changes');
  t.all[0].begin();
  t.run(2000);
  t.agree();
  assert.equal(t.all[1].record.stage, 'war');
});

test('a friend who has gone can be covered after a while, and takes it back', async () => {
  const t = await friends(2, 'europe');
  t.choose();
  const { all, net } = t;
  const mover = () => all.findIndex(T => T.myTurn());
  for (let n = 0; n < 60 && mover() < 0; n++) t.run(1000);
  const slow = mover(), other = 1 - slow;
  t.run((G.FRIENDS.nudgeWait + 1) * 1000);
  assert.ok(all[other].nudgeOffer());
  all[other].nudge();
  assert.equal(all[other].nudgeOffer(), false, 'not twice in a row');
  t.run(1000);
  assert.equal(all[other].coverOffer(), false, 'still here, and not for long enough');
  net.drop(slow);
  t.run((G.FRIENDS.awayWait - 5) * 1000);
  assert.equal(all[other].coverOffer(), false, 'not yet');
  t.run(8000);
  assert.ok(all[other].coverOffer());
  const turn = all[other].record.game.turnCount;
  all[other].cover();
  t.run(1000);
  assert.ok(all[other].record.covered);
  net.back(slow);
  for (let n = 0; n < 100 && !all[slow].mayTakeBack(); n++) t.run(50);
  assert.ok(all[slow].mayTakeBack(), 'back in time to take it over');
  all[slow].takeBack();
  t.run(1000);
  assert.equal(all[other].record.covered, false);
  assert.equal(all[other].record.game.turnCount, turn);
  assert.ok(all[slow].myTurn());
  t.run(5000);
  t.agree();
});

test('in a war of days, a friend you have not seen since you came back gets far longer', () => {
  const { g } = started();
  let time = 0;
  const T = G.createTogether(library, () => time, () => ({}));
  T.handlers.load(G.packWar(pack, g));
  const list = state => [{ seat: 0, nickname: 'Otter', state }, { seat: 1, nickname: 'Heron', state: 'here' }];
  T.attach({ seat: 1, seats: 2, isHost: true, players: list('away') });
  const after = seconds => { time += seconds * 1000; return T.coverOffer(); };
  assert.equal(after(G.FRIENDS.idleWait + 60), false, 'away between turns, as anybody is');
  assert.equal(after(G.FRIENDS.missingWait), true, 'but nobody waits for ever');
  T.handlers.players(list('here'));
  T.handlers.players(list('away'));
  assert.equal(after(G.FRIENDS.awayWait - 1), false);
  assert.equal(after(2), true, 'dropped out while playing');
});
