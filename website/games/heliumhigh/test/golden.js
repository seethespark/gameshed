#!/usr/bin/env node
/* Proves that the solo game plays as it did before two could share a sky, to the last bit.
 * Every flyer flies ordinary skies and today's sky, and the whole state of the game after every
 * step goes into a digest. golden-solo.json holds the digests recorded from the game as it was.
 *   node test/golden.js                     compare
 *   node test/golden.js --record OLD.html   rewrite golden-solo.json from that game
 * Record again only when a change is meant to alter how the solo game plays, and say so in the
 * pull request.
 */
'use strict';
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');
const { load, random, decide, SKILLS } = require('./flybot.js');

const GOLDEN = path.join(__dirname, 'golden-solo.json');
const STEP = 1 / 60;
const LIMIT = 900 / STEP;

// Named one by one, so that moving a number from one object to another changes nothing here.
const WORLD = ['mode', 'time', 'scrollX', 'scrollSpeed', 'distance', 'score', 'bonus', 'balloonsEaten', 'mercySpawns', 'chain',
  'chainTimer', 'difficulty', 'heat', 'iceTimer', 'inHeatZone', 'deathReason', 'deathMessage', 'nextId', 'nextSpawnAt',
  'lastAltitude', 'mercyTimer', 'gullTimer', 'hawkTimer', 'dyingTimer'];
const FLYER = ['character', 'knocks', 'x', 'y', 'vx', 'vy', 'r', 'buoyancy', 'invuln', 'burpCooldown', 'burpTimer', 'eatTimer', 'angle', 'popped'];
const BALLOON = ['id', 'type', 'x', 'y', 'baseY', 'vx', 'r', 'phase', 'hue'];
const BIRD = ['id', 'type', 'state', 'x', 'y', 'vx', 'vy', 'r', 'phase', 'warnTimer', 'targetY', 'scored', 'angle', 'gap'];
const SKY = ['kind', 'state', 'timer', 'x', 'y', 'dir'];

const float = Buffer.alloc(8);
function put(hash, value) {
  if (typeof value === 'number') { float.writeDoubleLE(value); hash.update('n'); hash.update(float); }
  else hash.update(`${typeof value}:${value};`);
}
const fields = (hash, thing, names) => { for (const name of names) put(hash, thing[name]); };

function see(hash, g) {
  fields(hash, g, WORLD);
  fields(hash, g.player, FLYER);
  put(hash, g.balloons.length);
  for (const b of g.balloons) fields(hash, b, BALLOON);
  put(hash, g.birds.length);
  for (const b of g.birds) fields(hash, b, BIRD);
  if (g.sky.now) fields(hash, g.sky.now, SKY); else put(hash, null);
  put(hash, g.sky.due);
  for (const e of g.events) for (const key of Object.keys(e).sort()) put(hash, key), put(hash, e[key]);
}

function run({ CONFIG, Sim }, flyer, skill, seed, width, day, seen, restless = 0) {
  const g = Sim.create(width, random(seed), flyer, day);
  const hash = crypto.createHash('sha256');
  const step = input => {
    Sim.update(g, input, STEP);
    see(hash, g);
    for (const e of g.events) seen[e.type + (e.kind && e.type === 'hazardHit' ? `:${e.kind}` : '')] = true;
    g.events.length = 0;
  };
  for (let i = 0; i < 30; i++) step({ x: 0, y: 0 }); // the start screen
  Sim.start(g);
  const rand = random(seed ^ 0x5bf03635);
  let input = { x: 0, y: 0, burp: false }, n = 0;
  for (; n < LIMIT && g.mode !== 'over'; n++) {
    if (n % skill.every === 0 && g.mode === 'playing') input = decide(CONFIG, g, skill, rand);
    if (restless && n % restless === 0) input.burp = true;
    step(input);
    input.burp = false;
  }
  for (let i = 0; i < 60; i++) step({ x: 0, y: 0 }); // the sky left behind
  return `${n} ${g.score} ${hash.digest('hex').slice(0, 24)}`;
}

function runs(game) {
  const out = {}, seen = {};
  for (const flyer of Object.keys(game.CONFIG.CHARACTERS)) {
    for (const [name, skill] of Object.entries(SKILLS)) {
      for (const width of [1280, 720]) {
        for (const seed of [11, 12, 13, 14]) out[`${flyer} ${name} ${width} seed ${seed}`] = run(game, flyer, skill, seed, width, null, seen);
      }
    }
    for (const day of ['2027-01-01', '2027-03-14', '2027-07-09', '2027-11-30']) {
      for (const name of ['average', 'expert']) out[`${flyer} ${name} ${day}`] = run(game, flyer, SKILLS[name], 5, 1280, day, seen);
    }
    // A flyer that will not stop burping, until it has nothing left to burp.
    out[`${flyer} restless`] = run(game, flyer, SKILLS.average, 9, 1280, null, seen, 50);
  }
  return { out, seen };
}

// What the runs must have been through between them, or they prove less than they claim.
const MUST = ['eat', 'burp', 'burpFail', 'birdWarn', 'birdHit', 'birdBlasted', 'nearMiss', 'shrug', 'windWarn', 'hazardWarn',
  'charge', 'strike', 'hazardHit:cloud', 'hazardHit:kite', 'heatEnter', 'pop', 'grounded', 'gameOver'];

function main(args) {
  const record = args[0] === '--record';
  if (record && !args[1]) throw new Error('--record needs the old index.html');
  const { out, seen } = runs(load(record ? args[1] : path.join(__dirname, '..', 'index.html')));
  const missing = MUST.filter(type => !seen[type]);
  if (missing.length) { console.log(`FAIL the golden runs never saw: ${missing.join(', ')}`); return 1; }
  if (record) {
    fs.writeFileSync(GOLDEN, `${JSON.stringify(out, null, 1)}\n`);
    console.log(`recorded ${Object.keys(out).length} runs in ${GOLDEN}`);
    return 0;
  }
  const golden = JSON.parse(fs.readFileSync(GOLDEN, 'utf8'));
  const differ = Object.keys({ ...golden, ...out }).filter(key => golden[key] !== out[key]);
  for (const key of differ.slice(0, 10)) console.log(`FAIL ${key}: ${golden[key]} became ${out[key]}`);
  console.log(differ.length ? `${differ.length} golden runs differ` : `ok   the solo game plays as before (${Object.keys(out).length} golden runs)`);
  return differ.length ? 1 : 0;
}

process.exitCode = main(process.argv.slice(2));
