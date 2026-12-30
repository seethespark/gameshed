'use strict';
// A tiny game for the tests. Its whole state is a running hash and a count of each seat's actions, so
// any action missed, repeated or out of order shows.
function game(shed, options = {}) {
  const g = { hash: 0, counts: [0, 0, 0, 0, 0, 0, 0, 0], loads: 0, casts: [], hosts: [], connected: [], players: [], over: null };
  const state = () => {
    const w = shed.pack.writer().u32(g.hash);
    for (const n of g.counts) w.varint(n);
    return w.done();
  };
  g.handlers = {
    seats: options.seats ?? [2, 3],
    build: options.build ?? 'test-1',
    load(bytes) {
      g.loads++;
      g.hash = 0;
      g.counts.fill(0);
      if (!bytes) return;
      const r = shed.pack.reader(bytes);
      g.hash = r.u32();
      for (let i = 0; i < 8; i++) g.counts[i] = r.varint();
      r.done();
    },
    action(seat, bytes) {
      g.counts[seat]++;
      g.hash = shed.checksum(shed.pack.writer().u32(g.hash).u8(seat).text(String(bytes)).done());
    },
    cast(seat, bytes) { g.casts.push([seat, ...bytes]); },
    snapshot: state,
    players(list) { g.players = list; },
    host(isHost) { g.hosts.push(isHost); },
    connected(yes) { g.connected.push(yes); },
    over(reason) { g.over = reason; },
  };
  if (options.checksum !== false) g.handlers.checksum = () => shed.checksum(state());
  g.state = () => g.hash + ':' + g.counts.join(',');
  return g;
}
module.exports = game;
