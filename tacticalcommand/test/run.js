'use strict';
/*
 * Proves the game without a browser. Loads the logic out of ../index.html.
 *
 *   node test/run.js                full report, several minutes
 *   node test/run.js --quick        the same checks on smaller samples, under a minute
 *   node test/run.js --record FILE  rewrite golden.json from another build of the game, for example
 *                                   `git show origin/main:tacticalcommand/index.html > /tmp/main.html`.
 *                                   Only do this when the middle level is meant to play differently.
 */
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const loadCore = require('./core');
const makeBot = require('./bot');
const fingerprints = require('./golden');

const GAME = path.join(__dirname, '..', 'index.html');
const GOLDEN = path.join(__dirname, 'golden.json');
const NATIONS = ['britain', 'germany', 'france'];
const LEVEL_IDS = ['easy', 'medium', 'hard'];
const ROUND_CAP = 60;   // a game still going is not a win for anyone
const CLEAR_FALL = 6;   // points of win rate that must separate one level from the next

if (process.argv[2] === '--record') {
  const out = fingerprints(loadCore(path.resolve(process.argv[3])), 'medium');
  fs.writeFileSync(GOLDEN, `${JSON.stringify(out, null, 1)}\n`);
  console.log(`recorded ${Object.keys(out).length} games`);
  process.exit(0);
}

const quick = process.argv.includes('--quick');
const G = loadCore(process.env.TACTICAL_FILE || GAME);
const { Rules, AI, THEATRES } = G;
const bot = makeBot(G);

let failures = 0;
function test(name, run) {
  const began = Date.now();
  try {
    run();
    console.log(`ok    ${name} (${((Date.now() - began) / 1000).toFixed(1)}s)`);
  } catch (error) {
    failures++;
    console.log(`FAIL  ${name}\n      ${error.message.split('\n').slice(0, 12).join('\n      ')}`);
  }
}

const move = (core, player, state) => (state.turn === state.player && player === 'bot' ? makeBot(core)(state) : core.AI.nextAction(state));

// Every position of one game, with the action taken from it.
function replay(player, kind, seed, level) {
  const state = Rules.create('europe', player, seed, level);
  const steps = [];
  while (!state.over && state.round <= ROUND_CAP) {
    const action = move(G, kind, state);
    steps.push({ before: Rules.save(state), action });
    Rules.apply(state, action);
  }
  return { steps, end: state };
}

const sample = () => {
  const games = [];
  for (const level of LEVEL_IDS) {
    for (const player of NATIONS) {
      games.push({ player, kind: 'bot', seed: 11, level }, { player, kind: 'ai', seed: 12, level });
    }
  }
  return games;
};

/* ---------- saved games ---------- */

test('a save is one JSON object with a version number, and loads back unchanged', () => {
  const state = Rules.create('europe', 'france', 5, 'hard');
  const data = JSON.parse(Rules.save(state));
  assert.strictEqual(data.version, 1);
  assert.deepStrictEqual(Rules.load(Rules.save(state)), state);
});

test('loading a save and playing on gives exactly what never stopping would have', () => {
  // A second copy of the game, so that nothing cached by the first can help it, as after a reload.
  const fresh = loadCore(process.env.TACTICAL_FILE || GAME);
  let positions = 0, midBattle = 0;
  for (const g of sample()) {
    const whole = replay(g.player, g.kind, g.seed, g.level);
    // Every position is saved, loaded and taken on by one move, choosing that move again.
    for (let i = 0; i < whole.steps.length; i++) {
      const state = fresh.Rules.load(whole.steps[i].before);
      assert.ok(state, `position ${i} of ${JSON.stringify(g)} did not load`);
      assert.strictEqual(fresh.Rules.save(state), whole.steps[i].before);
      if (state.battle) midBattle++;
      const action = move(fresh, g.kind, state);
      assert.deepStrictEqual(action, whole.steps[i].action, `position ${i} of ${JSON.stringify(g)} chose differently`);
      fresh.Rules.apply(state, action);
      const next = whole.steps[i + 1] ? whole.steps[i + 1].before : Rules.save(whole.end);
      assert.strictEqual(fresh.Rules.save(state), next, `position ${i} of ${JSON.stringify(g)} ended elsewhere`);
      positions++;
    }
  }
  assert.ok(midBattle > 0, 'no save was taken in the middle of a battle');
  console.log(`      ${positions} positions, ${midBattle} of them in the middle of a battle`);
});

