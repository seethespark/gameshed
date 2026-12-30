'use strict';
/* Loads the game's logic (data, rules and AI) out of an index.html, so that the tests run exactly what people play. */
const fs = require('fs');

module.exports = function loadCore(file) {
  const src = fs.readFileSync(file, 'utf8');
  let start = src.indexOf('/*@@CORE-START*/');
  let end = src.indexOf('/*@@CORE-END*/');
  // A build from before the markers, which `--record` may be pointed at: everything up to the map.
  const legacy = start < 0;
  if (legacy) {
    start = src.indexOf('const CONFIG');
    end = src.lastIndexOf('/* ====', src.indexOf('   MAP:'));
  }
  if (start < 0 || end < 0) throw new Error(`cannot find the game logic in ${file}`);
  const G = new Function(`${src.slice(start, end)}
    return { CONFIG, THEATRES, Rules, AI, LEVELS: typeof LEVELS === 'object' ? LEVELS : null };`)();
  if (legacy) {
    // That build asked a unit's price by nation alone.
    const unitCost = G.Rules.unitCost;
    G.Rules.unitCost = (a, b) => unitCost(b === undefined ? a : b);
  }
  return G;
};
