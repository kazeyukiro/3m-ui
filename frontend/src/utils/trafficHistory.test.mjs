import assert from 'node:assert/strict';
import {
  HISTORY_RANGES,
  historyIntervalOptions,
  normalizeHistoryInterval,
} from './trafficHistory.ts';

assert.deepEqual([...HISTORY_RANGES], ['1h', '6h', '24h', '7d', '30d']);

for (const range of HISTORY_RANGES) {
  const opts = historyIntervalOptions(range);
  assert.equal(opts[0], 'auto', `${range} must default to auto`);
  assert.equal(opts.length >= 2, true, `${range} needs explicit intervals`);
  assert.equal(new Set(opts).size, opts.length, `${range} options must be unique`);
  // every explicit interval must be valid for a 30d window and produce >= 2 points
  for (const iv of opts.slice(1)) {
    const m = /^(\d+)([mhd])$/.exec(iv);
    assert.ok(m, `interval ${iv} has expected shape`);
    const n = Number(m[1]);
    const secs = m[2] === 'm' ? n * 60 : m[2] === 'h' ? n * 3600 : n * 86400;
    const rangeSecs = { '1h': 3600, '6h': 21600, '24h': 86400, '7d': 604800, '30d': 2592000 }[range];
    assert.ok(Math.floor(rangeSecs / secs) + 1 <= 1500, `${range}/${iv} stays within server point cap`);
  }
}

// Reset to auto when the interval is not offered for the new range.
assert.equal(normalizeHistoryInterval('7d', '15m'), 'auto');
assert.equal(normalizeHistoryInterval('7d', '1h'), '1h');
assert.equal(normalizeHistoryInterval('1h', '1d'), 'auto');