// A position part-way through a battle, which has the most to get wrong.
function fighting() {
  const found = replay('britain', 'bot', 11, 'medium').steps
    .concat(replay('britain', 'ai', 12, 'medium').steps)
    .find(s => Rules.load(s.before).battle);
  assert.ok(found);
  return found.before;
}

test('a damaged save or one from another version is ignored without an error', () => {
  const good = fighting();
  const data = JSON.parse(good);
  const bad = [null, undefined, '', 'x', 'null', '7', '[]', '{}', '{"version":1}', good.slice(0, good.length / 2),
    JSON.stringify({ ...data, version: 2 }), JSON.stringify({ state: data.state })];
  const changed = edit => { const copy = JSON.parse(good); edit(copy.state); bad.push(JSON.stringify(copy)); };
  changed(s => { s.theatre = 'atlantis'; });
  changed(s => { s.theatre = 'seAsia'; });
  changed(s => { s.theatre = 'toString'; });
  changed(s => { s.level = 'brutal'; });
  changed(s => { s.phase = 'lunch'; });
  changed(s => { s.turn = 'italy'; });
  changed(s => { s.order = ['britain', 'britain', 'france']; });
  changed(s => { s.territories.london.units = -1; });
  changed(s => { s.territories.london.units = '8'; });
  changed(s => { s.territories.london.fort = 9; });
  changed(s => { s.territories.atlantis = s.territories.london; });
  changed(s => { s.battle.to = 'atlantis'; });
  changed(s => { s.battle.rounds = 3; });
  // Every single field, taken away in turn.
  const paths = [];
  (function walk(value, at) {
    for (const key of Object.keys(value)) {
      paths.push([...at, key]);
      if (value[key] && typeof value[key] === 'object') walk(value[key], [...at, key]);
    }
  })(data.state, []);
  for (const trail of paths) {
    // Losing a whole modifier from a list still leaves a sound list.
    if (/^\d+$/.test(trail[trail.length - 1])) continue;
    changed(s => {
      const holder = trail.slice(0, -1).reduce((o, k) => o[k], s);
      delete holder[trail[trail.length - 1]];
    });
  }
  for (const text of bad) assert.strictEqual(Rules.load(text), null, `accepted ${String(text).slice(0, 300)}`);
});

test('whatever is accepted can be played on', () => {
  const good = fighting();
  let seed = 1, accepted = 0;
  const random = n => { seed = (Math.imul(seed, 48271) + 1) % 2147483647; return Math.abs(seed) % n; };
  const values = [null, 0, 1, -1, 2.5, '', 'london', 'britain', 'supply', true, false, [], {}];
  for (let i = 0; i < 1500; i++) {
    const copy = JSON.parse(good);
    let holder = copy.state;
    let key;
    for (;;) {
      const keys = Object.keys(holder);
      key = keys[random(keys.length)];
      if (!holder[key] || typeof holder[key] !== 'object' || !Object.keys(holder[key]).length || random(3) === 0) break;
      holder = holder[key];
    }
    holder[key] = values[random(values.length)];
    const state = Rules.load(JSON.stringify(copy));
    if (!state) continue;
    accepted++;
    state.level = 'medium';
    for (let step = 0; step < 40 && !state.over; step++) Rules.apply(state, AI.nextAction(state));
  }
  assert.ok(accepted > 0);
});

/* ---------- difficulty ---------- */

test('the middle level plays move for move as main did', () => {
  const golden = JSON.parse(fs.readFileSync(GOLDEN, 'utf8'));
  const now = fingerprints(G, 'medium');
  const differ = Object.keys(golden).filter(k => golden[k] !== now[k]);
  assert.strictEqual(differ.length, 0, `${differ.length} of ${Object.keys(golden).length} games differ, first: ${differ[0]}`);
});

test('a level changes only how the AI chooses, never the rules, the dice or the supply', () => {
  const start = JSON.parse(Rules.save(Rules.create('europe', 'germany', 99, 'medium'))).state;
  for (const level of LEVEL_IDS) {
    const state = Rules.create('europe', 'germany', 99, level);
    assert.deepStrictEqual({ ...state, level: 'medium' }, start);
    // The same actions give the same game at every level.
    const reference = Rules.create('europe', 'germany', 99, 'medium');
    for (let i = 0; i < 200 && !reference.over; i++) {
      const action = AI.nextAction(reference);
      Rules.apply(reference, action);
      Rules.apply(state, action);
    }
    assert.deepStrictEqual({ ...state, level: 'medium' }, reference);
  }
});

