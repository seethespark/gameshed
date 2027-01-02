#!/usr/bin/env node
'use strict';
// Runs one share of the browser tests, so that several machines can take one each:
//
//   node share.js 3/8          the third of eight
//   node share.js 3/8 --list   only say what is in it
//   node share.js 1/2 --only shed,friends   share out only these files
//
// Every file in tests/ is in exactly one share for each project, whether or not seconds.json knows it, so a
// new one can't be missed. seconds.json only evens the shares out; it needn't be exact.
const { spawnSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const UNKNOWN = 30; // seconds, for a file nobody has timed
const projects = ['desktop', 'phone'];

// shares deals the work into `count` piles: the longest first, each onto the smallest pile so far.
function shares(files, seconds, count) {
  const work = files.flatMap(file => projects.map(project => ({ file, project, seconds: seconds[`${file} ${project}`] ?? UNKNOWN })));
  work.sort((a, b) => b.seconds - a.seconds || (a.file + a.project < b.file + b.project ? -1 : 1));
  const piles = Array.from({ length: count }, () => ({ seconds: 0, work: [] }));
  for (const w of work) {
    const pile = piles.reduce((least, p) => (p.seconds < least.seconds ? p : least));
    pile.work.push(w);
    pile.seconds += w.seconds;
  }
  return piles;
}

function main(which, list, only) {
  const [, i, n] = /^([1-9]\d*)\/([1-9]\d*)$/.exec(which || '')?.map(Number) || [];
  if (!i || i > n) {
    console.error('usage: node share.js 3/8 [--list]');
    return 2;
  }
  const files = fs.readdirSync(path.join(__dirname, 'tests')).filter(f => f.endsWith('.spec.js')).map(f => f.slice(0, -'.spec.js'.length)).filter(f => !only || only.includes(f)).sort();
  const missing = (only || []).filter(f => !files.includes(f));
  if (missing.length) {
    console.error(`no such test: ${missing.join(', ')}`);
    return 2;
  }
  const mine = shares(files, JSON.parse(fs.readFileSync(path.join(__dirname, 'seconds.json'), 'utf8')), n)[i - 1];
  console.log(`Share ${which}, about ${mine.seconds} s: ${mine.work.map(w => `${w.file} (${w.project})`).join(', ') || 'nothing'}`);
  if (list) return 0;
  let failed = 0;
  for (const project of projects) {
    const names = mine.work.filter(w => w.project === project).map(w => `/${w.file}\\.spec\\.js$`);
    if (!names.length) continue;
    const { status } = spawnSync('npx', ['playwright', 'test', '--reporter=list', `--project=${project}`, ...names], { cwd: __dirname, stdio: 'inherit' });
    failed ||= status ?? 1;
  }
  return failed;
}

module.exports = { shares, projects, UNKNOWN };
if (require.main === module) {
  const at = process.argv.indexOf('--only');
  process.exitCode = main(process.argv[2], process.argv.includes('--list'), at > 0 ? process.argv[at + 1].split(',') : null);
}
