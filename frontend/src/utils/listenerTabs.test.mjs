import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';
import ts from 'typescript';

// Cross-check the adaptive inbound Tab visibility against the real `sec(...)`
// guards inside ListenerConfigFields.tsx. No duplicated protocol table here:
// every condition is extracted from the component's own source, so a Tab can
// never be shown with an empty pane or hidden while fields still render.
const source = ts.createSourceFile(
  'ListenerConfigFields.tsx',
  fs.readFileSync(new URL('../components/ListenerConfigFields.tsx', import.meta.url), 'utf8'),
  ts.ScriptTarget.Latest,
  true,
  ts.ScriptKind.TSX,
);

const pieces = [];
const pureConditions = [];
const dynamicVisibleExprs = [];

function isPureProtocolExpr(text) {
  return (
    !text.includes('getFieldValue') &&
    !text.includes('shouldUpdate') &&
    !text.includes('</') &&
    !text.includes('/>') &&
    !text.includes('=>') &&
    text.includes('protocol')
  );
}

function collectAndCond(section, node) {
  // Split `sec('x') && A && B` into its pure protocol predicates.
  if (
    ts.isBinaryExpression(node) &&
    node.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken
  ) {
    collectAndCond(section, node.left);
    collectAndCond(section, node.right);
    return;
  }
  const text = node.getText(source).trim();
  if (isPureProtocolExpr(text)) pureConditions.push({ section, expr: text });
}

function visit(node) {
  if (
    ts.isBinaryExpression(node) &&
    node.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken &&
    ts.isCallExpression(node.left) &&
    ts.isIdentifier(node.left.expression) &&
    node.left.expression.text === 'sec' &&
    node.left.arguments.length === 1 &&
    ts.isStringLiteral(node.left.arguments[0])
  ) {
    const section = node.left.arguments[0].text;
    collectAndCond(section, node.right);
    // A JSX-laden right side (e.g. Form.Item shouldUpdate) contains a dynamic
    // `const visible = ...` guard that decides whether any fields render.
    const rightText = node.right.getText(source);
    if (rightText.includes('shouldUpdate')) {
      const m = rightText.match(/const visible\s*=\s*([\s\S]*?);\s*\n\s*if \(!visible\)/);
      if (m) dynamicVisibleExprs.push({ section, expr: m[1].trim() });
    }
  }
  ts.forEachChild(node, visit);
}
visit(source);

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

const pureFns = pureConditions.map((c, i) => `function pure_${i}(protocol) { return (${c.expr}); }`).join('\n');
const dynFns = dynamicVisibleExprs.map((c, i) => `function dyn_${i}(protocol, layer) { return (${c.expr}); }`).join('\n');
const javascript = ts.transpileModule(
  [
    ...pieces,
    pureFns,
    dynFns,
    `globalThis.api = {
      hasListenerSectionContent,
      pureConditions: ${JSON.stringify(pureConditions)},
      pureFns: [${pureConditions.map((_, i) => `pure_${i}`).join(',')}],
      dynamicVisibleExprs: ${JSON.stringify(dynamicVisibleExprs)},
      dynFns: [${dynamicVisibleExprs.map((_, i) => `dyn_${i}`).join(',')}],
    };`,
  ].join('\n'),
  { compilerOptions: { target: ts.ScriptTarget.ES2022 } },
).outputText;

const sandbox = {};
vm.createContext(sandbox);
vm.runInContext(javascript, sandbox);
const {
  hasListenerSectionContent,
  pureConditions: extractedPureConditions,
  pureFns: extractedPureFns,
  dynamicVisibleExprs: extractedDynamicExprs,
  dynFns: extractedDynFns,
} = sandbox.api;

const PROTOCOLS = [
  'shadowsocks', 'snell', 'vmess', 'vless', 'trojan', 'hysteria2',
  'tuic-v4', 'tuic-v5', 'shadowquic', 'anytls', 'mieru', 'sudoku',
  'trusttunnel', 'naive', 'http', 'socks',
];
const SECTIONS = ['protocol', 'stream', 'security'];
const LAYERS = ['none', 'tls', 'reality'];

function actuallyRenders(protocol, section) {
  if (extractedPureConditions.some((c, i) => c.section === section && extractedPureFns[i](protocol))) return true;
  return extractedDynamicExprs.some((c, i) =>
    c.section === section && LAYERS.some((layer) => extractedDynFns[i](protocol, layer)),
  );
}

test('adaptive inbound tabs match every real sec(...) render guard', () => {
  assert.ok(extractedPureConditions.length >= 20, 'expected to extract the real section guards');
  assert.ok(extractedDynamicExprs.length >= 1, 'expected to extract the dynamic TLS visible guard');
  for (const protocol of PROTOCOLS) {
    for (const section of SECTIONS) {
      const renders = actuallyRenders(protocol, section);
      const tabShown = hasListenerSectionContent(protocol, section);
      assert.equal(
        tabShown,
        renders,
        `${protocol}/${section}: tabShown=${tabShown} but JSX renders=${renders}`,
      );
    }
  }
});

test('protocols without security fields never show an empty Security tab', () => {
  const emptySecurity = PROTOCOLS.filter((p) => !actuallyRenders(p, 'security'));
  assert.deepEqual(emptySecurity, ['mieru', 'sudoku']);
  for (const p of emptySecurity) {
    assert.equal(hasListenerSectionContent(p, 'security'), false);
  }
});
