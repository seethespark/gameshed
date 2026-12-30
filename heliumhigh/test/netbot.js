#!/usr/bin/env node
/* Two bots play each other over the pretend network (internal/multiplayer/lib/pretend.js), each
 * through its own copy of the game's Duet, seeing only what a player would see.
 *   node test/netbot.js            all checks
 *   node test/netbot.js --quick    all checks, fewer rounds
 */
'use strict';
const path = require('path');
const { load, random, SKILLS } = require('./flybot.js');
const { steer, CONTEST } = require('./duelbot.js');

const pretend = require(process.env.PRETEND || '../../internal/multiplayer/lib/pretend.js');
const game = load(path.join(__dirname, '..', 'index.html'));
const STEP_MS = 1000 / 60;

async function table({ seed = 1, delay = [35, 45], lose = 0.01, flyers = ['puffer', 'puffer'] } = {}) {
  const net = pretend({ players: 2, seed, delay, lose, checkState: true });
  const events = [[], []];
  const duets = [0, 1].map(i => game.Duet.create({
    shed: net.player(i).shed, flyer: flyers[i], rng: random(seed * 7 + i), onEvent: e => events[i].push(e)
  }));
  const opened = duets.map(d => d.open());
  await net.open();
  await Promise.all(opened);
  const t = { net, duets, events, inputs: [{ x: 0, y: 0 }, { x: 0, y: 0 }], hidden: [false, false], steps: 0 };
  const rand = [random(seed ^ 0x5bf03635), random(seed ^ 0x2545f491)];
  // One step for both browsers and the network between them.
  t.step = (bots = ['average', 'average']) => {
    for (const i of [0, 1]) {
      const d = duets[i], s = d.status(), g = process.env.ORACLE ? duets[0].view() : d.view(), skill = bots && SKILLS[bots[i]];
      if (skill && g && g.mode === 'playing' && t.steps % skill.every === 0 && !g.players[s.seat].popped && !g.players[s.seat].out) {
        t.inputs[i] = steer(game.CONFIG, g, s.seat, skill, CONTEST[bots[i]], rand[i]);
      }
      if (t.inputs[i].burp) (t.asked ||= [0, 0])[i]++;
      if (!t.hidden[i]) d.step(t.inputs[i]);
      t.inputs[i].burp = false;
    }
    net.tick(STEP_MS);
    t.steps++;
  };
  t.run = (seconds, bots) => { for (let i = 0; i < seconds * 60; i++) t.step(bots); };
  t.until = (ok, seconds = 60, bots) => {
    for (let i = 0; i < seconds * 60; i++) {
      if (ok()) return true;
      t.step(bots);
    }
    return ok();
  };
  return t;
}

// Play `rounds` rounds, taking both seats' results from what the host decided.
async function contest(rounds, options, bots) {
  const t = await table(options);
  const out = { wins: [0, 0], draws: 0, played: 0, seconds: [], shoves: [0, 0] };
  let counted = 0, began = 0;
  const host = () => t.duets[0].status().hosting ? 0 : 1;
  const results = () => t.duets[host()].status();
  let lastRound = -1, startStep = 0;
  for (let i = 0; out.played < rounds && i < rounds * 60 * 400; i++) {
    const s = results();
    const g = t.duets[host()].view();
    if (s.phase === 'play' && lastRound !== s.round + 10 * out.played) { lastRound = s.round + 10 * out.played; startStep = t.steps; }
    t.step(bots);
    const now = results();
    if (s.phase === 'play' && now.phase !== 'play') {
      out.played++;
      out.seconds.push(g.wonAt ?? g.time);
      if (now.lastWinner < 0) out.draws++;
      else out.wins[now.lastWinner]++;
    }
    if (now.phase === 'done') for (const d of t.duets) d.again();
  }
  for (const i of [0, 1]) out.shoves[i] = t.events[i].filter(e => e.type === 'shoved' && e.seat !== i).length;
  out.net = t.net;
  return out;
}

module.exports = { table, contest, game };

async function main(args) {
  const rounds = Number(args.find(a => /^\d+$/.test(a))) || (args.includes('--quick') ? 20 : 100);
  const bot = args.find(a => CONTEST[a]) || 'average';
  const r = await contest(rounds, { seed: 3 }, [bot, bot]);
  const median = [...r.seconds].sort((a, b) => a - b)[r.seconds.length >> 1];
  console.log(`${bot}: ${r.played} rounds, host ${r.wins[0]}, guest ${r.wins[1]}, draws ${r.draws}, median ${median?.toFixed(0)} s, shoves ${r.shoves}, largest`, r.net.largest);
  return 0;
}

if (require.main === module) main(process.argv.slice(2)).then(code => { process.exitCode = code; });