test('choosing a move leaves the game as it was, and gives the same answer twice', () => {
  const state = Rules.create('europe', 'britain', 4, 'hard');
  for (let i = 0; i < 60 && !state.over; i++) {
    const before = Rules.save(state);
    const action = AI.nextAction(state);
    assert.strictEqual(Rules.save(state), before);
    assert.deepStrictEqual(AI.nextAction(state), action);
    Rules.apply(state, action);
  }
});

function botRate(player, level, games) {
  let wins = 0, unfinished = 0;
  for (let seed = 1; seed <= games; seed++) {
    const state = Rules.create('europe', player, seed * 7919, level);
    while (!state.over && state.factions[player].alive && state.round <= ROUND_CAP) {
      Rules.apply(state, move(G, 'bot', state));
    }
    if (state.winner === player) wins++;
    else if (!state.over && state.factions[player].alive) unfinished++;
  }
  return { win: wins / games * 100, unfinished };
}

test('the same simple player wins clearly less often at each harder level, with every nation', () => {
  const games = { easy: 600, medium: 600, hard: quick ? 45 : 300 };
  console.log(`      win rate of the simple player (games: easy ${games.easy}, medium ${games.medium}, hard ${games.hard})`);
  console.log('      nation     easy  medium   hard');
  const faults = [];
  for (const nation of NATIONS) {
    const rates = LEVEL_IDS.map(level => botRate(nation, level, games[level]));
    const [easy, medium, hard] = rates.map(r => r.win);
    console.log(`      ${nation.padEnd(9)}${[easy, medium, hard].map(v => `${v.toFixed(1)}%`.padStart(7)).join(' ')}`
      + `   unfinished after ${ROUND_CAP} rounds: ${rates.map(r => r.unfinished).join(', ')}`);
    if (easy - medium < CLEAR_FALL) faults.push(`${nation}: easy to medium`);
    if (medium - hard < CLEAR_FALL) faults.push(`${nation}: medium to hard`);
  }
  assert.strictEqual(faults.length, 0, `no clear fall for ${faults.join('; ')}`);
});

test('how often each nation wins when the AI plays all sides', () => {
  const games = { easy: quick ? 300 : 1500, medium: quick ? 300 : 1500, hard: quick ? 15 : 300 };
  console.log('      level    games  britain germany  france  unfinished  rounds');
  for (const level of LEVEL_IDS) {
    const wins = { britain: 0, germany: 0, france: 0 };
    let unfinished = 0, rounds = 0;
    for (let seed = 1; seed <= games[level]; seed++) {
      // Each nation takes the first move in turn.
      const state = Rules.create('europe', NATIONS[seed % 3], seed * 104729, level);
      while (!state.over && state.round <= ROUND_CAP) Rules.apply(state, AI.nextAction(state));
      if (state.winner) wins[state.winner]++;
      else unfinished++;
      rounds += state.round;
    }
    const share = n => `${(n / games[level] * 100).toFixed(1)}%`.padStart(8);
    console.log(`      ${level.padEnd(8)}${String(games[level]).padStart(6)} ${NATIONS.map(n => share(wins[n])).join('')}`
      + `${share(unfinished).padStart(12)}${(rounds / games[level]).toFixed(1).padStart(8)}`);
  }
});

/* ---------- theatres ---------- */

test("a theatre's own rule reaches income, combat and the start of a turn", () => {
  const core = loadCore(process.env.TACTICAL_FILE || GAME);
  let turns = 0;
  core.THEATRES.test = {
    ...core.THEATRES.europe,
    rule: {
      income: (state, id, amount) => amount + 7,
      modifiers: (state, from, to, attack, defence, add) => add(attack, 'Test weather', -0.5),
      startTurn: () => { turns++; }
    }
  };
  const plain = core.Rules.create('europe', 'germany', 1);
  const ruled = core.Rules.create('test', 'germany', 1);
  assert.strictEqual(turns, 1);
  assert.strictEqual(core.Rules.income(ruled, 'germany'), core.Rules.income(plain, 'germany') + 7);
  const mods = core.Rules.modifiers(ruled, 'rhineland', 'paris');
  assert.ok(mods.attack.some(m => m.label === 'Test weather'));
  assert.strictEqual(mods.attackTotal, core.Rules.modifiers(plain, 'rhineland', 'paris').attackTotal - 0.5);
});

if (failures) console.log(`\n${failures} failed`);
else console.log('\nall passed');
process.exitCode = failures ? 1 : 0;
