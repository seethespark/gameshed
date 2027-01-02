'use strict';
const { test } = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const path = require('path');
const { plan, decide, world } = require('./ci-plan.js');

const w = world();
const every = Object.keys(w.specs).sort().join(',');
const of = (...files) => plan(files, w);
const quiet = { go: false, database: false, balance: false, games: [], specs: '', shares: [] };
const full = p => p.go && p.database && p.games.join(' ').split(' ').length === w.targets.length && p.specs === every;

test('words alone run nothing but lint', () => {
  assert.deepEqual(of('README.md', 'specs/friends.md', 'website/games/shedgolf/SPEC.md', 'backlog.md', '.projectmagic.yml'), quiet);
});

test('a game runs its own tests, and the browser tests that visit it', () => {
  const p = of('website/games/shedgolf/index.html');
  assert.deepEqual(p.games, ['test-shedgolf']);
  assert.ok(p.go && !p.database && !p.balance);
  for (const s of ['shed', 'shedgolf-together', 'friends']) assert.ok(p.specs.split(',').includes(s), s);
  for (const s of ['tacticalcommand-together', 'duckface-together', 'heliumhigh']) assert.ok(!p.specs.split(',').includes(s), s);
  assert.ok(of('website/games/heliumhigh/index.html').balance);
  assert.deepEqual(of('website/games/duckface/test/run.js'), { ...quiet, games: ['test-duckface'] });
});

test('the server runs Go, the database and every browser test, and no game', () => {
  const p = of('website/internal/members/members.go');
  assert.ok(p.go && p.database && p.specs === every && p.games.length === 0 && p.shares.length > 1);
  assert.deepEqual(of('website/internal/members/members_test.go'), { ...quiet, go: true, database: true });
});

test('what every game shares, and anything unknown, runs everything', () => {
  for (const f of ['website/internal/multiplayer/lib/multiplayer.js', 'Makefile', '.github/workflows/ci.yml', 'scripts/ci-plan.js', 'website/games/newgame/index.html', 'something/new.txt']) {
    assert.ok(full(of(f)), f);
    assert.ok(full(of('README.md', f)), `${f}, after another`);
  }
  const p = plan(null, w);
  assert.ok(full(p) && p.balance);
});

test('no game test is missed, here or in the Makefile', () => {
  const make = fs.readFileSync(path.join(__dirname, '..', 'Makefile'), 'utf8');
  for (const game of fs.readdirSync(path.join(__dirname, '..', 'website/games'))) assert.ok(w.targets.includes(`test-${game}`), `${game} has no tests in GAME_TESTS`);
  for (const t of w.targets) assert.match(make, new RegExp(`^${t}:`, 'm'));
});

// A pretend history: HEAD with its parents, the tree of each, and what changed.
const look = ({ parents, trees = {}, files = [], passed = [], age = 0 }) => ({
  passed: sha => passed.includes(sha),
  git: (...a) => {
    const said = a.join(' ');
    if (a[0] === 'rev-list') return ['head', ...parents].join(' ');
    if (a[0] === 'rev-parse') return trees[a[1].replace('^{tree}', '')] ?? a[1];
    if (a[0] === 'diff') return files.join('\n');
    if (a[0] === 'log') return String(1_000_000 - age * 3600);
    throw new Error(said);
  },
});
const at = { now: 1_000_000_000 };
const same = { HEAD: 't', branch: 't' };

test('code that has passed is not tested again, and only then', () => {
  const merged = { parents: ['main', 'branch'], trees: same, files: ['Makefile'] };
  for (const event of ['push', 'pull_request']) {
    const d = decide({ ...at, event }, look({ ...merged, passed: ['branch'] }), w);
    assert.ok(!d.lint && !d.go && !d.specs, event);
    assert.ok(full(decide({ ...at, event }, look(merged), w)), 'it never passed');
    assert.ok(full(decide({ ...at, event }, look({ ...merged, trees: { HEAD: 't', branch: 'other' }, passed: ['branch'] }), w)), 'main had moved on');
  }
});

test('a push straight to main is compared with what was there', () => {
  const one = look({ parents: ['main'], files: ['README.md'] });
  assert.ok(!decide({ ...at, event: 'push', before: 'main' }, one, w).go);
  assert.ok(full(decide({ ...at, event: 'push', before: 'earlier' }, one, w)), 'two commits at once');
});

test('the nightly run is everything, if main has changed', () => {
  assert.ok(full(decide({ ...at, event: 'schedule' }, look({ parents: [], age: 20 }), w)));
  const d = decide({ ...at, event: 'schedule' }, look({ parents: [], age: 30 }), w);
  assert.ok(!d.lint && !d.go && !d.specs);
  assert.ok(full(decide({ ...at, event: 'workflow_dispatch' }, look({ parents: [] }), w)));
});
