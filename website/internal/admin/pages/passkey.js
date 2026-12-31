'use strict';
// Asks the browser to make or use a passkey, and puts its answer in the form. Everything is
// checked by the server.
(() => {
  const bytes = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0));
  const text = b => btoa(String.fromCharCode(...new Uint8Array(b))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  const form = document.querySelector('form[data-passkey]');
  const trouble = form.querySelector('[role=alert]');
  const say = words => { trouble.textContent = words; trouble.hidden = !words; };
  if (!window.PublicKeyCredential) { say(form.dataset.missing); return; }

  const options = JSON.parse(form.dataset.options);
  options.challenge = bytes(options.challenge);
  if (options.user) options.user.id = bytes(options.user.id);
  for (const list of [options.excludeCredentials, options.allowCredentials]) for (const c of list || []) c.id = bytes(c.id);

  let busy = false;
  form.addEventListener('submit', async e => {
    e.preventDefault();
    if (busy) return;
    busy = true;
    say('');
    try {
      const c = await navigator.credentials[form.dataset.passkey]({ publicKey: options });
      const r = c.response, response = { clientDataJSON: text(r.clientDataJSON) };
      for (const k of ['attestationObject', 'authenticatorData', 'signature', 'userHandle']) if (r[k]) response[k] = text(r[k]);
      form.elements.answer.value = JSON.stringify({ id: c.id, rawId: text(c.rawId), type: c.type, clientExtensionResults: {}, response });
      form.submit();
    } catch {
      say(form.dataset.failed);
      busy = false;
    }
  });
})();
