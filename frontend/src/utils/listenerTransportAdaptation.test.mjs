import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';
import ts from 'typescript';

// Run the real configToFormValues / formValuesToConfig / transport helpers from
// ListenerConfigFields.tsx without mounting React. Guards the transport-tab
// adaptation rules so the UI selector, saved JSON and exported configs cannot drift.
const source = ts.createSourceFile(
  'ListenerConfigFields.tsx',
  fs.readFileSync(new URL('../components/ListenerConfigFields.tsx', import.meta.url), 'utf8'),
  ts.ScriptTarget.Latest,
  true,
  ts.ScriptKind.TSX,
);

const pieces = [];
ts.forEachChild(source, (node) => {
  const isPlainFunction =
    ts.isFunctionDeclaration(node) &&
    !node.name?.getText(source).match(/^[A-Z]/) &&
    !node.getText(source).includes('</') &&
    !node.getText(source).includes('/>');
  const isDataStatement =
    ts.isVariableStatement(node) &&
    (node.getText(source).includes('new Set(') || /^const [A-Z_]+ = \[/.test(node.getText(source)));
  if (!isPlainFunction && !isDataStatement) return;
  pieces.push(node.getText(source).replace(/^export\s+/, ''));
});

const javascript = ts.transpileModule(
  `${pieces.join('\n')}\nglobalThis.api = { configToFormValues, formValuesToConfig, listenerTransportOptions, resolveTransportLayer };`,
  { compilerOptions: { target: ts.ScriptTarget.ES2022 } },
).outputText;

const sandbox = { tStatic: (k) => k };
vm.createContext(sandbox);
vm.runInContext(javascript, sandbox);
const { configToFormValues, formValuesToConfig, listenerTransportOptions } = sandbox.api;

test('transport radio options match verified Mihomo listener structs', () => {
  assert.deepEqual([...listenerTransportOptions('vless')], ['raw', 'ws', 'grpc', 'xhttp']);
  assert.deepEqual([...listenerTransportOptions('vmess')], ['raw', 'ws', 'grpc', 'mkcp', 'mekya']);
  assert.deepEqual([...listenerTransportOptions('trojan')], ['raw', 'ws', 'grpc']);
  assert.deepEqual([...listenerTransportOptions('hysteria2')], []);
  assert.deepEqual([...listenerTransportOptions('naive')], []);
});

test('configToFormValues recognises WS without ws-headers as ws (not raw)', () => {
  const v = configToFormValues(JSON.stringify({ 'ws-path': '/ws' }));
  assert.equal(v.transport_layer, 'ws');
  assert.equal(v['ws-path'], '/ws');
});

test('configToFormValues recognises grpc, xhttp, mkcp and mekya layers', () => {
  assert.equal(configToFormValues(JSON.stringify({ 'grpc-service-name': 'svc' })).transport_layer, 'grpc');
  assert.equal(configToFormValues(JSON.stringify({ 'xhttp-config': { path: '/x' } })).transport_layer, 'xhttp');
  assert.equal(configToFormValues(JSON.stringify({ 'mkcp-config': { enable: true } })).transport_layer, 'mkcp');
  assert.equal(configToFormValues(JSON.stringify({ 'mekya-config': { enable: true } })).transport_layer, 'mekya');
  assert.equal(configToFormValues(JSON.stringify({ 'mkcp-config': { enable: false } })).transport_layer, 'raw');
});

test('switching to TCP raw never emits stale ws/grpc/xhttp/mkcp/mekya leftovers', () => {
  const cfg = formValuesToConfig('vless', {
    transport_layer: 'raw',
    security_layer: 'tls',
    'ws-path': '/stale-ws',
    ws_host: 'stale.example.com',
    'grpc-service-name': 'StaleService',
    xhttp_enabled: false,
  }, {
    'ws-path': '/previous-ws',
    'ws-headers': { Host: 'prev.example.com' },
    'grpc-service-name': 'PrevService',
  });
  for (const key of ['ws-path', 'ws-headers', 'grpc-service-name', 'xhttp-config', 'mkcp-config', 'mekya-config']) {
    assert.equal(key in cfg, false, `${key} must not survive switching to TCP`);
  }
});

test('vmess mkcp and mekya radio selections emit only their own block', () => {
  const mkcp = formValuesToConfig('vmess', {
    transport_layer: 'mkcp',
    mkcp_mtu: 1400,
    'ws-path': '/stale',
    'grpc-service-name': 'StaleGrpc',
    mekya_enabled: false,
  });
  assert.equal(mkcp['mkcp-config'].enable, true);
  assert.equal(mkcp['mkcp-config'].mtu, 1400);
  assert.equal('ws-path' in mkcp, false);
  assert.equal('grpc-service-name' in mkcp, false);
  assert.equal('mekya-config' in mkcp, false);

  const mekya = formValuesToConfig('vmess', {
    transport_layer: 'mekya',
    mkcp_enabled: false,
    mekya_enabled: true,
    mkcp_mtu: 9999,
  });
  assert.equal(mekya['mekya-config'].enable, true);
  assert.equal('mkcp-config' in mekya, false);
});

test('vless xhttp selection drops flow and ws fields and defaults path', () => {
  const cfg = formValuesToConfig('vless', {
    transport_layer: 'xhttp',
    flow: 'xtls-rprx-vision',
    'ws-path': '/old',
  });
  assert.deepEqual(JSON.parse(JSON.stringify(cfg['xhttp-config'])), { path: '/' });
  assert.equal('ws-path' in cfg, false);
  assert.equal('flow' in cfg, false);
});

test('hy2 obfs-password is only emitted when obfs is set, gecko sizes only for gecko', () => {
  const noObfs = formValuesToConfig('hysteria2', { obfs: undefined, 'obfs-password': 'leftover' });
  assert.equal('obfs' in noObfs, false);
  assert.equal('obfs-password' in noObfs, false);

  const salamander = formValuesToConfig('hysteria2', { obfs: 'salamander', 'obfs-password': 'pw', 'obfs-min-packet-size': 100 });
  assert.equal(salamander['obfs-password'], 'pw');
  assert.equal('obfs-min-packet-size' in salamander, false);

  const webrtc = formValuesToConfig('hysteria2', { obfs: 'webrtc', 'obfs-password': 'pw', 'obfs-min-packet-size': 100, 'obfs-max-packet-size': 200 });
  assert.equal(webrtc.obfs, 'webrtc');
  assert.equal(webrtc['obfs-password'], 'pw');
  assert.equal('obfs-min-packet-size' in webrtc, false);
  assert.equal('obfs-max-packet-size' in webrtc, false);
});

test('snell v6 omits obfs-opts and non-v6 omits mode even from previousConfig', () => {
  const v6 = formValuesToConfig('snell', { version: 6, psk: '123456789012', snell_mode: 'default', obfs_opts_mode: 'http', obfs_opts_host: 'a.com' });
  assert.equal(v6.mode, 'default');
  assert.equal('obfs-opts' in v6, false);

  const v5 = formValuesToConfig('snell', { version: 5, psk: 'pw' }, { mode: 'default' });
  assert.equal('mode' in v5, false);
  assert.equal('obfs-opts' in v5, false);
});

test('naive and trusttunnel only emit QUIC congestion params when udp is enabled', () => {
  const naiveTcp = formValuesToConfig('naive', { network: ['tcp'], 'congestion-controller': 'bbr', cwnd: 32, 'bbr-profile': 'standard' });
  assert.deepEqual(Array.from(naiveTcp.network), ['tcp']);
  assert.equal('congestion-controller' in naiveTcp, false);
  assert.equal('bbr-profile' in naiveTcp, false);

  const naiveQuic = formValuesToConfig('naive', { network: ['tcp', 'udp'], 'congestion-controller': 'bbr_meta_v2', cwnd: 32, 'bbr-profile': 'aggressive' });
  assert.equal(naiveQuic['congestion-controller'], 'bbr_meta_v2');
  assert.equal(naiveQuic['bbr-profile'], 'aggressive');

  const naiveCubic = formValuesToConfig('naive', { network: ['udp'], 'congestion-controller': 'cubic', 'bbr-profile': 'standard' });
  assert.equal('bbr-profile' in naiveCubic, false, 'bbr-profile only applies to bbr / bbr_meta_v2');

  const ttTcp = formValuesToConfig('trusttunnel', { network: ['tcp'], 'congestion-controller': 'bbr', 'bbr-profile': 'standard' });
  assert.equal('congestion-controller' in ttTcp, false);
  const ttQuic = formValuesToConfig('trusttunnel', { network: ['udp'], 'congestion-controller': 'bbr' });
  const ttCubic = formValuesToConfig('trusttunnel', { network: ['udp'], 'congestion-controller': 'cubic', 'bbr-profile': 'aggressive' });
  assert.equal('bbr-profile' in ttCubic, false, 'trusttunnel bbr-profile omitted unless cc is bbr');
  assert.equal(ttQuic['congestion-controller'], 'bbr');
});

test('sudoku httpmask block writes explicit disable flag and omits ignored fields when disabled', () => {
  const off = formValuesToConfig('sudoku', { httpmask_enabled: false });
  assert.equal('httpmask' in off, false);

  const disabled = formValuesToConfig('sudoku', { httpmask_enabled: true, httpmask_disable: true, httpmask_mode: 'ws', httpmask_path_root: 'abc' });
  assert.deepEqual(JSON.parse(JSON.stringify(disabled.httpmask)), { disable: true });

  const enabled = formValuesToConfig('sudoku', { httpmask_enabled: true, httpmask_disable: false, httpmask_mode: 'ws', httpmask_path_root: 'abc' });
  assert.deepEqual(JSON.parse(JSON.stringify(enabled.httpmask)), { disable: false, mode: 'ws', 'path-root': 'abc' });
});
