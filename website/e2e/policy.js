'use strict';
// Anything a browser refuses because of a page's content security policy, in the specs that play
// against a real server while collecting is on. A page that works as it should is refused nothing.
const refused = [];

// watch notes the refusals in every page of a browser context.
function watch(context) {
  context.on('console', m => { if (/Content Security Policy/i.test(m.text())) refused.push(`${m.page()?.url()}: ${m.text()}`); });
  return context;
}

// noRefusals fails a test in which a watched page was refused anything. Call it inside a describe.
function noRefusals(test, expect) {
  test.beforeEach(() => { refused.length = 0; });
  test.afterEach(() => { expect(refused).toEqual([]); });
}

module.exports = { watch, noRefusals, refused };
