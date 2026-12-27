import assert from 'node:assert/strict';
import test from 'node:test';
import {
  activeCss, cssStorageKey, EMPTY_CSS, fitsCssLimit, loadCss, MAX_CSS_BYTES, saveCss,
} from './customCss.ts';

const saved = { css: '.app-shell { color: teal; }', enabled: true };

test('previews override saved styles temporarily, and recovery suppresses both', () => {
  assert.equal(activeCss(saved, null, false), saved.css);
  assert.equal(activeCss({ ...saved, enabled: false }, null, false), '');
  assert.equal(activeCss(saved, 'body {}', false), 'body {}');
  assert.equal(activeCss(saved, '', false), '');
  assert.equal(activeCss(saved, 'body {}', true), '');
  assert.equal(activeCss(saved, null, true), '');
});

test('the CSS limit counts UTF-8 bytes', () => {
  const exact = 'x'.repeat(MAX_CSS_BYTES);
  assert.equal(fitsCssLimit(exact), true);
  assert.equal(fitsCssLimit(exact.slice(2) + '猫'), false);
});

test('styles can be disabled and cleared independently across users and panel paths', t => {
  const data = new Map();
  const original = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: key => data.get(key),
      setItem: (key, value) => data.set(key, value),
      removeItem: key => data.delete(key),
    },
  });
  t.after(() => {
    if (original) Object.defineProperty(globalThis, 'localStorage', original);
    else delete globalThis.localStorage;
  });

  const key = cssStorageKey('/panel', 'admin');
  assert.equal(saveCss(key, saved), true);
  assert.deepEqual(loadCss(key), saved);
  assert.deepEqual(loadCss(cssStorageKey('', 'admin')), EMPTY_CSS);
  assert.deepEqual(loadCss(cssStorageKey('/panel', 'other')), EMPTY_CSS);
  assert.equal(saveCss(key, { css: 'x'.repeat(MAX_CSS_BYTES + 1), enabled: true }), false);
  assert.deepEqual(loadCss(key), saved);
  assert.equal(saveCss(key, { ...saved, enabled: false }), true);
  assert.deepEqual(loadCss(key), { ...saved, enabled: false });
  assert.equal(saveCss(key, EMPTY_CSS), true);
  assert.equal(data.size, 0);

  data.set(key, 'invalid JSON');
  assert.deepEqual(loadCss(key), EMPTY_CSS);
  data.set(key, JSON.stringify({ css: 'body {}', enabled: 'true' }));
  assert.equal(loadCss(key).enabled, false);
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    get() { throw new Error('Storage blocked'); },
  });
  assert.deepEqual(loadCss(key), EMPTY_CSS);
  assert.equal(saveCss(key, saved), false);
});
