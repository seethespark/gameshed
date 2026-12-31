'use strict';
/* A fingerprint of whole games, move by move, for checking that the middle level still plays as it did. */
const crypto = require('crypto');
const makeBot = require('./bot');

const GAMES = 20;      // for each nation and each kind of player
const ROUND_CAP = 60;
const PLAYERS = Object.entries({
  europe: ['britain', 'germany', 'france'],
  middleEast: ['egypt', 'babylon', 'persia'],
  centralAfrica: ['kongo', 'luba', 'lunda']
}).flatMap(([theatre, players]) => players.map(player => [theatre, player]));

module.exports = function fingerprints(G, level) {
  const { Rules, AI } = G;
  const bot = makeBot(G);
  const out = {};
  for (const [theatre, player] of PLAYERS) {
    // Europe came first, so its games are named by nation alone.
    const name = theatre === 'europe' ? player : `${theatre} ${player}`;
    for (const kind of ['ai', 'bot']) {
      for (let seed = 1; seed <= GAMES; seed++) {
        const state = Rules.create(theatre, player, seed * 7919, level);
        const hash = crypto.createHash('sha256');
        while (!state.over && state.round <= ROUND_CAP) {
          const action = kind === 'bot' && state.turn === player ? bot(state) : AI.nextAction(state);
          hash.update(JSON.stringify([action.type, action.from, action.to, action.count, action.choice]));
          Rules.apply(state, action);
          hash.update(String(state.seed));
        }
        out[`${name} ${kind} ${seed}`] = `${state.winner} ${state.round} ${hash.digest('hex').slice(0, 16)}`;
      }
    }
  }
  return out;
};
