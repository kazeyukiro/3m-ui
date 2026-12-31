import assert from 'node:assert/strict';
import test from 'node:test';
import { shadowrocketDeepLink, withTarget } from './subscription.ts';

test('Shadowrocket import embeds the full, explicit subscription URL exactly once', () => {
  const base = 'https://panel.example:8443/custom/sub/tok%2Fen';
  for (const suffix of ['', '?lang=zh&name=a%20b']) {
    const url = withTarget(base + suffix, 'shadowrocket');
    assert.equal(url, base + suffix + (suffix ? '&' : '?') + 'target=shadowrocket');
    const link = shadowrocketDeepLink(url);
    assert.match(link, /^shadowrocket:\/\/add\/https%3A%2F%2F[^?#]+$/);
    assert.equal(decodeURIComponent(link.slice('shadowrocket://add/'.length)), url);
  }
});

test('an empty subscription does not produce an import link', () => {
  assert.equal(shadowrocketDeepLink(withTarget('', 'shadowrocket')), '');
});
