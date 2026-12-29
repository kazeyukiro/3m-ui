import assert from 'node:assert/strict';
import test from 'node:test';
import {
  emptyRule, insertRules, parseRuleLine, parseRulesText,
  serializeRule, serializeRules, serverRoutingChanges, validateRules,
} from './routingRules.ts';

test('comma-payload rule types round-trip as raw lines (never mangled)', () => {
  const lines = [
    'AND,((DOMAIN,baidu.com),(NETWORK,UDP)),DIRECT',
    'OR,((NETWORK,UDP),(DOMAIN,baidu.com)),REJECT',
    'NOT,((DOMAIN,baidu.com)),PROXY',
    'SUB-RULE,(NETWORK,tcp),sub-rule',
    'DOMAIN-REGEX,^abc.*com,PROXY',
    'PROCESS-NAME-REGEX,(?i)Telegram,PROXY',
    'PROCESS-PATH-REGEX,.*bin/wget,PROXY',
  ];
  for (const line of lines) {
    const row = parseRuleLine(line);
    assert.equal(row.raw, line, `${line} must be kept raw`);
    assert.equal(serializeRule(row), line, `${line} must round-trip unchanged`);
  }
});

test('no-resolve round-trips on every param rule type', () => {
  for (const type of ['IP-CIDR', 'IP-CIDR6', 'SRC-IP-CIDR', 'IP-SUFFIX', 'SRC-IP-SUFFIX', 'GEOIP', 'SRC-GEOIP', 'IP-ASN', 'SRC-IP-ASN', 'RULE-SET']) {
    const payload = type.startsWith('IP-') || type === 'RULE-SET' ? 'x' : 'CN';
    const line = type === 'RULE-SET' ? 'RULE-SET,gfw,PROXY,no-resolve' : `${type},${payload},DIRECT,no-resolve`;
    const row = parseRuleLine(line);
    assert.equal(row.noResolve, true, `${line} must set noResolve`);
    assert.equal(serializeRule(row), line, `${line} must round-trip`);
  }
});

test('src param round-trips (mihomo treats src as implying no-resolve)', () => {
  const line = 'IP-CIDR,10.0.0.0/8,DIRECT,src';
  const row = parseRuleLine(line);
  assert.equal(row.param, 'src');
  assert.equal(row.noResolve, false);
  assert.equal(serializeRule(row), line);
});

test('structured rules still round-trip', () => {
  const lines = [
    'DOMAIN-SUFFIX,example.com,PROXY',
    'GEOIP,CN,DIRECT,no-resolve',
    'MATCH,PROXY',
    'DST-PORT,80/443,DIRECT',
    'IN-TYPE,SOCKS/HTTP,PROXY',
    'NETWORK,UDP,DIRECT',
  ];
  for (const line of lines) {
    assert.equal(serializeRule(parseRuleLine(line)), line, `${line} must round-trip`);
  }
});

test('parseRulesText/serializeRules preserve an imported batch', () => {
  const text = [
    '# comment',
    '',
    'DOMAIN-SUFFIX,example.com,PROXY',
    'AND,((DOMAIN,a.com),(NETWORK,UDP)),DIRECT',
    'GEOIP,CN,DIRECT,no-resolve',
  ].join('\n');
  const rows = parseRulesText(text);
  assert.equal(rows.length, 3);
  assert.deepEqual([...serializeRules(rows)], [
    'DOMAIN-SUFFIX,example.com,PROXY',
    'AND,((DOMAIN,a.com),(NETWORK,UDP)),DIRECT',
    'GEOIP,CN,DIRECT,no-resolve',
  ]);
});

test('new rules and imports precede a single catch-all, including on first use', () => {
  const base = parseRulesText('MATCH,DIRECT');
  const manual = emptyRule({ payload: 'example.org' });
  const rows = insertRules(base, [manual]);
  assert.deepEqual([...serializeRules(rows)], ['DOMAIN-SUFFIX,example.org,DIRECT', 'MATCH,DIRECT']);
  assert.deepEqual([...serializeRules(insertRules(base, parseRulesText('DOMAIN,x.com,REJECT')))],
    ['DOMAIN,x.com,REJECT', 'MATCH,DIRECT']);
  for (const invalid of [[...base, manual], insertRules(base, parseRulesText('MATCH,PROXY'))]) {
    assert.ok(validateRules(invalid).some(issue => issue.key === 'routing.matchLast' && !issue.recommended));
  }
});

test('an empty advanced rule remains raw until the editor gets a valid replacement', () => {
  const row = parseRuleLine('AND,((DOMAIN,x.com),(NETWORK,TCP)),DIRECT');
  row.raw = '';
  assert.equal(serializeRule(row), '');
  assert.ok(validateRules([row]).some(issue => !issue.recommended));
  row.raw = 'AND,((DOMAIN,x.com),(NETWORK,TCP)),REJECT';
  assert.equal(serializeRule(row), row.raw);
});

test('server edits send just the changed fields, including explicit false and empty lists', () => {
  const provider = { name: 'sample', type: 'file', behavior: 'domain' };
  const base = { rules: ['MATCH,DIRECT'], warpGlobal: true, warpDomains: [], ruleProviders: [provider] };
  const rows = parseRulesText('MATCH,DIRECT');
  assert.deepEqual(serverRoutingChanges(base, rows, '', true, [provider]), {});
  assert.deepEqual(serverRoutingChanges(base, rows, '', false, []), { warpGlobal: false, ruleProviders: [] });
  const domains = parseRulesText('DOMAIN-SUFFIX,example.com,WARP\nMATCH,DIRECT');
  assert.deepEqual(serverRoutingChanges(base, domains, 'example.com', true, [provider]), { warpDomains: ['example.com'] });
  const fullRule = 'DOMAIN-SUFFIX,example.com,WARP';
  const withDomains = { ...base, warpDomains: [fullRule], rules: [fullRule, ...base.rules] };
  assert.deepEqual(serverRoutingChanges(withDomains, domains, fullRule, false, [provider]), { warpGlobal: false });
  assert.deepEqual(serverRoutingChanges(withDomains, domains, fullRule + '\na.example,b.example', true, [provider]),
    { warpDomains: [fullRule, 'a.example', 'b.example'] });
  const next = insertRules(rows, [parseRuleLine('DOMAIN,x.com,REJECT')]);
  assert.deepEqual(serverRoutingChanges(base, next, '', true, [provider]),
    { rules: ['DOMAIN,x.com,REJECT', 'MATCH,DIRECT'] });
});
