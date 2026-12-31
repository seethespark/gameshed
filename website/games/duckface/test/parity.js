"use strict";
/* node test/parity.js [model.pt.q.pt] : JS against training/raster.c, then JS network against PyTorch. */
const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync } = require('child_process');
const Judge = require('../judge.js');
const DUCKS = require('./ducks.js');
const { heap, rng, perturb } = require('./util.js');

const r = rng(7);
const layouts = [];
const hand = Object.values(DUCKS);
for (let i = 0; i < 60; i++) layouts.push(heap(i, r));
for (let i = 0; i < 40; i++) layouts.push(perturb(hand[i % hand.length], r, 1));
const data = layouts.map(l => {
  const pic = Judge.rasterise(l);
  return { layout: l, picture: Array.from(pic), probs: Judge.run(pic) };
});
const file = path.join(os.tmpdir(), 'duckface-parity.json');
fs.writeFileSync(file, JSON.stringify(data));
const args = [path.join(__dirname, '..', 'training', 'parity.py'), file];
if (process.argv[2]) args.push(path.resolve(process.argv[2]));
process.stdout.write(execFileSync('python3', args));
fs.unlinkSync(file);
