'use strict';
/*
 * Proves the game without a browser. Loads the logic out of ../index.html.
 *
 *   node test/run.js                full report, about a quarter of an hour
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
// Every theatre the tests play. A new one is one more line here.
const PLAYED = [
  'europe',
  'middleEast',
  'centralAfrica'
];
const FAIR = { least: 22, most: 45 };   // each nation's share at Medium when the AI plays all sides
const MOST_UNFINISHED = 5;              // per cent of those games still going at the cap
const QUICK_SLACK = 3;                  // points of grace on a smaller sample: the full run holds the line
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
const nationsOf = theatre => Object.keys(THEATRES[theatre].nations);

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
function replay(theatre, player, kind, seed, level) {
  const state = Rules.create(theatre, player, seed, level);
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
  for (const theatre of PLAYED) {
    for (const level of LEVEL_IDS) {
      for (const player of nationsOf(theatre)) {
        // The quick run takes one Hard game a theatre: they are slow and go through the same code.
        if (quick && level !== 'medium' && player !== nationsOf(theatre)[0]) continue;
        games.push({ theatre, player, kind: 'bot', seed: 11, level }, { theatre, player, kind: 'ai', seed: 12, level });
      }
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
    const whole = replay(g.theatre, g.player, g.kind, g.seed, g.level);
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
  const found = replay('europe', 'britain', 'bot', 11, 'medium').steps
    .concat(replay('europe', 'britain', 'ai', 12, 'medium').steps)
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

function botRate(theatre, player, level, games) {
  let wins = 0, unfinished = 0;
  for (let seed = 1; seed <= games; seed++) {
    const state = Rules.create(theatre, player, seed * 7919, level);
    while (!state.over && state.factions[player].alive && state.round <= ROUND_CAP) {
      Rules.apply(state, move(G, 'bot', state));
    }
    if (state.winner === player) wins++;
    else if (!state.over && state.factions[player].alive) unfinished++;
  }
  return { win: wins / games * 100, unfinished };
}

function allSides(theatre, level, games) {
  const nations = nationsOf(theatre);
  const wins = Object.fromEntries(nations.map(n => [n, 0]));
  let unfinished = 0, rounds = 0;
  for (let seed = 1; seed <= games; seed++) {
    // Each nation takes the first move in turn.
    const state = Rules.create(theatre, nations[seed % nations.length], seed * 104729, level);
    while (!state.over && state.round <= ROUND_CAP) Rules.apply(state, AI.nextAction(state));
    if (state.winner) wins[state.winner]++;
    else unfinished++;
    rounds += state.round;
  }
  return {
    share: nations.map(n => wins[n] / games * 100),
    unfinished: unfinished / games * 100,
    rounds: rounds / games
  };
}

const percent = (v, width = 7) => `${v.toFixed(1)}%`.padStart(width);

for (const theatre of PLAYED) {
  const nations = nationsOf(theatre);

  test(`${theatre}: the same simple player wins clearly less often at each harder level, with every nation`, () => {
    const games = quick ? { easy: 150, medium: 150, hard: 15 } : { easy: 1500, medium: 1500, hard: 200 };
    console.log(`      win rate of the simple player (games: easy ${games.easy}, medium ${games.medium}, hard ${games.hard})`);
    console.log('      nation     easy  medium   hard');
    const faults = [];
    let drop = 0;
    for (const nation of nations) {
      const rates = LEVEL_IDS.map(level => botRate(theatre, nation, level, games[level]));
      const [easy, medium, hard] = rates.map(r => r.win);
      console.log(`      ${nation.padEnd(9)}${[easy, medium, hard].map(v => percent(v)).join(' ')}`
        + `   unfinished after ${ROUND_CAP} rounds: ${rates.map(r => r.unfinished).join(', ')}`);
      if (easy - medium < CLEAR_FALL) faults.push(`${nation}: easy to medium`);
      drop += (medium - hard) / nations.length;
      // Too few Hard games in a quick run to judge one nation by, so it judges the theatre.
      if (!quick && medium - hard < CLEAR_FALL) faults.push(`${nation}: medium to hard`);
    }
    if (drop < CLEAR_FALL) faults.push('medium to hard, all nations');
    assert.strictEqual(faults.length, 0, `no clear fall for ${faults.join('; ')}`);
  });

  test(`${theatre}: with the AI on all sides, Medium is fair to every nation and wars end`, () => {
    const games = quick ? { medium: 450 } : { easy: 1500, medium: 1500, hard: 300 };
    const slack = quick ? QUICK_SLACK : 0;
    console.log(`      level    games ${nations.map(n => n.padStart(8)).join('')}  unfinished  rounds`);
    let fair;
    for (const level of LEVEL_IDS.filter(l => games[l])) {
      const result = allSides(theatre, level, games[level]);
      if (level === 'medium') fair = result;
      console.log(`      ${level.padEnd(8)}${String(games[level]).padStart(6)} ${result.share.map(v => percent(v, 8)).join('')}`
        + `${percent(result.unfinished, 12)}${result.rounds.toFixed(1).padStart(8)}`);
    }
    const outside = nations.filter((n, i) => fair.share[i] < FAIR.least - slack || fair.share[i] > FAIR.most + slack);
    assert.strictEqual(outside.length, 0, `outside ${FAIR.least}% to ${FAIR.most}% at Medium: ${outside.join(', ')}`);
    assert.ok(fair.unfinished < MOST_UNFINISHED + slack, `${fair.unfinished.toFixed(1)}% of Medium games unfinished`);
  });
}

/* ---------- theatres ---------- */

