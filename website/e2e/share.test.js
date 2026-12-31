'use strict';
const { test } = require('node:test');
const assert = require('node:assert');
const { shares, projects } = require('./share.js');

const files = ['a', 'b', 'c', 'new'], seconds = { 'a desktop': 90, 'a phone': 1, 'b desktop': 50, 'b phone': 50, 'c desktop': 5, 'c phone': 5 };

test('everything is run once, a file nobody has timed included', () => {
  for (const n of [1, 3, 8, 20]) {
    const all = shares(files, seconds, n).flatMap(p => p.work.map(w => `${w.file} ${w.project}`)).sort();
    assert.deepEqual(all, files.flatMap(f => projects.map(p => `${f} ${p}`)).sort());
  }
});

test('the shares are even', () => {
  const s = shares(files, seconds, 3).map(p => p.seconds);
  assert.ok(Math.max(...s) <= 100, s.join());
});

test('every machine deals the same way', () => {
  assert.deepEqual(shares(files, seconds, 3), shares([...files].reverse(), seconds, 3));
});
