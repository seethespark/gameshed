'use strict';
/*
 * The fixed simple player that the difficulty levels are measured against. It is deliberately plain: it
 * piles new units on its biggest front-line stack, attacks only when the forecast is nearly certain, and
 * walks spare units to the front. Changing it changes every number the runner prints.
 */
const ATTACK_AT = 0.95;    // lowest odds it attacks at
const CAPITAL_AT = 0.6;    // lowest odds it goes for an enemy capital at
const PRESS_AT = 0.45;     // presses a fought first round at these odds

module.exports = function makeBot({ Rules, THEATRES }) {
  return function bot(state) {
    const me = state.turn;
    const T = state.territories;
    const places = THEATRES[state.theatre].territories;
    if (state.battle) {
      return { type: 'battle', choice: Rules.forecastBattle(state).win >= PRESS_AT ? 'press' : 'withdraw' };
    }
    const mine = Object.keys(T).filter(t => T[t].owner === me);
    // A border is a border even when a theatre's weather has shut the route for this round.
    const roads = t => (THEATRES[state.theatre].rule.open ? Rules.links(state, t) : Rules.neighbours(state, t, me));
    const foes = t => roads(t).filter(n => T[n.id].owner !== me);
    const front = mine.filter(t => foes(t).length);
    const enemyCapitals = Rules.capitals(state).filter(c => c.home !== me).map(c => c.id);

    if (state.phase === 'supply') {
      const count = Math.floor(state.factions[me].supply / Rules.unitCost(state, me));
      if (count < 1) return { type: 'endSupply' };
      const home = Rules.capitals(state).find(c => c.home === me && T[c.id].owner === me);
      const danger = home && foes(home.id).some(n => T[n.id].owner && T[n.id].units > T[home.id].units);
      const biggest = [...front].sort((a, b) => T[b].units - T[a].units)[0];
      return { type: 'deploy', to: danger ? home.id : biggest || mine[0], count };
    }

    let best = null;
    for (const from of mine) {
      const { attack, attackMax } = Rules.targets(state, from);
      for (const to of attack) {
        const win = Rules.forecast(state, from, to, attackMax).win;
        const capital = enemyCapitals.includes(to);
        const score = win * (places[to].supply + (capital ? 60 : 10));
        if (win >= (capital ? CAPITAL_AT : ATTACK_AT) && (!best || score > best.score)) {
          best = { score, action: { type: 'attack', from, to, count: attackMax } };
        }
      }
    }
    if (best) return best.action;

    // Steps from each of its own territories to the front.
    const distance = new Map(front.map(t => [t, 0]));
    const queue = [...front];
    for (let i = 0; i < queue.length; i++) {
      for (const n of roads(queue[i])) {
        if (distance.has(n.id) || T[n.id].owner !== me) continue;
        distance.set(n.id, distance.get(queue[i]) + 1);
        queue.push(n.id);
      }
    }
    for (const from of mine) {
      if (foes(from).length) continue;
      const { move, max } = Rules.targets(state, from);
      if (!max) continue;
      const to = move.filter(t => distance.has(t) && distance.get(t) < distance.get(from))
        .sort((a, b) => T[b].units - T[a].units)[0];
      if (to) return { type: 'move', from, to, count: max };
    }
    return { type: 'endTurn' };
  };
};