// A new game with the named territories handed to new owners, and it the given nation's manoeuvre.
function setUp(theatre, nation, holdings) {
  const state = Rules.create(theatre, nation, 3);
  for (const [id, [owner, units]] of Object.entries(holdings)) {
    Object.assign(state.territories[id], { owner, units, ready: units, fort: 0 });
  }
  state.phase = 'manoeuvre';
  return state;
}

test('the canal is open to whoever holds Bubastis and to nobody else', () => {
  const closed = setUp('middleEast', 'egypt', { memphis: ['egypt', 12] });
  assert.ok(!Rules.neighbours(closed, 'bubastis', 'egypt').some(n => n.id === 'uruk'));
  const open = setUp('middleEast', 'egypt', { bubastis: ['egypt', 12] });
  const targets = Rules.targets(open, 'bubastis').attack;
  assert.ok(targets.includes('uruk') && targets.includes('pasargadae'));
  assert.ok(Rules.modifiers(open, 'bubastis', 'uruk').attack.some(m => m.label === 'Canal voyage' && m.value < 0));
  // The canal does not run back to someone who has not taken the gate.
  assert.ok(!Rules.neighbours(open, 'uruk').some(n => n.id === 'bubastis'));
  assert.strictEqual(Rules.check(open, { type: 'attack', from: 'bubastis', to: 'uruk', count: 5 }), null);
  const persian = setUp('middleEast', 'persia', { bubastis: ['egypt', 12] });
  assert.ok(!Rules.targets(persian, 'pasargadae').attack.includes('bubastis'));
  assert.match(THEATRES.middleEast.rule.status(open), /Egypt/);
});

test('a river carries units two steps, and dry land one', () => {
  const state = setUp('centralAfrica', 'lunda', { lulua: ['lunda', 5], kuba: ['lunda', 1], teke: ['lunda', 1], upperkasai: ['lunda', 5] });
  // Lulua to Kuba to Teke is two stretches of river.
  assert.ok(Rules.targets(state, 'lulua').move.includes('teke'));
  // Upper Kasai to Lulua is a road, so the river beyond it is out of reach.
  assert.ok(!Rules.targets(state, 'upperkasai').move.includes('kuba'));
  const events = Rules.apply(state, { type: 'move', from: 'lulua', to: 'teke', count: 2 });
  assert.deepStrictEqual(events[0].path, ['lulua', 'kuba', 'teke']);
});

test('attacking across a river is weaker, and the forecast says why', () => {
  const state = setUp('centralAfrica', 'lunda', { lulua: ['lunda', 9] });
  const crossing = Rules.modifiers(state, 'lulua', 'kalundwe');
  assert.deepStrictEqual(crossing.attack.find(m => m.label === 'River crossing'), { label: 'River crossing', value: -0.25 });
  assert.ok(!Rules.modifiers(state, 'lulua', 'kuba').attack.some(m => m.label === 'River crossing'));
});

test('the AI values the gate, to take and to keep, and sails the canal when it holds it', () => {
  // The same game read by an AI that sees no worth in Bubastis.
  const blind = loadCore(process.env.TACTICAL_FILE || GAME);
  blind.THEATRES.middleEast.rule.gateWorth = 0;

  // Two neighbouring neutrals, alike but for the canal. Each seed gives the AI other moods.
  const takes = core => {
    let chosen = 0;
    core.THEATRES.middleEast.territories.sais.supply = core.THEATRES.middleEast.territories.bubastis.supply;
    for (let seed = 1; seed <= 200; seed++) {
      const state = setUp('middleEast', 'egypt', { memphis: ['egypt', 16], sais: [null, 7], bubastis: [null, 7] });
      state.seed = seed;
      if (core.AI.nextAction(state).to === 'bubastis') chosen++;
    }
    core.THEATRES.middleEast.territories.sais.supply = 10;
    return chosen;
  };
  const seeing = takes(G), unseeing = takes(blind);
  assert.ok(seeing > unseeing + 10, `took Bubastis ${seeing} times of 200, ${unseeing} without seeing its worth`);

  // Holding it: what to build or raise changes. Its own land is never a prize, so this is the holding worth.
  let kept = 0;
  for (let seed = 1; seed <= 40; seed++) {
    const game = Rules.create('middleEast', 'egypt', seed);
    while (!game.over && game.round <= ROUND_CAP) {
      if (game.phase === 'supply' && !game.battle && game.territories.bubastis.owner === game.turn
        && JSON.stringify(AI.nextAction(game)) !== JSON.stringify(blind.AI.nextAction(game))) kept++;
      Rules.apply(game, AI.nextAction(game));
    }
  }
  assert.ok(kept > 0, 'holding the canal never changed a supply decision');
  let voyages = 0;
  for (let seed = 1; seed <= 40; seed++) {
    const game = Rules.create('middleEast', 'egypt', seed);
    while (!game.over && game.round <= ROUND_CAP) {
      const action = AI.nextAction(game);
      if (action.type === 'attack' && action.from === 'bubastis' && ['uruk', 'pasargadae'].includes(action.to)) voyages++;
      Rules.apply(game, action);
    }
  }
  assert.ok(voyages > 5, `only ${voyages} voyages in 40 games`);
});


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
