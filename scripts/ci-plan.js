#!/usr/bin/env node
'use strict';
// Decides what CI runs for a change (.github/workflows/ci.yml), so that it uses no more minutes than it must:
//
//   - only the tests that what changed can affect. A path not known here runs everything;
//   - nothing, if this exact code has passed already, as after merging an up-to-date pull request;
//   - everything once a night, if main has changed since the night before, for whatever this gets wrong.
//
//   node scripts/ci-plan.js website/games/shedgolf/index.html    say what a change to these files would run
//   node scripts/ci-plan.js                                      in CI: look at the event, and write the outputs
const { execFileSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const root = path.join(__dirname, '..');
const MACHINE = 95; // seconds of tests for one machine: more machines are quicker, and cost a minute each to start
const MOST = 8;
// How long each game's tests take, to share them out. A new game counts as 60.
const GAME_SECONDS = { 'test-heliumhigh': 90, 'test-tacticalcommand': 71, 'test-duckface': 73, 'test-shedgolf': 46, 'test-mothtoaflame': 20, 'test-together': 25 };

// world is what the plan needs to know of the repo: the games' test targets, and the text of each browser test.
function world() {
  const tests = path.join(root, 'website/e2e/tests');
  return {
    targets: /^GAME_TESTS := (.*)$/m.exec(fs.readFileSync(path.join(root, 'Makefile'), 'utf8'))[1].trim().split(/\s+/),
    specs: Object.fromEntries(fs.readdirSync(tests).filter(f => f.endsWith('.spec.js'))
      .map(f => [f.slice(0, -'.spec.js'.length), fs.readFileSync(path.join(tests, f), 'utf8')])),
    seconds: JSON.parse(fs.readFileSync(path.join(root, 'website/e2e/seconds.json'), 'utf8')),
  };
}

// plan says what to run for the files changed, or for everything if files is null.
function plan(files, { targets, specs, seconds }) {
  const want = { go: false, database: false, balance: false, games: new Set(), browsers: new Set() };
  const all = Object.keys(specs);
  const everything = () => {
    want.go = want.database = true;
    targets.forEach(t => want.games.add(t));
    all.forEach(s => want.browsers.add(s));
  };
  const browsers = test => all.filter(s => test(s, specs[s])).forEach(s => want.browsers.add(s));

  // The first that matches decides.
  const rules = [
    [/\.md$|^\.projectmagic\.yml$|^\.gitignore$|^\.github\/workflows\/deploy\.yml$/, () => {}], // lint is enough
    [/^website\/games\/([^/]+)\/(.*)$/, (_, game, file) => {
      if (!targets.includes(`test-${game}`)) return everything();
      want.games.add(`test-${game}`);
      want.balance ||= game === 'heliumhigh';
      if (file.startsWith('test/')) return;
      want.go = true; // it is built into the server, which has rules about what it may hold
      browsers((name, text) => name === 'shed' || text.includes(game));
    }],
    [/^website\/internal\/multiplayer\/test\//, () => want.games.add('test-together')],
    [/^website\/internal\/multiplayer\/lib\//, everything],
    [/^website\/e2e\/tests\/(.+)\.spec\.js$/, (_, spec) => { if (specs[spec] !== undefined) want.browsers.add(spec); }],
    [/^website\/e2e\/(share(\.test)?\.js|seconds\.json)$/, () => want.games.add('test-together')],
    [/^website\/e2e\//, () => browsers(() => true)],
    [/^website\/(vercel\.json|\.vercelignore)$/, () => { want.go = true; }],
    [/^website\/(.*_test\.go|cmd\/.*)$/, () => { want.go = want.database = true; }],
    [/^website\//, () => { want.go = want.database = true; browsers(() => true); }],
    [/^multiplayer\/(deploy\/|.*_test\.go$)/, () => { want.go = true; }],
    [/^multiplayer\//, () => { want.go = true; browsers((name, text) => text.includes("'../friends'") || /-together$|^multiplayer-real$/.test(name)); }],
    [/^scripts\/ci-plan/, everything],
    [/^scripts\//, () => { want.go = true; }],
    [/./, everything], // the Makefile, the workflow, and anything nobody has thought of
  ];
  if (!files) {
    everything();
    want.balance = true;
  } else {
    for (const f of files) {
      const [pattern, act] = rules.find(([p]) => p.test(f));
      act(...pattern.exec(f));
    }
  }

  const games = targets.filter(t => want.games.has(t));
  const total = all.filter(s => want.browsers.has(s)).reduce((sum, s) => sum + (seconds[`${s} desktop`] ?? 30) + (seconds[`${s} phone`] ?? 30), 0);
  const machines = Math.min(MOST, Math.ceil(total / MACHINE));
  return {
    go: want.go,
    database: want.database,
    balance: want.balance,
    games: pile(games),
    specs: all.filter(s => want.browsers.has(s)).sort().join(','),
    shares: Array.from({ length: machines }, (_, i) => `${i + 1}/${machines}`),
  };
}

// pile deals the games' tests onto machines, the longest first. Two run at a time on each.
function pile(targets) {
  const cost = t => GAME_SECONDS[t] ?? 60;
  const count = Math.ceil(targets.reduce((n, t) => n + cost(t), 0) / (MACHINE * 1.5));
  const piles = Array.from({ length: count }, () => ({ cost: 0, targets: [] }));
  for (const t of [...targets].sort((a, b) => cost(b) - cost(a))) {
    const least = piles.reduce((a, b) => (b.cost < a.cost ? b : a));
    least.targets.push(t);
    least.cost += cost(t);
  }
  return piles.map(p => p.targets.join(' '));
}

const NOTHING = { go: false, database: false, balance: false, games: [], specs: '', shares: [] };

// decide is what CI does. git and passed are how it looks, so that a test can pretend.
function decide({ event, before, now }, { git, passed }, w) {
  if (event === 'workflow_dispatch') return { why: 'asked for by hand: everything', lint: true, ...plan(null, w) };
  if (event === 'schedule') {
    const age = now - Number(git('log', '-1', '--format=%ct')) * 1000;
    return age < 25 * 3600_000 ? { why: 'nightly: everything', lint: true, ...plan(null, w) } : { why: 'nightly: main has not changed', lint: false, ...NOTHING };
  }
  const [, first, second] = git('rev-list', '--parents', '-n', '1', 'HEAD').split(' ');
  if (second) {
    // The code here is exactly what was on the branch, so if it passed there it passes here.
    if (git('rev-parse', 'HEAD^{tree}') === git('rev-parse', `${second}^{tree}`) && passed(second)) {
      return { why: `this exact code passed as ${second.slice(0, 7)}`, lint: false, ...NOTHING };
    }
  } else if (!first || (event === 'push' && first !== before)) {
    return { why: 'several commits pushed at once: everything', lint: true, ...plan(null, w) };
  }
  const files = git('diff', '--name-only', '--no-renames', first, 'HEAD').split('\n').filter(Boolean);
  return { why: `${files.length} files changed`, lint: true, ...plan(files, w) };
}

function main() {
  if (process.argv.length > 2) {
    console.log(plan(process.argv.slice(2), world()));
    return;
  }
  const run = (cmd, ...args) => execFileSync(cmd, args, { cwd: root, encoding: 'utf8' }).trim();
  const look = {
    git: (...args) => run('git', ...args),
    passed: sha => {
      try {
        return Number(run('gh', 'api', `repos/${process.env.GITHUB_REPOSITORY}/actions/workflows/ci.yml/runs?head_sha=${sha}&status=success&per_page=50`, '--jq',
          '[.workflow_runs[] | select(.event != "schedule")] | length')) > 0; // a nightly run may have passed by doing nothing
      } catch { return false; } // can't tell, so test it
    },
  };
  const d = decide({ event: process.env.GITHUB_EVENT_NAME, before: process.env.BEFORE, now: Date.now() }, look, world());
  console.log(d);
  const text = v => (typeof v === 'string' ? v : JSON.stringify(v));
  fs.appendFileSync(process.env.GITHUB_OUTPUT, Object.entries(d).map(([k, v]) => `${k}=${text(v)}\n`).join(''));
  const ran = [d.lint && 'lint', d.go && 'Go', d.database && 'database', ...d.games, d.balance && 'balance', d.specs && `browsers: ${d.specs}`].filter(Boolean);
  fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY, `**${d.why}.** Runs: ${ran.join(', ') || 'nothing'}\n`);
}

module.exports = { plan, decide, world };
if (require.main === module) main();
