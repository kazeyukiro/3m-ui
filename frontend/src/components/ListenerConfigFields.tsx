import React from 'react';
import { message,
  Form, Input, InputNumber, Select, Switch, Divider, Alert, Space, Typography, Button, Card, Radio, Modal,
} from 'antd';
import { generateMaterial, CertificateInfo, GeneratedCertificate } from '../api/listeners';
import { IconRemoveField, IconAddField } from '../icons';
import { useI18n, fieldTip, tStatic } from '../i18n';
import RealityTargetFields from './RealityTargetFields';

const { Text } = Typography;

/** Official SS ciphers from https://wiki.metacubex.one/config/inbound/listeners/ss/ */
export const SS_CIPHERS = [
  '2022-blake3-aes-128-gcm',
  '2022-blake3-aes-256-gcm',
  '2022-blake3-chacha20-poly1305',
  'aes-128-gcm',
  'aes-192-gcm',
  'aes-256-gcm',
  'chacha20-ietf-poly1305',
  'xchacha20-ietf-poly1305',
  'none',
];

const TLS_PROTOCOLS = new Set([
  'vmess', 'vless', 'trojan', 'hysteria2', 'hysteria2-realm', 'tuic', 'anytls', 'trusttunnel', 'naive', 'http', 'socks', 'mixed',
]);
/** TLS material is optional for tcp-only Naive (plaintext HTTP/1.1 on trusted networks). */
const NAIVE_PROTOCOLS = new Set(['naive']);
/** Always require server TLS material (cert or autofilled self-signed). No Security=None. */
const ALWAYS_TLS_PROTOCOLS = new Set(['hysteria2', 'hysteria2-realm', 'tuic', 'tuic-v4', 'tuic-v5', 'anytls', 'trusttunnel']);
/** Optional None / TLS / Reality security selector. */
const OPTIONAL_SECURITY_PROTOCOLS = new Set(['vmess', 'vless', 'trojan', 'http', 'socks', 'mixed']);
const REALITY_PROTOCOLS = new Set(['vmess', 'vless', 'trojan', 'http', 'socks', 'mixed']);
const TRANSPORT_PROTOCOLS = new Set(['vmess', 'vless', 'trojan']);
const UDP_PROTOCOLS = new Set(['shadowsocks', 'snell', 'socks', 'mixed']);
/** Protocols that support shadow-tls / res-tls / jls-config wrappers */
const WRAPPER_TLS_PROTOCOLS = new Set([
  'shadowsocks', 'snell', 'vmess', 'vless', 'trojan', 'anytls',
]);
const MUX_PROTOCOLS = new Set(['shadowsocks', 'vmess', 'vless', 'trojan', 'hysteria2', 'tuic', 'tuic-v4', 'tuic-v5', 'shadowquic']);
const SIMPLE_OBFS_PROTOCOLS = new Set(['shadowsocks']);
const KCP_TUN_PROTOCOLS = new Set(['shadowsocks']);
// XHTTP is VLESS-only (MetaCubeX listener schema). Do NOT add vmess/trojan here.
const XHTTP_PROTOCOLS = new Set(['vless']);
const MKCP_PROTOCOLS = new Set(['vmess']);
const MEKYA_PROTOCOLS = new Set(['vmess']);

/**
 * Transport layers actually implemented by each Mihomo inbound listener.
 * Verified against MetaCubeX/mihomo listener/inbound/{vless,vmess,trojan}.go:
 * - VlessOption: WsPath, GrpcServiceName, XHTTPConfig
 * - VmessOption: WsPath, GrpcServiceName, MKCPConfig, MekyaConfig
 * - TrojanOption: WsPath, GrpcServiceName
 */
export function listenerTransportOptions(protocol: string): string[] {
  switch (protocol) {
    case 'vless': return ['raw', 'ws', 'grpc', 'xhttp'];
    case 'vmess': return ['raw', 'ws', 'grpc', 'mkcp', 'mekya'];
    case 'trojan': return ['raw', 'ws', 'grpc'];
    default: return [];
  }
}

/** Resolve the single active stream transport layer from form values. */
function resolveTransportLayer(protocol: string, values: Record<string, any>): string {
  const options = listenerTransportOptions(protocol);
  const explicit = String(values.transport_layer || '').trim();
  if (options.includes(explicit)) return explicit;
  if (protocol === 'vmess' && values.mekya_enabled) return 'mekya';
  if (protocol === 'vmess' && values.mkcp_enabled) return 'mkcp';
  if (protocol === 'vless' && values.xhttp_enabled) return 'xhttp';
  return 'raw';
}

/** Fields owned by a specific stream transport layer; cleared on layer switch. */
function transportFieldsToClear(targetLayer: string, protocol: string): Record<string, any> {
  const patch: Record<string, any> = {
    xhttp_enabled: targetLayer === 'xhttp',
    mkcp_enabled: targetLayer === 'mkcp',
    mekya_enabled: targetLayer === 'mekya',
  };
  if (targetLayer !== 'ws') {
    patch['ws-path'] = undefined;
    patch.ws_host = undefined;
  }
  if (targetLayer !== 'grpc') {
    patch['grpc-service-name'] = undefined;
    patch['grpc-user-agent'] = undefined;
    patch['ping-interval'] = undefined;
    patch['max-connections'] = undefined;
    patch['min-streams'] = undefined;
    patch['max-streams'] = undefined;
  }
  if (targetLayer !== 'xhttp') {
    patch.xhttp_path = undefined;
    patch.xhttp_host = undefined;
    patch.xhttp_mode = undefined;
  }
  if (protocol === 'vless' && targetLayer !== 'raw') {
    // xtls-rprx-vision only runs on TCP raw transport.
    patch.flow = undefined;
  }
  return patch;
}
/** VMess-only TLS mirror (advanced). */
const TLSMIRROR_PROTOCOLS = new Set(['vmess']);
/** Protocols that support allow-insecure (plain TLS offload behind nginx/caddy). */
const ALLOW_INSECURE_PROTOCOLS = new Set(['vmess', 'vless', 'trojan', 'anytls']);
/** Protocols with a fixed native transport that show an explanatory hint instead of transport toggles. */
const FIXED_TRANSPORT_HINT_PROTOCOLS = new Set(['tuic', 'tuic-v4', 'tuic-v5', 'shadowquic', 'anytls', 'http', 'socks', 'mixed', 'tunnel', 'hysteria2-realm', 'tsubasa']);

/**
 * Single source of truth for which inbound form tabs have real content for a
 * protocol. Derived strictly from the same capability sets that guard the
 * `sec(...)` blocks in this component — never invent fields to fill a tab.
 * The caller hides empty tabs so the create/edit dialog never shows a blank page.
 */
export function hasListenerSectionContent(
  protocol: string,
  section: 'protocol' | 'stream' | 'security',
): boolean {
  switch (section) {
    case 'protocol':
      // The users hint renders for every protocol, plus protocol core fields.
      return true;
    case 'stream':
      return (
        TRANSPORT_PROTOCOLS.has(protocol) ||
        FIXED_TRANSPORT_HINT_PROTOCOLS.has(protocol) ||
        SIMPLE_OBFS_PROTOCOLS.has(protocol) ||
        MUX_PROTOCOLS.has(protocol) ||
        KCP_TUN_PROTOCOLS.has(protocol) ||
        protocol === 'snell' ||
        protocol === 'hysteria2' ||
        protocol === 'mieru' ||
        protocol === 'sudoku' ||
        protocol === 'trusttunnel' ||
        protocol === 'naive'
      );
    case 'security':
      return (
        OPTIONAL_SECURITY_PROTOCOLS.has(protocol) ||
        ALWAYS_TLS_PROTOCOLS.has(protocol) ||
        NAIVE_PROTOCOLS.has(protocol) ||
        REALITY_PROTOCOLS.has(protocol) ||
        TLSMIRROR_PROTOCOLS.has(protocol) ||
        WRAPPER_TLS_PROTOCOLS.has(protocol) ||
        protocol === 'anytls' ||
        protocol === 'shadowquic' ||
        protocol === 'hysteria2'
      );
    default:
      return true;
  }
}

export function protocolSupportsUDP(protocol: string): boolean {
  return UDP_PROTOCOLS.has(protocol);
}

export function protocolSupportsTLS(protocol: string): boolean {
  return TLS_PROTOCOLS.has(protocol);
}

function asArray(v: any): any[] {
  if (!v) return [];
  return Array.isArray(v) ? v : [v];
}

function asStringList(v: any): string[] {
  if (!v) return [];
  if (Array.isArray(v)) return v.map(String);
  return [String(v)];
}

/** Parse stored config JSON into form field values. */
function isPlainConfigObject(v: unknown): v is Record<string, any> {
  return !!v && typeof v === 'object' && !Array.isArray(v);
}

export function configToFormValues(raw: string | undefined | null): Record<string, any> {
  let cfg: Record<string, any> = {};
  if (raw) {
    try {
      const parsed = typeof raw === 'string' ? JSON.parse(raw) : raw;
      if (isPlainConfigObject(parsed)) {
        cfg = parsed;
      }
    } catch {
      cfg = {};
    }
  }
  // Only copy scalar / array top-level fields the form understands.
  // Nested objects are expanded explicitly below to avoid leaking raw objects into Form state.
  const values: Record<string, any> = {};
  for (const [k, v] of Object.entries(cfg)) {
    if (v !== null && typeof v === 'object' && !Array.isArray(v)) continue;
    values[k] = v;
  }

  // Reality
  if (cfg['reality-config'] && typeof cfg['reality-config'] === 'object') {
    const r = cfg['reality-config'];
    values.reality_enabled = true;
    values.reality_dest = r.dest;
    values.reality_private_key = r['private-key'];
    values.reality_short_id = asStringList(r['short-id']);
    values.reality_server_names = asStringList(r['server-names']);
  } else {
    values.reality_enabled = false;
  }

  // Trojan ss-option
  if (cfg['ss-option'] && typeof cfg['ss-option'] === 'object') {
    values.ss_option_enabled = !!cfg['ss-option'].enabled;
    values.ss_option_method = cfg['ss-option'].method;
    values.ss_option_password = cfg['ss-option'].password;
  }

  // simple-obfs
  if (cfg['simple-obfs'] && typeof cfg['simple-obfs'] === 'object') {
    values.simple_obfs_enabled = !!cfg['simple-obfs'].enable;
    values.simple_obfs_mode = cfg['simple-obfs'].mode;
  }

  // shadow-tls
  if (cfg['shadow-tls'] && typeof cfg['shadow-tls'] === 'object') {
    const s = cfg['shadow-tls'];
    values.shadow_tls_enabled = !!s.enable;
    values.shadow_tls_version = s.version;
    values.shadow_tls_password = s.password;
    values.shadow_tls_handshake_dest = s.handshake?.dest;
    values.shadow_tls_handshake_proxy = s.handshake?.proxy;
    values.shadow_tls_users = asArray(s.users).map((u: any) => ({
      name: u?.name ?? u?.username ?? '',
      password: u?.password ?? '',
    }));
  }

  // res-tls
  if (cfg['res-tls'] && typeof cfg['res-tls'] === 'object') {
    const r = cfg['res-tls'];
    values.res_tls_enabled = !!r.enable;
    values.res_tls_dest = r.dest;
    values.res_tls_password = r.password;
    values.res_tls_restls_script = r['restls-script'];
    values.res_tls_min_record_len = r['min-record-len'];
    values.res_tls_proxy = r.proxy;
    values.res_tls_rate_limit = r['rate-limit'];
  }

  // jls-config
  if (cfg['jls-config'] && typeof cfg['jls-config'] === 'object') {
    const j = cfg['jls-config'];
    values.jls_enabled = !!j.enable;
    values.jls_dest = j.dest;
    values.jls_sni = j.sni;
    values.jls_alpn = asStringList(j.alpn);
    values.jls_proxy = j.proxy;
    values.jls_rate_limit = j['rate-limit'];
    values.jls_users = asArray(j.users).map((u: any) => ({
      username: u?.username ?? u?.name ?? '',
      password: u?.password ?? '',
    }));
  }

  // Tsubasa credential structures (users/refuse maps, peers list).
  if (cfg['users'] && typeof cfg['users'] === 'object' && !Array.isArray(cfg['users'])) {
    values.tsubasa_users = Object.entries(cfg['users']).map(([username, password]) => ({
      username,
      password: String(password ?? ''),
    }));
  }
  if (cfg['refuse'] && typeof cfg['refuse'] === 'object' && !Array.isArray(cfg['refuse'])) {
    values.tsubasa_refuse = Object.entries(cfg['refuse']).map(([username, reason]) => ({
      username,
      reason: String(reason ?? ''),
    }));
  }
  if (Array.isArray(cfg['peers'])) {
    values.tsubasa_peers = cfg['peers'].map((p: any) => ({
      username: String(p?.username ?? ''),
      password: String(p?.password ?? ''),
      refuse: String(p?.refuse ?? ''),
    }));
  }

  // mux-option
  if (cfg['mux-option'] && typeof cfg['mux-option'] === 'object') {
    const m = cfg['mux-option'];
    values.mux_enabled = m.enable === true || m.padding === true || m.brutal != null || m['brutal-opts'] != null;
    values.mux_padding = !!m.padding;
    values.mux_protocol = m.protocol;
    values.mux_max_connections = m['max-connections'];
    values.mux_min_streams = m['min-streams'];
    values.mux_max_streams = m['max-streams'];
    values.mux_statistic = !!m.statistic;
    values.mux_only_tcp = !!m['only-tcp'];
    const brutal = m.brutal || m['brutal-opts'] || {};
    values.mux_brutal_enabled = !!brutal.enabled || !!brutal.enable;
    values.mux_brutal_up = brutal.up;
    values.mux_brutal_down = brutal.down;
  }

  // kcp-tun (SS)
  if (cfg['kcp-tun'] && typeof cfg['kcp-tun'] === 'object') {
    const k = cfg['kcp-tun'];
    values.kcp_tun_enabled = !!k.enable;
    values.kcp_tun_key = k.key;
    values.kcp_tun_crypt = k.crypt;
    values.kcp_tun_mode = k.mode;
    values.kcp_tun_conn = k.conn;
    values.kcp_tun_mtu = k.mtu;
    values.kcp_tun_sndwnd = k.sndwnd;
    values.kcp_tun_rcvwnd = k.rcvwnd;
    values.kcp_tun_nocomp = !!k.nocomp;
  }

  // xhttp-config (VLESS)
  if (cfg['xhttp-config'] && typeof cfg['xhttp-config'] === 'object') {
    const x = cfg['xhttp-config'];
    values.xhttp_enabled = true;
    values.xhttp_path = x.path;
    values.xhttp_host = x.host;
    values.xhttp_mode = x.mode;
  }

  // mkcp-config (VMess)
  if (cfg['mkcp-config'] && typeof cfg['mkcp-config'] === 'object') {
    const k = cfg['mkcp-config'];
    values.mkcp_enabled = k.enable !== false;
    values.mkcp_mtu = k.mtu;
    values.mkcp_tti = k.tti;
    values.mkcp_uplink = k['uplink-capacity'];
    values.mkcp_downlink = k['downlink-capacity'];
    values.mkcp_congestion = !!k.congestion;
    values.mkcp_write_buffer = k['write-buffer'];
    values.mkcp_read_buffer = k['read-buffer'];
    values.mkcp_seed = k.seed;
    values.mkcp_header = k.header;
  }

  // mekya-config (VMess) — incompatible with mkcp/ws/grpc per official docs
  if (cfg['mekya-config'] && typeof cfg['mekya-config'] === 'object') {
    const m = cfg['mekya-config'];
    values.mekya_enabled = m.enable !== false;
    if (m.url) values.mekya_url = m.url;
    if (m['max-write-delay'] != null) values.mekya_max_write_delay = m['max-write-delay'];
    if (m['max-request-size'] != null) values.mekya_max_request_size = m['max-request-size'];
    values.mekya_max_write_size = m['max-write-size'];
    values.mekya_max_write_duration_ms = m['max-write-duration-ms'];
    values.mekya_max_simultaneous_write_connection = m['max-simultaneous-write-connection'];
    values.mekya_packet_writing_buffer = m['packet-writing-buffer'];
    // R-M3 client-metadata fields (vmess only)
    if (m['polling-interval-initial'] != null) values['mekya-polling-interval-initial'] = m['polling-interval-initial'];
    if (m['h2-pool-size'] != null) values['mekya-h2-pool-size'] = m['h2-pool-size'];
    const kcp = m.kcp && typeof m.kcp === 'object' ? m.kcp : {};
    values.mekya_kcp_mtu = kcp.mtu;
    values.mekya_kcp_tti = kcp.tti;
    values.mekya_kcp_uplink = kcp['uplink-capacity'];
    values.mekya_kcp_downlink = kcp['downlink-capacity'];
    values.mekya_kcp_congestion = !!kcp.congestion;
    values.mekya_kcp_write_buffer = kcp['write-buffer'];
    values.mekya_kcp_read_buffer = kcp['read-buffer'];
    values.mekya_kcp_seed = kcp.seed;
    values.mekya_kcp_header = kcp.header;
  }

  // snell obfs-opts
  if (cfg['obfs-opts'] && typeof cfg['obfs-opts'] === 'object') {
    values.obfs_opts_mode = cfg['obfs-opts'].mode;
    values.obfs_opts_host = cfg['obfs-opts'].host;
  }

  // tlsmirror-config (vmess) — full official inbound fields
  if (cfg['tlsmirror-config'] && typeof cfg['tlsmirror-config'] === 'object') {
    const m = cfg['tlsmirror-config'] as Record<string, any>;
    values.tlsmirror_enabled = true;
    values.tlsmirror_dest = m.dest;
    values.tlsmirror_primary_key = m['primary-key'];
    values.tlsmirror_proxy = m.proxy;
    if (Array.isArray(m['explicit-nonce-ciphersuites'])) {
      values.tlsmirror_explicit_nonce_ciphersuites = m['explicit-nonce-ciphersuites'].map((x: any) => String(x));
    }
    const defer = m['defer-instance-derived-write-time'];
    if (defer && typeof defer === 'object') {
      values.tlsmirror_defer_base_ns = defer['base-nanoseconds'];
      values.tlsmirror_defer_random_ns = defer['uniform-random-multiplier-nanoseconds'];
    }
    const pad = m['transport-layer-padding'];
    if (pad && typeof pad === 'object') {
      values.tlsmirror_padding_enabled = !!pad.enabled;
    }
    const enrol = m['connection-enrolment'];
    if (enrol && typeof enrol === 'object') {
      values.tlsmirror_enrolment_outbound = enrol['primary-ingress-outbound'];
    }
    if (m['sequence-watermarking-enabled'] !== undefined) {
      values.tlsmirror_sequence_watermarking = !!m['sequence-watermarking-enabled'];
    }
  }

  // shadowquic jls-upstream
  if (cfg['jls-upstream'] && typeof cfg['jls-upstream'] === 'object') {
    const j = cfg['jls-upstream'];
    values.jls_upstream_enabled = true;
    values.jls_upstream_addr = j.addr;
    values.jls_upstream_sni = j.sni;
    values.jls_upstream_proxy = j.proxy;
    values.jls_upstream_rate_limit = j['rate-limit'];
  }

  // hysteria2 realm-opts
  if (cfg['realm-opts'] && typeof cfg['realm-opts'] === 'object') {
    const r = cfg['realm-opts'];
    values.realm_enabled = !!r.enable;
    values.realm_server_url = r['server-url'];
    values.realm_token = r.token;
    values.realm_id = r['realm-id'];
    values.realm_stun = asStringList(r['stun-servers']);
    values.realm_proxy = r.proxy;
    values.realm_sni = r.sni;
    values.realm_skip_cert = !!r['skip-cert-verify'];
    values.realm_name_cert_verify = r['name-cert-verify'];
    values.realm_fingerprint = r.fingerprint;
    values.realm_certificate = r.certificate;
    values.realm_private_key = r['private-key'];
    values.realm_alpn = asStringList(r.alpn);
  }

  // sudoku: non-empty users selects v2 upstream (no version field).
  const sudokuUserRows = Array.isArray(cfg.users) ? cfg.users : [];
  values.sudoku_version = sudokuUserRows.length > 0 ? 'v2' : 'v1';
  if (sudokuUserRows.length > 0) {
    values.sudoku_users = sudokuUserRows.map((u: any) => ({ alias: u?.alias || '', key: u?.key || '' }));
  }
  if (cfg['padding-rate'] != null) values['padding-rate'] = cfg['padding-rate'];
  if (cfg['udp-mode']) values['udp-mode'] = cfg['udp-mode'];
  if (cfg['table-type']) values['table-type'] = cfg['table-type'];
  if (cfg['custom-table']) values['custom-table'] = cfg['custom-table'];
  if (cfg['custom-tables']) values['custom-tables'] = asStringList(cfg['custom-tables']);
  if (cfg['fallback']) values['fallback'] = cfg['fallback'];
  if (cfg['handshake-timeout'] != null) values['handshake-timeout'] = cfg['handshake-timeout'];
  if (cfg['enable-pure-downlink'] != null) values['enable-pure-downlink'] = cfg['enable-pure-downlink'];
  // sudoku httpmask nested block
  if (cfg['httpmask'] && typeof cfg['httpmask'] === 'object') {
    const hm = cfg['httpmask'];
    values.httpmask_enabled = true;
    values.httpmask_disable = !!hm.disable;
    values.httpmask_mode = hm.mode;
    values.httpmask_path_root = hm['path-root'] ?? hm['path_root'];
  } else {
    values.httpmask_enabled = false;
  }

  // trusttunnel
  if (cfg.network) {
    if (Array.isArray(cfg.network)) values.network = cfg.network;
    else if (typeof cfg.network === 'string') values.network = [cfg.network];
  }
  if (cfg['bbr-profile']) values['bbr-profile'] = cfg['bbr-profile'];
  if (cfg['quic-versions']) values['quic-versions'] = asStringList(cfg['quic-versions']);
  if (cfg.cwnd != null) values.cwnd = cfg.cwnd;
  // R-M4 grpc-opts client-metadata fields (vmess/vless/trojan). The top-level
  // scalar loop above already copies them; these explicit reads are redundant
  // but kept for clarity and to survive any future change to that loop.
  if (cfg['grpc-user-agent'] != null) values['grpc-user-agent'] = cfg['grpc-user-agent'];
  if (cfg['ping-interval'] != null) values['ping-interval'] = cfg['ping-interval'];
  if (cfg['max-connections'] != null) values['max-connections'] = cfg['max-connections'];
  if (cfg['min-streams'] != null) values['min-streams'] = cfg['min-streams'];
  if (cfg['max-streams'] != null) values['max-streams'] = cfg['max-streams'];

  // ALPN
  if (cfg.alpn && !Array.isArray(cfg.alpn)) {
    values.alpn = [cfg.alpn];
  }

  // token
  if (Array.isArray(cfg.token)) {
    values.token = cfg.token.join(',');
  }

  // mihomo v1.19.34: an explicit Shadowsocks users map (username -> password)
  // is stored as a JSON object, so the scalar loop above skips it. Expose it
  // as editable text for the Shadowsocks form only.
  if (cfg.users && typeof cfg.users === 'object' && !Array.isArray(cfg.users)) {
    values.ss_users = Object.entries(cfg.users)
      .map(([u, p]) => `${u}: ${String(p)}`)
      .join('\n');
  }

  // users managed elsewhere
  delete values.users;
  delete values['shadow-tls'];
  delete values['res-tls'];
  delete values['jls-config'];
  delete values['simple-obfs'];
  delete values['mux-option'];
  delete values['kcp-tun'];
  delete values['xhttp-config'];
  delete values['mkcp-config'];
  delete values['mekya-config'];
  delete values['obfs-opts'];
  delete values['jls-upstream'];
  delete values['tlsmirror-config'];
  delete values['realm-opts'];
  delete values['reality-config'];
  delete values['ss-option'];
  delete values['httpmask'];

  if (cfg['ws-headers'] && typeof cfg['ws-headers'] === 'object' && cfg['ws-headers'].Host) values.ws_host = cfg['ws-headers'].Host;
  const hasWsPath = typeof cfg['ws-path'] === 'string' && cfg['ws-path'].trim() !== '';
  const hasGrpcService = typeof cfg['grpc-service-name'] === 'string' && cfg['grpc-service-name'].trim() !== '';
  const hasXhttpBlock = !!cfg['xhttp-config'] && typeof cfg['xhttp-config'] === 'object' && Object.keys(cfg['xhttp-config']).length > 0;
  const hasMkcpBlock = !!cfg['mkcp-config'] && typeof cfg['mkcp-config'] === 'object' && cfg['mkcp-config'].enable !== false;
  const hasMekyaBlock = !!cfg['mekya-config'] && typeof cfg['mekya-config'] === 'object' && cfg['mekya-config'].enable !== false;
  // Exclusive precedence: mekya > mkcp > xhttp > grpc > ws. Never use a nested
  // else-if chain here — previously `if (ws-path)` followed by `else if (ws-headers)`
  // overwrote transport_layer back to 'raw' on every WS node without a Host header.
  if (hasMekyaBlock) values.transport_layer = 'mekya';
  else if (hasMkcpBlock) values.transport_layer = 'mkcp';
  else if (hasXhttpBlock) values.transport_layer = 'xhttp';
  else if (hasGrpcService) values.transport_layer = 'grpc';
  else if (hasWsPath) values.transport_layer = 'ws';
  else values.transport_layer = 'raw';
  if (cfg['reality-config']) values.security_layer = 'reality';
  else if (cfg.certificate || cfg['private-key']) values.security_layer = 'tls';
  else values.security_layer = 'none';

  return values;
}

/** Keys the visual form fully owns. */
const FORM_OWNED_KEYS = new Set([
  'cipher', 'password', 'psk', 'version', 'mode', 'alterId', 'flow', 'decryption', 'encryption',
  'ws-path', 'ws-headers', 'grpc-service-name', 'ss-option',
  'up', 'down', 'ignore-client-bandwidth', 'obfs', 'obfs-password', 'obfs-min-packet-size', 'obfs-max-packet-size',
  'masquerade', 'alpn', 'max-idle-time', 'handshake-timeout', 'token', 'congestion-controller',
  'authentication-timeout', 'max-udp-relay-packet-size', 'zero-rtt', 'padding-scheme', 'transport',
  'key', 'aead-method', 'padding-min', 'padding-max', 'padding-rate', 'udp-mode', 'table-type', 'enable-pure-downlink',
  'custom-table', 'custom-tables', 'fallback', 'httpmask',
  'certificate', 'private-key', 'client-auth-type', 'client-auth-cert', 'ech-key', 'allow-insecure',
  'reality-config', 'users', 'simple-obfs', 'shadow-tls', 'res-tls', 'jls-config', 'tlsmirror-config', 'mux-option',
  'kcp-tun', 'xhttp-config', 'mkcp-config', 'mekya-config', 'obfs-opts', 'jls-upstream', 'realm-opts',
  'network', 'bbr-profile', 'quic-versions', 'cwnd', 'max-datagram-frame-size', 'recv-window-conn', 'recv-window', 'disable-mtu-discovery', 'traffic-pattern', 'user-hint-is-mandatory', 'tcp-idle-timeout',
  'udp-mtu', 'initial-stream-receive-window', 'max-stream-receive-window', 'initial-connection-receive-window', 'max-connection-receive-window',
  'target', 'max-realms', 'max-realms-per-ip', 'trusted-proxy-header', 'realm-name-pattern',
  'mtu', 'policy', 'max-rate', 'obfs-prefix', 'fec',
  // Tsubasa v2 Streams — every field in MihomoListenerSchemas["tsubasa"].Fields.
  'users', 'refuse', 'peers', 'idle', 'window', 'conn-window', 'stream-window',
  'stream-send-buffer', 'tail-repair', 'reorder', 'reorder-hold', 'reorder-depth',
  'fec-gen', 'fec-min', 'fec-max', 'fec-flush', 'fec-adapt', 'fec-target',
  'harq', 'cc', 'look-site',
]);

function cleanObj(obj: Record<string, any>): Record<string, any> | undefined {
  const out: Record<string, any> = {};
  for (const [k, v] of Object.entries(obj)) {
    if (v === undefined || v === null || v === '') continue;
    if (typeof v === 'number' && Number.isNaN(v)) continue;
    if (Array.isArray(v) && v.length === 0) continue;
    out[k] = v;
  }
  return Object.keys(out).length ? out : undefined;
}

/** Coerce form value to a finite number, or undefined if empty/invalid. */
function toNum(v: any): number | undefined {
  if (v === undefined || v === null || v === '') return undefined;
  const n = typeof v === 'number' ? v : Number(v);
  return Number.isFinite(n) ? n : undefined;
}

/** Coerce to int when finite. */
function toInt(v: any): number | undefined {
  const n = toNum(v);
  return n === undefined ? undefined : Math.trunc(n);
}

/** Build official Mihomo listener config from form values. */
export function formValuesToConfig(
  protocol: string,
  values: Record<string, any>,
  previousConfig?: Record<string, any> | null,
): Record<string, any> {
  const cfg: Record<string, any> = {};

  if (previousConfig && typeof previousConfig === 'object') {
    for (const [k, v] of Object.entries(previousConfig)) {
      if (!FORM_OWNED_KEYS.has(k) && k !== 'name' && k !== 'type' && k !== 'port' && k !== 'listen') {
        cfg[k] = v;
      }
    }
  }

  const set = (key: string, v: any) => {
    if (v === undefined || v === null || v === '') return;
    if (typeof v === 'number' && Number.isNaN(v)) return;
    if (Array.isArray(v) && v.length === 0) return;
    cfg[key] = v;
  };

  // XTLS Vision flow is TCP-only (MetaCubeX / Xray). Decide this *before* any
  // field writes the config. The protocol switch below used to write `flow`
  // unconditionally and the clear only ran later, so it edited the form state
  // after the value had already been copied into the saved listener — the UI
  // said the flow was dropped for ws/grpc/xhttp while the share link kept
  // advertising it.
  const streamProtocol = TRANSPORT_PROTOCOLS.has(protocol);
  const transportLayer = streamProtocol
    ? resolveTransportLayer(protocol, values)
    : String(values.transport_layer ?? 'raw');
  const mkcpActive = streamProtocol && transportLayer === 'mkcp';
  const mekyaActive = streamProtocol && transportLayer === 'mekya';
  const flowAllowed =
    (transportLayer === 'raw' || transportLayer === 'tcp') &&
    !mkcpActive &&
    !mekyaActive &&
    !values.mkcp_enabled &&
    !values.mekya_enabled;

  switch (protocol) {
    case 'shadowsocks':
      set('cipher', values.cipher);
      {
        // mihomo v1.19.34 explicit opt-in multi-user. One `username: password`
        // per line. AEAD methods need an empty top-level password; the
        // 2022-blake3-aes-* methods keep it as the server PSK.
        const raw = typeof values.ss_users === 'string' ? values.ss_users : '';
        const users: Record<string, string> = {};
        for (const line of raw.split(/\r?\n/)) {
          const s = line.trim();
          const i = s.indexOf(':');
          if (i <= 0) continue;
          const name = s.slice(0, i).trim();
          const pass = s.slice(i + 1).trim();
          if (name && pass) users[name] = pass;
        }
        if (Object.keys(users).length > 0) {
          cfg.users = users;
          if (!String(values.cipher || '').startsWith('2022-blake3-')) {
            delete cfg.password;
          } else {
            set('password', values.password);
          }
        } else {
          set('password', values.password);
        }
      }
      break;
    case 'snell':
      set('psk', values.psk);
      {
        const ver = toInt(values.version);
        if (ver !== undefined) set('version', ver);
        // mihomo v1.19.34: `mode` is a Snell v6-only field.
        if (ver === 6) set('mode', values.snell_mode);
        // v6 replaces the simple-obfs layer; http/tls obfs is rejected there.
        if (ver !== 6) {
          const mode = typeof values.obfs_opts_mode === 'string' ? values.obfs_opts_mode.trim() : '';
          const host = typeof values.obfs_opts_host === 'string' ? values.obfs_opts_host.trim() : '';
          if (mode && host) {
            const o = cleanObj({ mode, host });
            if (o) cfg['obfs-opts'] = o;
          }
        }
      }
      break;
    case 'vmess':
      {
        const aid = toInt(values.alterId);
        if (aid !== undefined) set('alterId', aid);
      }
      break;
    case 'vless':
      set('flow', flowAllowed ? values.flow : undefined);
      set('decryption', values.decryption);
      set('encryption', values.encryption);
      break;
    case 'trojan':
      if (values.ss_option_enabled) {
        cfg['ss-option'] = cleanObj({
          enabled: true,
          method: values.ss_option_method,
          password: values.ss_option_password,
        });
      }
      break;
    case 'hysteria2':
      set('up', values.up);
      set('down', values.down);
      if (values['ignore-client-bandwidth'] === true) cfg['ignore-client-bandwidth'] = true;
      if (values.obfs) {
        set('obfs', values.obfs);
        set('obfs-password', values['obfs-password']);
      }
      // Gecko-only (mihomo listener/sing_hysteria2/server.go copies these two
      // into the gecko obfuscator). Never persist them for salamander: the
      // backend rejects that combination and mihomo would ignore it anyway.
      if (values.obfs === 'gecko') {
        set('obfs-min-packet-size', toInt(values['obfs-min-packet-size']));
        set('obfs-max-packet-size', toInt(values['obfs-max-packet-size']));
      }
      set('masquerade', values.masquerade);
      set('alpn', values.alpn);
      set('max-idle-time', values['max-idle-time']);
      set('cwnd', values.cwnd);
      set('udp-mtu', values['udp-mtu']);
      set('initial-stream-receive-window', values['initial-stream-receive-window']);
      set('max-stream-receive-window', values['max-stream-receive-window']);
      set('initial-connection-receive-window', values['initial-connection-receive-window']);
      set('max-connection-receive-window', values['max-connection-receive-window']);
      set('bbr-profile', values['bbr-profile']);
      break;
    case 'hysteria2-realm':
      set('token', values.token);
      set('max-realms', values['max-realms']);
      set('max-realms-per-ip', values['max-realms-per-ip']);
      set('trusted-proxy-header', values['trusted-proxy-header']);
      set('realm-name-pattern', values['realm-name-pattern']);
      set('alpn', values.alpn);
      break;
    case 'tunnel': {
      const nets = Array.isArray(values.network) ? values.network : [];
      if (nets.length > 0) set('network', nets);
      set('target', values.target);
      break;
    }
    case 'mixed':
    case 'http':
    case 'socks':
      break;
    case 'tuic-v4':
      // Wiki inbound tuic-v4: token only (array).
      if (values.token) {
        const tokens = String(values.token).split(',').map((s: string) => s.trim()).filter(Boolean);
        if (tokens.length > 0) {
          set('token', tokens);
        }
      }
      set('congestion-controller', values['congestion-controller']);
      set('alpn', values.alpn);
      set('max-idle-time', values['max-idle-time']);
      set('authentication-timeout', values['authentication-timeout']);
      set('max-udp-relay-packet-size', values['max-udp-relay-packet-size']);
      set('cwnd', values.cwnd);
      set('bbr-profile', values['bbr-profile']);
      break;
    case 'tuic-v5':
    case 'tuic':
      // Wiki inbound tuic-v5: users UUID→password (panel-bound or config); no token field.
      set('congestion-controller', values['congestion-controller']);
      set('alpn', values.alpn);
      set('max-idle-time', values['max-idle-time']);
      set('authentication-timeout', values['authentication-timeout']);
      set('max-udp-relay-packet-size', values['max-udp-relay-packet-size']);
      set('cwnd', values.cwnd);
      set('bbr-profile', values['bbr-profile']);
      break;
    case 'shadowquic':
      set('alpn', values.alpn);
      set('congestion-controller', values['congestion-controller']);
      if (values['zero-rtt'] === true) cfg['zero-rtt'] = true;
      set('up', values.up);
      set('down', values.down);
      if (values['ignore-client-bandwidth'] === true) cfg['ignore-client-bandwidth'] = true;
      set('max-idle-time', values['max-idle-time']);
      set('cwnd', values.cwnd);
      set('bbr-profile', values['bbr-profile']);
      set('quic-versions', values['quic-versions']);
      set('max-datagram-frame-size', values['max-datagram-frame-size']);
      set('recv-window-conn', values['recv-window-conn']);
      set('recv-window', values['recv-window']);
      if (values['disable-mtu-discovery'] === true) cfg['disable-mtu-discovery'] = true;
      break;
    case 'anytls':
      set('padding-scheme', values['padding-scheme']);
      break;
    case 'mieru':
      set('transport', values.transport);
      set('traffic-pattern', values['traffic-pattern']);
      if (values['user-hint-is-mandatory'] === true) cfg['user-hint-is-mandatory'] = true;
      set('tcp-idle-timeout', values['tcp-idle-timeout']);
      break;
    case 'sudoku': {
      set('key', values.key);
      set('padding-rate', toNum(values['padding-rate']));
      if (values.sudoku_version === 'v2') {
        // v2: users present selects v2; only httpmask.disable and udp-mode apply.
        const rows = Array.isArray(values.sudoku_users) ? values.sudoku_users : [];
        const users = rows
          .map((r: any) => {
            const k = String(r?.key ?? '').trim();
            const a = String(r?.alias ?? '').trim();
            return k ? { key: k, ...(a ? { alias: a } : {}) } : null;
          })
          .filter(Boolean);
        if (users.length > 0) set('users', users);
        set('udp-mode', values['udp-mode'] || 'on');
        if (values.httpmask_enabled) {
          cfg['httpmask'] = { disable: values.httpmask_disable === true };
        }
      } else {
        set('aead-method', values['aead-method']);
        set('table-type', values['table-type']);
        set('custom-table', values['custom-table']);
        const customTables = typeof values['custom-tables'] === 'string'
          ? values['custom-tables'].split(/[\n,]+/).map((v: string) => v.trim()).filter(Boolean)
          : values['custom-tables'];
        if (Array.isArray(customTables) && customTables.length > 0) set('custom-tables', customTables);
        set('handshake-timeout', values['handshake-timeout']);
        if (typeof values['enable-pure-downlink'] === 'boolean') cfg['enable-pure-downlink'] = values['enable-pure-downlink'];
        if (values.httpmask_enabled) {
          const disabled = values.httpmask_disable === true;
          cfg['httpmask'] = {
            disable: disabled,
            ...(disabled ? {} : cleanObj({
              mode: values.httpmask_mode,
              'path-root': values.httpmask_path_root,
            }) || {}),
          };
        }
      }
      set('fallback', values['fallback']);
      break;
    }
    case 'trusttunnel': {
      const nets = Array.isArray(values.network) ? values.network : [];
      if (nets.length > 0) set('network', nets);
      // TrustTunnel: tcp-only serves HTTP/2; udp adds HTTP/3 (QUIC).
      if (nets.includes('udp')) {
        set('congestion-controller', values['congestion-controller']);
        // congestion.SetCongestionController only consumes bbr-profile for bbr.
        if (values['congestion-controller'] === 'bbr' || values['congestion-controller'] === 'bbr_meta_v2') {
          set('bbr-profile', values['bbr-profile']);
        }
        set('cwnd', values.cwnd);
      }
      break;
    }
    case 'naive': {
      const nets = Array.isArray(values.network) ? values.network : [];
      if (nets.length > 0) set('network', nets);
      // Naive: QUIC congestion settings only apply when udp (QUIC) is enabled.
      if (nets.includes('udp')) {
        set('congestion-controller', values['congestion-controller']);
        set('cwnd', values.cwnd);
        if (values['congestion-controller'] === 'bbr' || values['congestion-controller'] === 'bbr_meta_v2') {
          set('bbr-profile', values['bbr-profile']);
        }
      }
      break;
    }
    case 'tsubasa': {
      set('password', values.password);
      set('idle', values.idle);
      set('window', values.window);
      set('policy', values.policy);
      set('mtu', toInt(values.mtu));
      set('conn-window', values['conn-window']);
      set('stream-window', values['stream-window']);
      set('stream-send-buffer', values['stream-send-buffer']);
      set('max-rate', values['max-rate']);
      set('tail-repair', typeof values['tail-repair'] === 'boolean' ? values['tail-repair'] : undefined);
      set('reorder', typeof values.reorder === 'boolean' ? values.reorder : undefined);
      set('reorder-hold', values['reorder-hold']);
      set('reorder-depth', toInt(values['reorder-depth']));
      set('cc', typeof values.cc === 'boolean' ? values.cc : undefined);
      set('fec', typeof values.fec === 'boolean' ? values.fec : undefined);
      set('fec-gen', toInt(values['fec-gen']));
      set('fec-min', toInt(values['fec-min']));
      set('fec-max', toInt(values['fec-max']));
      set('fec-flush', values['fec-flush']);
      set('fec-adapt', values['fec-adapt']);
      set('fec-target', toNum(values['fec-target']));
      set('harq', typeof values.harq === 'boolean' ? values.harq : undefined);
      set('obfs-prefix', values['obfs-prefix']);
      set('look-site', values['look-site']);

      const userRows = Array.isArray(values.tsubasa_users) ? values.tsubasa_users : [];
      const users: Record<string, string> = {};
      for (const row of userRows) {
        const name = String(row?.username ?? '').trim();
        const pw = String(row?.password ?? '').trim();
        if (name) users[name] = pw;
      }
      if (Object.keys(users).length > 0) cfg.users = users;

      const refuseRows = Array.isArray(values.tsubasa_refuse) ? values.tsubasa_refuse : [];
      const refuse: Record<string, string> = {};
      for (const row of refuseRows) {
        const name = String(row?.username ?? '').trim();
        const reason = String(row?.reason ?? '').trim();
        if (name && reason) refuse[name] = reason;
      }
      if (Object.keys(refuse).length > 0) cfg.refuse = refuse;

      const peerRows = Array.isArray(values.tsubasa_peers) ? values.tsubasa_peers : [];
      const peers = peerRows
        .map((row: any) => cleanObj({
          username: String(row?.username ?? '').trim() || undefined,
          password: String(row?.password ?? '').trim() || undefined,
          refuse: String(row?.refuse ?? '').trim() || undefined,
        }))
        .filter((row: any) => row && row.username && row.password);
      if (peers.length > 0) cfg.peers = peers;
      break;
    }
    default:
      break;
  }

  // Reality vs certificate/private-key are mutually exclusive per official docs.
  if (values.security_layer === 'reality') {
    values.reality_enabled = true;
  } else if (values.security_layer === 'none' || values.security_layer === 'tls') {
    values.reality_enabled = false;
  }
  // Emit ONLY the active stream transport block. The previous code copied
  // ws-path / grpc-service-name into cfg during the switch above and cleared
  // form values afterwards, so switching back to TCP still saved stale
  // ws-path/grpc-service-name into the listener config.
  if (streamProtocol) {
    if (transportLayer === 'ws') {
      const path = String(values['ws-path'] || '').trim() || '/';
      cfg['ws-path'] = path;
      if (values.ws_host && String(values.ws_host).trim()) {
        cfg['ws-headers'] = { Host: String(values.ws_host).trim() };
      }
    } else if (transportLayer === 'grpc') {
      const service = String(values['grpc-service-name'] || '').trim();
      if (service) cfg['grpc-service-name'] = service;
      // Panel-side client export metadata (grpc-opts in subscription YAML).
      set('grpc-user-agent', values['grpc-user-agent']);
      set('ping-interval', toInt(values['ping-interval']));
      set('max-connections', toInt(values['max-connections']));
      set('min-streams', toInt(values['min-streams']));
      set('max-streams', toInt(values['max-streams']));
    }
  }
  // Keeps the form state consistent with what was written above, and drops any
  // flow that reached cfg by another route. The decision itself was made before
  // the protocol switch — see flowAllowed.
  if (!flowAllowed) {
    values.flow = undefined;
    delete cfg.flow;
  }
  const realityOn = REALITY_PROTOCOLS.has(protocol) && (!!values.reality_enabled || values.security_layer === 'reality');
  const wantTLSMaterial =
    ALWAYS_TLS_PROTOCOLS.has(protocol) ||
    NAIVE_PROTOCOLS.has(protocol) ||
    (!realityOn && TLS_PROTOCOLS.has(protocol) && values.security_layer === 'tls');
  if (realityOn) {
    // Always emit reality-config so backend Autofill can fill empty private-key / short-id.
    const dest = (values.reality_dest && String(values.reality_dest).trim()) || '';
    if (!dest) throw new Error(tStatic('listeners.realityDestRequired'));
    const reality: Record<string, any> = { dest, 'private-key': values.reality_private_key || '' };
    if (values.reality_short_id != null && values.reality_short_id !== '') {
      reality['short-id'] = values.reality_short_id;
    }
    if (values.reality_server_names != null && values.reality_server_names !== '') {
      reality['server-names'] = values.reality_server_names;
    }
    cfg['reality-config'] = reality;
  } else if (wantTLSMaterial) {
    set('certificate', values.certificate);
    set('private-key', values['private-key']);
    set('client-auth-type', values['client-auth-type']);
    set('client-auth-cert', values['client-auth-cert']);
    set('ech-key', values['ech-key']);
    if (ALLOW_INSECURE_PROTOCOLS.has(protocol) && values['allow-insecure'] === true) cfg['allow-insecure'] = true;
  }

  // Reality is exclusive with cert/wrappers (MetaCubeX trojan/vless listener notes).
  if (realityOn) {
    values.shadow_tls_enabled = false;
    values.res_tls_enabled = false;
    values.jls_enabled = false;
    values.tlsmirror_enabled = false;
    values['allow-insecure'] = false;
    values.certificate = undefined;
    values['private-key'] = undefined;
  }

  // simple-obfs
  if (SIMPLE_OBFS_PROTOCOLS.has(protocol) && values.simple_obfs_enabled) {
    cfg['simple-obfs'] = cleanObj({
      enable: true,
      mode: values.simple_obfs_mode,
    }) || { enable: true };
  }

  // shadow-tls — require handshake.dest and (password or users); never emit empty enable-only.
  if (WRAPPER_TLS_PROTOCOLS.has(protocol) && values.shadow_tls_enabled) {
    const users = asArray(values.shadow_tls_users)
      .filter((u: any) => u?.name && u?.password)
      .map((u: any) => cleanObj({ name: u.name, password: u.password }))
      .filter(Boolean);
    const dest = typeof values.shadow_tls_handshake_dest === 'string' ? values.shadow_tls_handshake_dest.trim() : '';
    const password = typeof values.shadow_tls_password === 'string' ? values.shadow_tls_password.trim() : '';
    if (dest && (password || users.length > 0)) {
      const handshake = cleanObj({
        dest,
        proxy: values.shadow_tls_handshake_proxy,
      });
      cfg['shadow-tls'] = cleanObj({
        enable: true,
        version: toInt(values.shadow_tls_version),
        password: password || undefined,
        users: users.length ? users : undefined,
        handshake,
      });
    }
  }

  // res-tls — require dest.
  if (WRAPPER_TLS_PROTOCOLS.has(protocol) && values.res_tls_enabled) {
    const dest = typeof values.res_tls_dest === 'string' ? values.res_tls_dest.trim() : '';
    if (dest) {
      cfg['res-tls'] = cleanObj({
        enable: true,
        dest,
        password: values.res_tls_password,
        'restls-script': values.res_tls_restls_script,
        'min-record-len': values.res_tls_min_record_len,
        proxy: values.res_tls_proxy,
        'rate-limit': values.res_tls_rate_limit,
      });
    }
  }

  // jls-config — Mihomo requires dest + users; never emit a half-filled block.
  if (WRAPPER_TLS_PROTOCOLS.has(protocol) && values.jls_enabled) {
    const users = asArray(values.jls_users)
      .filter((u: any) => u?.username && u?.password)
      .map((u: any) => cleanObj({ username: u.username, password: u.password }))
      .filter(Boolean);
    const dest = typeof values.jls_dest === 'string' ? values.jls_dest.trim() : '';
    if (dest && users.length > 0) {
      cfg['jls-config'] = cleanObj({
        enable: true,
        dest,
        sni: values.jls_sni,
        alpn: values.jls_alpn,
        proxy: values.jls_proxy,
        'rate-limit': values.jls_rate_limit,
        users,
      });
    }
  }

  // tlsmirror-config (vmess) — official inbound shape only (wiki listeners/vmess)
  if (TLSMIRROR_PROTOCOLS.has(protocol) && values.tlsmirror_enabled) {
    const dest = typeof values.tlsmirror_dest === 'string' ? values.tlsmirror_dest.trim() : '';
    const primaryKey = typeof values.tlsmirror_primary_key === 'string' ? values.tlsmirror_primary_key.trim() : '';
    if (dest && primaryKey) {
      const suitesRaw = values.tlsmirror_explicit_nonce_ciphersuites;
      let suites: number[] | undefined;
      if (Array.isArray(suitesRaw) && suitesRaw.length) {
        suites = suitesRaw
          .map((x) => (typeof x === 'number' ? x : parseInt(String(x).trim(), 10)))
          .filter((n) => Number.isFinite(n));
        if (!suites.length) suites = undefined;
      }
      const deferBase = values.tlsmirror_defer_base_ns;
      const deferRand = values.tlsmirror_defer_random_ns;
      let defer: Record<string, number> | undefined;
      if (deferBase != null && deferBase !== '' || deferRand != null && deferRand !== '') {
        defer = {};
        if (deferBase != null && deferBase !== '') defer['base-nanoseconds'] = Number(deferBase);
        if (deferRand != null && deferRand !== '') defer['uniform-random-multiplier-nanoseconds'] = Number(deferRand);
      }
      const enrolOut =
        typeof values.tlsmirror_enrolment_outbound === 'string'
          ? values.tlsmirror_enrolment_outbound.trim()
          : '';
      cfg['tlsmirror-config'] = cleanObj({
        dest,
        'primary-key': primaryKey,
        proxy: typeof values.tlsmirror_proxy === 'string' ? values.tlsmirror_proxy.trim() || undefined : values.tlsmirror_proxy,
        'explicit-nonce-ciphersuites': suites,
        'defer-instance-derived-write-time': defer && Object.keys(defer).length ? defer : undefined,
        'transport-layer-padding': values.tlsmirror_padding_enabled ? { enabled: true } : undefined,
        'connection-enrolment': enrolOut ? { 'primary-ingress-outbound': enrolOut } : undefined,
        'sequence-watermarking-enabled': values.tlsmirror_sequence_watermarking === true ? true : undefined,
      });
    }
  }

  // mux-option (listener-side: only padding + brutal per official docs)
  if (MUX_PROTOCOLS.has(protocol) && values.mux_enabled) {
    const brutal = values.mux_brutal_enabled
      ? cleanObj({ enabled: true, up: values.mux_brutal_up, down: values.mux_brutal_down })
      : undefined;
    cfg['mux-option'] = cleanObj({
      padding: values.mux_padding === true ? true : undefined,
      brutal,
    }) || { padding: true };
  }

  // kcp-tun
  if (KCP_TUN_PROTOCOLS.has(protocol) && values.kcp_tun_enabled) {
    cfg['kcp-tun'] = cleanObj({
      enable: true,
      key: values.kcp_tun_key,
      crypt: values.kcp_tun_crypt,
      mode: values.kcp_tun_mode,
      conn: values.kcp_tun_conn,
      mtu: values.kcp_tun_mtu,
      sndwnd: values.kcp_tun_sndwnd,
      rcvwnd: values.kcp_tun_rcvwnd,
      nocomp: values.kcp_tun_nocomp === true ? true : undefined,
    }) || { enable: true };
  }

  // Panel-only one-shot flag consumed by AutofillListenerDefaults on save.
  if (values._clear_self_signed_cert === true) {
    cfg['_clear_self_signed_cert'] = true;
  }

  // xhttp-config — VLESS only, emitted when XHTTP is the selected transport.
  if (XHTTP_PROTOCOLS.has(protocol) && transportLayer === 'xhttp') {
    const xhttp = cleanObj({
      path: values.xhttp_path,
      host: values.xhttp_host,
      mode: values.xhttp_mode,
    });
    // Official schema: non-empty xhttp-config enables the transport; keep at least path when toggled on.
    cfg['xhttp-config'] = xhttp || { path: '/' };
  }

  // mkcp-config — VMess only, emitted when mKCP is the selected transport.
  if (MKCP_PROTOCOLS.has(protocol) && mkcpActive) {
    cfg['mkcp-config'] = cleanObj({
      enable: true,
      mtu: values.mkcp_mtu,
      tti: values.mkcp_tti,
      'uplink-capacity': values.mkcp_uplink,
      'downlink-capacity': values.mkcp_downlink,
      congestion: values.mkcp_congestion === true ? true : undefined,
      'write-buffer': values.mkcp_write_buffer,
      'read-buffer': values.mkcp_read_buffer,
      seed: values.mkcp_seed,
      header: values.mkcp_header,
    }) || { enable: true };
  }

  // mekya-config (VMess) — emitted when Mekya is the selected transport.
  if (MEKYA_PROTOCOLS.has(protocol) && mekyaActive) {
    const kcp = cleanObj({
      mtu: values.mekya_kcp_mtu,
      tti: values.mekya_kcp_tti,
      'uplink-capacity': values.mekya_kcp_uplink,
      'downlink-capacity': values.mekya_kcp_downlink,
      congestion: values.mekya_kcp_congestion === true ? true : undefined,
      'write-buffer': values.mekya_kcp_write_buffer,
      'read-buffer': values.mekya_kcp_read_buffer,
      seed: values.mekya_kcp_seed,
      header: values.mekya_kcp_header,
    });
    cfg['mekya-config'] = cleanObj({
      enable: true,
      url: values.mekya_url,
      'max-write-delay': values.mekya_max_write_delay,
      'max-request-size': values.mekya_max_request_size,
      'max-write-size': values.mekya_max_write_size,
      'max-write-duration-ms': values.mekya_max_write_duration_ms,
      'max-simultaneous-write-connection': values.mekya_max_simultaneous_write_connection,
      'packet-writing-buffer': values.mekya_packet_writing_buffer,
      // R-M3 client-metadata fields (vmess only; converter reads them for
      // client-side mekya-opts emission).
      'polling-interval-initial': values['mekya-polling-interval-initial'],
      'h2-pool-size': values['mekya-h2-pool-size'],
      kcp,
    }) || { enable: true };
  }

  // jls-upstream (shadowquic) — Mihomo requires addr; do not emit empty blocks.
  if (protocol === 'shadowquic' && values.jls_upstream_enabled) {
    const addr = typeof values.jls_upstream_addr === 'string' ? values.jls_upstream_addr.trim() : '';
    if (addr) {
      const upstream = cleanObj({
        addr,
        sni: values.jls_upstream_sni,
        proxy: values.jls_upstream_proxy,
        'rate-limit': values.jls_upstream_rate_limit,
      });
      if (upstream) cfg['jls-upstream'] = upstream;
    }
  }

  // realm-opts (hysteria2)
  if (protocol === 'hysteria2' && values.realm_enabled) {
    cfg['realm-opts'] = cleanObj({
      enable: true,
      'server-url': values.realm_server_url,
      token: values.realm_token,
      'realm-id': values.realm_id,
      'stun-servers': values.realm_stun,
      proxy: values.realm_proxy,
      sni: values.realm_sni,
      'skip-cert-verify': values.realm_skip_cert === true ? true : undefined,
      'name-cert-verify': values.realm_name_cert_verify,
      fingerprint: values.realm_fingerprint,
      certificate: values.realm_certificate,
      'private-key': values.realm_private_key,
      alpn: values.realm_alpn,
    }) || { enable: true };
  }

  return cfg;
}


/** Collapsible-style section with enable switch driving nested fields. */
const EnableSection: React.FC<{
  name: string;
  label: string;
  hint?: string;
  children: React.ReactNode;
}> = ({ name, label, hint, children }) => (
  <>
    <Divider titlePlacement="start" plain>{label}</Divider>
    {hint && (
      <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>{hint}</Text>
    )}
    <Form.Item name={name} label={label} valuePropName="checked">
      <Switch />
    </Form.Item>
    <Form.Item noStyle shouldUpdate={(prev, cur) => prev[name] !== cur[name]}>
      {({ getFieldValue }) => (getFieldValue(name) ? <Card size="small" style={{ marginBottom: 16 }}>{children}</Card> : null)}
    </Form.Item>
  </>
);

export type ListenerFormSection = 'protocol' | 'stream' | 'security' | 'advanced';

type Props = { protocol?: string; autoSelectReality?: boolean; section?: ListenerFormSection };

const ListenerConfigFields: React.FC<Props> = ({ protocol, autoSelectReality = false, section }) => {
  const { t } = useI18n();
  // A section is only filtered when the caller asks for one; omitting it keeps
  // the original single-page form (used by any caller that predates the tabs).
  const sec = (name: ListenerFormSection) => !section || section === name;
  const form = Form.useFormInstance();
  // gecko-only packet sizing: mihomo copies these two values into the gecko
  // obfuscator; they have no effect on salamander.
  const hy2Obfs = Form.useWatch('obfs', form);
  // The transport selector also calls setFieldsValue for the derived flags, and
  // that extra write made shouldUpdate compare two already-updated snapshots,
  // so the WS/gRPC/XHTTP fields never appeared. A watcher is order-independent.
  const transportLayer = Form.useWatch('transport_layer', form) || 'raw';
  const snellVersion = Form.useWatch('version', form) ?? 4;
  const sudokuVersion = Form.useWatch('sudoku_version', form) || 'v1';
  const watchNetwork = Form.useWatch('network', form);
  const watchCc = Form.useWatch('congestion-controller', form);
  const httpmaskDisable = Form.useWatch('httpmask_disable', form);
  const httpmaskMode = Form.useWatch('httpmask_mode', form);
  const kcpTunEnabled = Form.useWatch('kcp_tun_enabled', form);
  const ssSimpleObfsEnabled = Form.useWatch('simple_obfs_enabled', form);
  const shadowTlsOn = Form.useWatch('shadow_tls_enabled', form);
  const resTlsOn = Form.useWatch('res_tls_enabled', form);
  const jlsOn = Form.useWatch('jls_enabled', form);
  const networkList: string[] = Array.isArray(watchNetwork) ? watchNetwork : [];
  const networkHasUdp = networkList.includes('udp');

  // Custom self-signed certificate generation and clearing.
  const [certInfo, setCertInfo] = React.useState<CertificateInfo | null>(null);
  const [certModalOpen, setCertModalOpen] = React.useState(false);
  const [certPrimary, setCertPrimary] = React.useState('');
  const [certHosts, setCertHosts] = React.useState('');
  const [certDays, setCertDays] = React.useState<number>(365);
  const [certBusy, setCertBusy] = React.useState(false);
  const watchCert = Form.useWatch('certificate', form);

  React.useEffect(() => {
    const pem = typeof watchCert === 'string' ? watchCert.trim() : '';
    let alive = true;
    const inspect = async () => {
      if (!pem.includes('BEGIN CERTIFICATE')) {
        await Promise.resolve();
        if (alive) setCertInfo(null);
        return;
      }
      await new Promise((resolve) => window.setTimeout(resolve, 250));
      if (!alive) return;
      try {
        const info: CertificateInfo = await generateMaterial({ kind: 'inspect-certificate', certificate: pem });
        if (alive) setCertInfo(info?.valid ? info : null);
      } catch {
        if (alive) setCertInfo(null);
      }
    };
    void inspect();
    return () => { alive = false; };
  }, [watchCert]);

  const clearSelfSignedCert = () => {
    form.setFieldsValue({ certificate: '', 'private-key': '', _clear_self_signed_cert: true });
    setCertInfo(null);
    message.success(t('listeners.certCleared') || 'Cleared panel self-signed certificate');
  };

  const submitCustomCert = async () => {
    if (certDays < 1 || certDays > 398) {
      message.error(t('listeners.customCertDaysInvalid') || 'Validity must be between 1 and 398 days');
      return;
    }
    const hosts = String(certHosts || '').split(/[,;\s\n]+/).map((s) => s.trim()).filter(Boolean);
    setCertBusy(true);
    try {
      const data: GeneratedCertificate = await generateMaterial({
        kind: 'self-signed-cert',
        primary: String(certPrimary || '').trim() || undefined,
        hosts,
        days: certDays,
      });
      form.setFieldsValue({
        certificate: data.certificate,
        'private-key': data['private-key'],
        _clear_self_signed_cert: false,
      });
      setCertInfo({
        valid: true,
        panel_self_signed: true,
        self_signed: true,
        common_name: data.common_name,
        dns_names: data.dns_names,
        ip_addresses: data.ip_addresses,
        not_before: data.not_before,
        not_after: data.not_after,
        validity_days: data.validity_days,
      });
      setCertModalOpen(false);
      message.success(`${t('listeners.customCertGenerated') || 'Generated self-signed cert'}: ${data.common_name} (${data.validity_days}d)`);
    } catch (e: any) {
      message.error(e?.message || t('listeners.generateFailed'));
    } finally {
      setCertBusy(false);
    }
  };

  const gen = async (kind: string, cipher?: string) => {
    try {
      const data = await generateMaterial({ kind, cipher });
      if (kind === 'reality') {
        form.setFieldsValue({
          reality_private_key: data.private_key,
          reality_short_id: data.short_id ? [data.short_id] : undefined,
        });
      } else if (kind === 'uuid' && data.uuid) {
        form.setFieldsValue({ uuid: data.uuid });
      } else if ((kind === 'password' || kind === 'ss-password') && data.password) {
        form.setFieldsValue({ password: data.password });
      } else if (kind === 'short-id' && data.short_id) {
        form.setFieldsValue({ reality_short_id: [data.short_id] });
      }
      message.success(t('common.generated') || 'Generated');
    } catch (e: any) {
      message.error(e?.message || t('listeners.generateFailed'));
    }
  };
  const genSudokuServerKey = async () => {
    try {
      if (sudokuVersion === 'v2') {
        const data = await generateMaterial({ kind: 'sudoku-v2-keypair' });
        if (data.private_key) form.setFieldsValue({ key: data.private_key });
      } else {
        const data = await generateMaterial({ kind: 'password' });
        if (data.password) form.setFieldsValue({ key: data.password });
      }
      message.success(t('common.generated') || 'Generated');
    } catch (e: any) {
      message.error(e?.message || t('listeners.generateFailed'));
    }
  };
  const changeSudokuVersion = async (next: string) => {
    if (next === 'v2') {
      const patch: Record<string, any> = {
        sudoku_version: 'v2',
        'udp-mode': form.getFieldValue('udp-mode') || 'on',
      };
      try {
        const key = String(form.getFieldValue('key') || '').trim();
        if (!/^[A-Za-z0-9_-]{43}$/.test(key)) {
          const kp = await generateMaterial({ kind: 'sudoku-v2-keypair' });
          if (kp.private_key) patch.key = kp.private_key;
        }
        const users = form.getFieldValue('sudoku_users');
        if (!Array.isArray(users) || users.length === 0 || !users.some((u: any) => String(u?.key || '').trim())) {
          const u = await generateMaterial({ kind: 'sudoku-v2-user' });
          patch.sudoku_users = [{ alias: '', key: u.key || '' }];
        }
      } catch (e: any) {
        message.error(e?.message || t('listeners.generateFailed'));
      }
      form.setFieldsValue(patch);
    } else {
      form.setFieldsValue({ sudoku_version: 'v1', 'udp-mode': undefined });
    }
  };
  const addSudokuUser = async (add: (row?: any) => void) => {
    try {
      const data = await generateMaterial({ kind: 'sudoku-v2-user' });
      add({ alias: '', key: data.key || '' });
    } catch {
      add({ alias: '', key: '' });
    }
  };
  if (!protocol) {
    return (
      <Alert type="info" showIcon title={t('listeners.selectProtocolFirst')} style={{ marginBottom: 16 }} />
    );
  }

  return (
    <Space orientation="vertical" style={{ width: '100%' }} size="middle">
      {sec('protocol') && protocol !== 'tunnel' && protocol !== 'hysteria2-realm' && <Alert type="info" showIcon title={t('listeners.usersHint')} />}

      {sec('protocol') && (protocol === 'http' || protocol === 'socks' || protocol === 'mixed') && (
        <Alert
          type="info"
          showIcon
          title={
            protocol === 'socks'
              ? (t('listeners.socksHint') ||
                'SOCKS inbound (wiki: type socks). Auth uses bound panel users (username/password). Enable UDP for UDP associate. Optional TLS via Security → TLS.')
              : protocol === 'mixed'
                ? t('listeners.mixedHint')
                : (t('listeners.httpHint') ||
                'HTTP inbound (wiki: type http). Auth uses bound panel users (username/password). Optional TLS via Security → TLS (certificate + private-key).')
          }
        />
      )}

      {sec('stream') && TRANSPORT_PROTOCOLS.has(protocol) && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          <Form.Item
            name="transport_layer"
            initialValue="raw"
            label={t('listeners.transportLayer') || 'Transport'}
            extra={
              protocol === 'vmess'
                ? t('listeners.transportVmessHint', 'VMess 支持 TCP、WebSocket、gRPC、mKCP、Mekya；每次仅一种生效，切换时清理其他传输专属字段。')
                : protocol === 'vless'
                  ? t('listeners.transportVlessHint', 'VLESS 支持 TCP、WebSocket、gRPC、XHTTP；Vision flow 仅在 TCP 下保留。')
                  : t('listeners.transportTrojanHint', 'Trojan 支持 TCP、WebSocket、gRPC；每次仅一种生效，切换时清理其他传输专属字段。')
            }
            tooltip={fieldTip(t, 'listeners.transport_layerHint')}
          >
            <Radio.Group
              optionType="button"
              buttonStyle="solid"
              value={transportLayer}
              onChange={(e) => {
                const v = e.target.value;
                form.setFieldsValue({ transport_layer: v, ...transportFieldsToClear(v, protocol) });
              }}
            >
              {listenerTransportOptions(protocol).map((opt) => (
                <Radio.Button key={opt} value={opt}>
                  {{ raw: 'TCP', ws: 'WebSocket', grpc: 'gRPC', xhttp: 'XHTTP', mkcp: 'mKCP', mekya: 'Mekya' }[opt] || opt}
                </Radio.Button>
              ))}
            </Radio.Group>
          </Form.Item>
          {protocol === 'vless' && transportLayer === 'raw' && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 8 }}
              title={t('listeners.transportFlowTcpHint', '当前为 TCP 传输：可在「协议」页签启用 XTLS Vision flow（xtls-rprx-vision），切换到非 TCP 传输会自动清除。')}
            />
          )}
          {transportLayer === 'mkcp' && (
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 8 }}
              title={t('listeners.transportMkcpUdpHint', 'mKCP 入站通过 UDP 监听（KCP over UDP），不能与 WebSocket、gRPC 或 Mekya 同时使用；请确保安全组/防火墙放行该端口 UDP。')}
            />
          )}
        </>
      )}
      {sec('security') && OPTIONAL_SECURITY_PROTOCOLS.has(protocol) && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionSecurity') || 'Security'}</Divider>
          <Form.Item name="security_layer" label={t('listeners.securityLayer') || 'Security'} initialValue="none" tooltip={fieldTip(t, 'listeners.security_layerHint')}>
            <Radio.Group optionType="button" buttonStyle="solid">
              <Radio.Button value="none">None</Radio.Button>
              <Radio.Button value="tls">TLS</Radio.Button>
              {REALITY_PROTOCOLS.has(protocol) && <Radio.Button value="reality">Reality</Radio.Button>}
            </Radio.Group>
          </Form.Item>
        </>
      )}
      {sec('security') && protocol === 'anytls' && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 8 }}
          title={t('listeners.anytlsNoRealityHint') || 'AnyTLS is TLS-only in mihomo: its inbound has no REALITY fields. Use a VLESS, VMess or Trojan listener when you need REALITY.'}
        />
      )}
      {sec('security') && ALWAYS_TLS_PROTOCOLS.has(protocol) && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 8 }}
          title={t('listeners.alwaysTlsHint') || 'This protocol requires TLS. Leave certificate empty to auto-generate a panel self-signed pair on save.'}
        />
      )}

      {/* ---- Protocol core options ---- */}
      {sec('protocol') && protocol === 'shadowsocks' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item name="cipher" label={t('listeners.cipher')} initialValue="aes-128-gcm" tooltip={fieldTip(t, 'listeners.cipherHint')}>
            <Select options={SS_CIPHERS.map((c) => ({ value: c, label: c }))} showSearch />
          </Form.Item>
          <Form.Item name="password" label={t('listeners.password')} tooltip={fieldTip(t, 'listeners.passwordHint')}>
            <Input.Password placeholder="auto" addonAfter={<Button type="link" size="small" onClick={() => gen('ss-password', form.getFieldValue('cipher'))}>{t('common.generate') || 'Generate'}</Button>} />
          </Form.Item>
          <Form.Item name="ss_users" label={t('listeners.ssUsers')} tooltip={fieldTip(t, 'listeners.ssUsersHint', 'One username: password per line (mihomo v1.19.34 multi-user).')}>
            <Input.TextArea rows={3} placeholder={'alice: password1\nbob: password2'} />
          </Form.Item>
        </>
      )}

      {sec('protocol') && protocol === 'snell' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item
            name="psk"
            label={t('listeners.psk')}
            tooltip={fieldTip(t, 'listeners.pskHint')}
            rules={[
              ({ getFieldValue }) => ({
                validator(_, value) {
                  const psk = String(value || '');
                  if (!psk.trim()) {
                    return Promise.reject(new Error(t('listeners.pskRequired') || 'PSK is required'));
                  }
                  if (Number(getFieldValue('version')) === 6) {
                    const bytes = new TextEncoder().encode(psk).length;
                    if (bytes < 12 || bytes > 255) {
                      return Promise.reject(new Error(t('listeners.snellPskLength') || 'Snell v6 requires a PSK of 12 to 255 bytes'));
                    }
                  }
                  return Promise.resolve();
                },
              }),
            ]}
          >
            <Input.Password placeholder="auto" addonAfter={<Button type="link" size="small" onClick={async () => { const d = await generateMaterial({ kind: 'password' }); form.setFieldsValue({ psk: d.password }); }}>{t('common.generate') || 'Generate'}</Button>} />
          </Form.Item>
          <Form.Item name="version" label={t('listeners.snellVersion')} initialValue={4} tooltip={fieldTip(t, 'listeners.versionHint')}>
            <Select
              options={[1, 2, 3, 4, 5, 6].map((v) => ({ value: v, label: String(v) }))}
              onChange={(v) => {
                // `mode` exists only on v6, obfs only below v6. Clear the other
                // side so switching versions cannot carry a field the core rejects.
                if (Number(v) === 6) form.setFieldsValue({ snell_mode: 'default', obfs_opts_mode: undefined, obfs_opts_host: undefined });
                else form.setFieldsValue({ snell_mode: undefined });
              }}
            />
          </Form.Item>
        </>
      )}

      {/* Snell transport obfuscation / v6 shaping: adapts to the selected version */}
      {sec('stream') && protocol === 'snell' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          {Number(snellVersion) === 6 ? (
            <>
              <Alert type="warning" showIcon style={{ marginBottom: 12 }} title={t('listeners.snellV6StreamHint', 'Snell v6 不支持 obfs-opts 的 http/tls 混淆，改用 PSK 派生的流量整形模式（mode），需与客户端一致。')} />
              <Form.Item name="snell_mode" label={t('listeners.snellMode')} initialValue="default" tooltip={fieldTip(t, 'listeners.snellModeHint', 'Snell v6 only: default / unshaped / unsafe-raw.')}>
                <Select allowClear options={[{ value: 'default', label: 'default' }, { value: 'unshaped', label: 'unshaped' }, { value: 'unsafe-raw', label: 'unsafe-raw' }]} />
              </Form.Item>
            </>
          ) : (
            <>
              <Alert type="info" showIcon style={{ marginBottom: 12 }} title={t('listeners.snellObfsStreamHint', 'Snell v1–v5 可配置 simple-obfs（http / tls）传输混淆；mode 与 host 须同时填写，留空则不启用。切换到 v6 会自动关闭 obfs。')} />
              <Form.Item name="obfs_opts_mode" label={t('listeners.obfsOptsMode')} tooltip={fieldTip(t, 'listeners.obfsOptsHint', 'Leave both empty to disable. Mode and host must be set together.')}>
                <Select allowClear options={[{ value: 'http', label: 'http' }, { value: 'tls', label: 'tls' }]} placeholder={t('listeners.obfsDisabledPlaceholder', '不启用')} />
              </Form.Item>
              <Form.Item
                name="obfs_opts_host"
                label={t('listeners.obfsOptsHost')}
                dependencies={['obfs_opts_mode']}
                tooltip={fieldTip(t, 'listeners.obfs_opts_hostHint')}
                rules={[
                  ({ getFieldValue: get }) => ({
                    validator(_, value) {
                      const mode = get('obfs_opts_mode');
                      if (mode && !String(value || '').trim()) {
                        return Promise.reject(new Error(t('listeners.obfsOptsHostRequired') || 'Host is required when obfs mode is set'));
                      }
                      return Promise.resolve();
                    },
                  }),
                ]}
              >
                <Input placeholder={t('listeners.obfsHostPlaceholder', 'www.example.com（混淆 SNI / Host）')} />
              </Form.Item>
            </>
          )}
        </>
      )}

      {sec('protocol') && protocol === 'vmess' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item name="alterId" label={t('listeners.alterId')} tooltip={fieldTip(t, 'listeners.alterIdHint')}>
            <InputNumber min={0} max={65535} style={{ width: '100%' }} placeholder="0" />
          </Form.Item>
        </>
      )}

      {sec('protocol') && protocol === 'vless' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item
            name="flow"
            label={t('listeners.flow')}
            tooltip={fieldTip(t, 'listeners.flowHint', 'xtls-rprx-vision requires TCP (raw). Cleared for ws/grpc/xhttp.')}
          >
            <Select
              allowClear
              disabled={!(transportLayer === 'raw' || transportLayer === 'tcp')}
              options={[{ value: 'xtls-rprx-vision', label: 'xtls-rprx-vision' }]}
            />
          </Form.Item>
                    <Form.Item
            name="decryption"
            label={t('listeners.decryption') || 'decryption (server)'}
            tooltip={fieldTip(t, 'listeners.decryptionHint', 'Server-side VLESS decryption written to the listener.')}
          >
            <Input.TextArea rows={2} placeholder="mlkem768x25519plus...." />
          </Form.Item>
          <Form.Item
            name="encryption"
            label={t('listeners.encryption') || 'encryption (client)'}
            tooltip={fieldTip(t, 'listeners.encryptionHint', 'Client-only; used in subscription export, not inbound YAML.')}
          >
            <Input.TextArea rows={2} placeholder={t('listeners.encryptionPlaceholder')} />
          </Form.Item>
        </>
      )}

      {sec('stream') && TRANSPORT_PROTOCOLS.has(protocol) && (
        <>
                {transportLayer === 'ws' && (
                  <>
                  <Form.Item name="ws-path" label={t('listeners.wsPath')} initialValue="/" tooltip={fieldTip(t, 'listeners.wsPathHint')} rules={[{ required: true }]}>
                    <Input placeholder="/" />
                  </Form.Item>
                  <Form.Item
                    name="ws_host"
                    label={t('listeners.wsHost') || 'WebSocket Host'}
                    tooltip={fieldTip(t, 'listeners.wsHostHint') || 'Client Host header (CDN). Empty = use SNI / public host in subscription export.'}
                  >
                    <Input placeholder={t('listeners.wsHostPlaceholder') || 'cdn.example.com'} />
                  </Form.Item>
                  </>
                )}
                {transportLayer === 'grpc' && (
                  <>
                    <Form.Item name="grpc-service-name" label={t('listeners.grpcServiceName')} tooltip={fieldTip(t, 'listeners.grpcHint')} rules={[{ required: true }]}>
                      <Input placeholder="GunService" />
                    </Form.Item>
                    <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
                      {t('listeners.clientExportOnlyHint') || 'Below: client subscription only — not written to Mihomo inbound YAML.'}
                    </Text>
                    <Form.Item name="grpc-user-agent" label={t('listeners.grpcUserAgent')} tooltip={fieldTip(t, 'listeners.clientExportOnlyHint')}>
                      <Input placeholder="Go-http-client/1.1" />
                    </Form.Item>
                    <Form.Item name="ping-interval" label={t('listeners.pingInterval')} tooltip={fieldTip(t, 'listeners.clientExportOnlyHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
                    </Form.Item>
                    <Form.Item name="max-connections" label={t('listeners.maxConnections')} tooltip={fieldTip(t, 'listeners.clientExportOnlyHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
                    </Form.Item>
                    <Form.Item name="min-streams" label={t('listeners.minStreams')} tooltip={fieldTip(t, 'listeners.clientExportOnlyHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
                    </Form.Item>
                    <Form.Item name="max-streams" label={t('listeners.maxStreams')} tooltip={fieldTip(t, 'listeners.clientExportOnlyHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
                    </Form.Item>
                  </>
                )}
                {transportLayer === 'xhttp' && XHTTP_PROTOCOLS.has(protocol) && (
                  <>
                    <Form.Item name="xhttp_path" label={t('listeners.xhttpPath')} initialValue="/" rules={[{ required: true }]} tooltip={fieldTip(t, 'listeners.xhttp_pathHint')}>
                      <Input placeholder="/" />
                    </Form.Item>
                    <Form.Item name="xhttp_host" label={t('listeners.xhttpHost')} tooltip={fieldTip(t, 'listeners.xhttp_hostHint')}>
                      <Input placeholder="example.com" />
                    </Form.Item>
                    <Form.Item name="xhttp_mode" label={t('listeners.xhttpMode')} tooltip={fieldTip(t, 'listeners.xhttp_modeHint')}>
                      <Select allowClear options={['auto', 'stream-one', 'stream-up', 'packet-up'].map((v) => ({ value: v, label: v }))} />
                    </Form.Item>
                  </>
                )}
                {/* mKCP params (VMess): owned by transport_layer === 'mkcp' */}
                {transportLayer === 'mkcp' && MKCP_PROTOCOLS.has(protocol) && (
                  <Card size="small" title={t('listeners.sectionMkcp')} style={{ marginBottom: 16 }}>
                    <Form.Item name="mkcp_mtu" label="MTU" tooltip={fieldTip(t, 'listeners.mkcp_mtuHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="1350" />
                    </Form.Item>
                    <Form.Item name="mkcp_tti" label="TTI" tooltip={fieldTip(t, 'listeners.mkcp_ttiHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="50" />
                    </Form.Item>
                    <Form.Item name="mkcp_uplink" label={t('listeners.mkcpUplink')} tooltip={fieldTip(t, 'listeners.mkcp_uplinkHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} />
                    </Form.Item>
                    <Form.Item name="mkcp_downlink" label={t('listeners.mkcpDownlink')} tooltip={fieldTip(t, 'listeners.mkcp_downlinkHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} />
                    </Form.Item>
                    <Form.Item name="mkcp_congestion" label={t('listeners.mkcpCongestion')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.mkcp_congestionHint')}>
                      <Switch />
                    </Form.Item>
                    <Form.Item name="mkcp_write_buffer" label={t('listeners.mkcpWriteBuffer')} tooltip={fieldTip(t, 'listeners.mkcp_write_bufferHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} />
                    </Form.Item>
                    <Form.Item name="mkcp_read_buffer" label={t('listeners.mkcpReadBuffer')} tooltip={fieldTip(t, 'listeners.mkcp_read_bufferHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} />
                    </Form.Item>
                    <Form.Item name="mkcp_seed" label={t('listeners.mkcpSeed')} tooltip={fieldTip(t, 'listeners.mkcp_seedHint')}>
                      <Input />
                    </Form.Item>
                    <Form.Item name="mkcp_header" label={t('listeners.mkcpHeader')} tooltip={fieldTip(t, 'listeners.mkcp_headerHint')}>
                      <Select allowClear options={['none', 'srtp', 'utp', 'wechat-video', 'dtls', 'wireguard'].map((v) => ({ value: v, label: v }))} />
                    </Form.Item>
                  </Card>
                )}
                {/* Mekya params (VMess): owned by transport_layer === 'mekya' */}
                {transportLayer === 'mekya' && MEKYA_PROTOCOLS.has(protocol) && (
                  <Card size="small" title={t('listeners.sectionMekya')} style={{ marginBottom: 16 }}>
                    <Form.Item name="mekya_url" label={t('listeners.mekyaUrl')} tooltip={fieldTip(t, 'listeners.mekyaUrlHint')}>
                      <Input placeholder="https://example.com/mekya" />
                    </Form.Item>
                    <Form.Item name="mekya_max_write_delay" label={t('listeners.mekyaMaxWriteDelay')} tooltip={fieldTip(t, 'listeners.mekyaMaxWriteDelayHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} />
                    </Form.Item>
                    <Form.Item name="mekya_max_request_size" label={t('listeners.mekyaMaxRequestSize')} tooltip={fieldTip(t, 'listeners.mekyaMaxRequestSizeHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} />
                    </Form.Item>
                    <Form.Item name="mekya_max_write_size" label={t('listeners.mekyaMaxWriteSize')} tooltip={fieldTip(t, 'listeners.mekyaMaxWriteSizeHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="10485760" />
                    </Form.Item>
                    <Form.Item name="mekya_max_write_duration_ms" label={t('listeners.mekyaMaxWriteDuration')} tooltip={fieldTip(t, 'listeners.mekyaMaxWriteDurationHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="5000" />
                    </Form.Item>
                    <Form.Item name="mekya_max_simultaneous_write_connection" label={t('listeners.mekyaMaxSimultaneous')} tooltip={fieldTip(t, 'listeners.mekyaMaxSimultaneousHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="128" />
                    </Form.Item>
                    <Form.Item name="mekya_packet_writing_buffer" label={t('listeners.mekyaPacketBuffer')} tooltip={fieldTip(t, 'listeners.mekyaPacketBufferHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="65536" />
                    </Form.Item>
                    <Form.Item name="mekya-polling-interval-initial" label={t('listeners.mekyaPollingInterval')} tooltip={fieldTip(t, 'listeners.mekya_polling_interval_initialHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} />
                    </Form.Item>
                    <Form.Item name="mekya-h2-pool-size" label={t('listeners.mekyaH2PoolSize')} tooltip={fieldTip(t, 'listeners.mekya_h2_pool_sizeHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} />
                    </Form.Item>
                    <Divider titlePlacement="start" plain style={{ marginTop: 8 }}>{t('listeners.mekyaKcpSection')}</Divider>
                    <Form.Item name="mekya_kcp_mtu" label="MTU" tooltip={fieldTip(t, 'listeners.mekya_kcp_mtuHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="1350" />
                    </Form.Item>
                    <Form.Item name="mekya_kcp_tti" label="TTI" tooltip={fieldTip(t, 'listeners.mekya_kcp_ttiHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="15" />
                    </Form.Item>
                    <Form.Item name="mekya_kcp_uplink" label={t('listeners.mkcpUplink')} tooltip={fieldTip(t, 'listeners.mekya_kcp_uplinkHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="40" />
                    </Form.Item>
                    <Form.Item name="mekya_kcp_downlink" label={t('listeners.mkcpDownlink')} tooltip={fieldTip(t, 'listeners.mekya_kcp_downlinkHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="2000" />
                    </Form.Item>
                    <Form.Item name="mekya_kcp_congestion" label={t('listeners.mkcpCongestion')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.mekya_kcp_congestionHint')}>
                      <Switch />
                    </Form.Item>
                    <Form.Item name="mekya_kcp_write_buffer" label={t('listeners.mkcpWriteBuffer')} tooltip={fieldTip(t, 'listeners.mekya_kcp_write_bufferHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="67108864" />
                    </Form.Item>
                    <Form.Item name="mekya_kcp_read_buffer" label={t('listeners.mkcpReadBuffer')} tooltip={fieldTip(t, 'listeners.mekya_kcp_read_bufferHint')}>
                      <InputNumber min={0} style={{ width: '100%' }} placeholder="67108864" />
                    </Form.Item>
                    <Form.Item name="mekya_kcp_seed" label={t('listeners.mkcpSeed')} tooltip={fieldTip(t, 'listeners.mkcp_seedHint')}>
                      <Input />
                    </Form.Item>
                    <Form.Item name="mekya_kcp_header" label={t('listeners.mkcpHeader')} tooltip={fieldTip(t, 'listeners.mkcp_headerHint')}>
                      <Select allowClear options={['none', 'srtp', 'utp', 'wechat-video', 'dtls', 'wireguard'].map((v) => ({ value: v, label: v }))} />
                    </Form.Item>
                  </Card>
                )}
        </>
      )}

      {sec('protocol') && protocol === 'trojan' && (
        <EnableSection name="ss_option_enabled" label={t('listeners.sectionSSOption')}>
          <Form.Item name="ss_option_method" label={t('listeners.ssOptionMethod')} tooltip={fieldTip(t, 'listeners.ss_option_methodHint')}>
            <Select
              allowClear
              options={SS_CIPHERS.filter((c) => !c.startsWith('2022')).map((c) => ({ value: c, label: c }))}
            />
          </Form.Item>
          <Form.Item name="ss_option_password" label={t('listeners.ssOptionPassword')} tooltip={fieldTip(t, 'listeners.ss_option_passwordHint')}>
            <Input.Password />
          </Form.Item>
        </EnableSection>
      )}

      {sec('protocol') && protocol === 'hysteria2' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item name="up"label={t('listeners.up')} tooltip={fieldTip(t, 'listeners.bandwidthHint')}>
            <Input placeholder="100 Mbps" />
          </Form.Item>
          <Form.Item name="down" label={t('listeners.down')} tooltip={fieldTip(t, 'listeners.bandwidthHint')}>
            <Input placeholder="100 Mbps" />
          </Form.Item>
          <Form.Item name="ignore-client-bandwidth" label={t('listeners.ignoreClientBandwidth')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.ignore-client-bandwidthHint')}>
            <Switch />
          </Form.Item>
          <Form.Item name="masquerade" label={t('listeners.masquerade')} tooltip={fieldTip(t, 'listeners.masqueradeHint')}>
            <Input placeholder="https://www.example.com" />
          </Form.Item>
          <Form.Item name="alpn" label={t('listeners.alpn')} tooltip={fieldTip(t, 'listeners.alpnHint')}>
            <Select mode="tags" placeholder="h3" tokenSeparators={[',']} />
          </Form.Item>
          <Form.Item name="bbr-profile" label={t('listeners.bbrProfile')} tooltip={fieldTip(t, 'listeners.bbr-profileHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="max-idle-time" label={t('listeners.maxIdleTime')} tooltip={fieldTip(t, 'listeners.max-idle-timeHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="cwnd" label={t('listeners.cwnd')} tooltip={fieldTip(t, 'listeners.cwndHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="udp-mtu" label={t('listeners.udpMtu')} tooltip={fieldTip(t, 'listeners.udpMtuHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="initial-stream-receive-window" label={t('listeners.initialStreamReceiveWindow')} tooltip={fieldTip(t, 'listeners.quicWindowHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="max-stream-receive-window" label={t('listeners.maxStreamReceiveWindow')} tooltip={fieldTip(t, 'listeners.quicWindowHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="initial-connection-receive-window" label={t('listeners.initialConnectionReceiveWindow')} tooltip={fieldTip(t, 'listeners.quicWindowHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="max-connection-receive-window" label={t('listeners.maxConnectionReceiveWindow')} tooltip={fieldTip(t, 'listeners.quicWindowHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
        </>
      )}

      {sec('protocol') && protocol === 'hysteria2-realm' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Alert type="info" showIcon style={{ marginBottom: 12 }} title={t('listeners.realmServerHint')} />
          <Form.Item name="token" label={t('listeners.token')} rules={[{ required: true, whitespace: true }]} tooltip={fieldTip(t, 'listeners.realmTokenHint')}>
            <Input.Password />
          </Form.Item>
          <Form.Item name="max-realms" label={t('listeners.maxRealms')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="max-realms-per-ip" label={t('listeners.maxRealmsPerIp')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="trusted-proxy-header" label={t('listeners.trustedProxyHeader')}>
            <Input />
          </Form.Item>
          <Form.Item name="realm-name-pattern" label={t('listeners.realmNamePattern')}>
            <Input />
          </Form.Item>
          <Form.Item name="alpn" label={t('listeners.alpn')}>
            <Select mode="tags" tokenSeparators={[',']} />
          </Form.Item>
        </>
      )}

      {sec('protocol') && protocol === 'tunnel' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Alert type="info" showIcon style={{ marginBottom: 12 }} title={t('listeners.tunnelHint')} />
          <Form.Item name="network" label={t('listeners.network')} initialValue={['tcp', 'udp']} rules={[{ required: true }]}>
            <Select mode="multiple" options={['tcp', 'udp'].map((v) => ({ value: v, label: v }))} />
          </Form.Item>
          <Form.Item name="target" label={t('listeners.tunnelTarget')} rules={[{ required: true, whitespace: true }]} tooltip={fieldTip(t, 'listeners.tunnelTargetHint')}>
            <Input placeholder="127.0.0.1:8080" />
          </Form.Item>
        </>
      )}

      {sec('protocol') && (protocol === 'tuic' || protocol === 'tuic-v4' || protocol === 'tuic-v5') && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          {(protocol === 'tuic-v4') && (
            <Form.Item name="token" label={t('listeners.token')} tooltip={fieldTip(t, 'listeners.tokenHint')}>
              <Input placeholder={t('listeners.tokenPlaceholder')} />
            </Form.Item>
          )}
          <Form.Item name="congestion-controller" label={t('listeners.congestionController')} tooltip={fieldTip(t, 'listeners.congestion-controllerHint')}>
            <Select allowClear options={['bbr', 'cubic', 'new_reno'].map((v) => ({ value: v, label: v }))} />
          </Form.Item>
          <Form.Item name="alpn" label={t('listeners.alpn')} tooltip={fieldTip(t, 'listeners.alpnHint')}>
            <Select mode="tags" placeholder="h3" tokenSeparators={[',']} />
          </Form.Item>
          <Form.Item name="max-idle-time" label={t('listeners.maxIdleTime')} tooltip={fieldTip(t, 'listeners.max-idle-timeHint')}>
            <InputNumber min={0} style={{ width: '100%' }} placeholder="15000" />
          </Form.Item>
          <Form.Item name="authentication-timeout" label={t('listeners.authenticationTimeout')} tooltip={fieldTip(t, 'listeners.authentication-timeoutHint')}>
            <InputNumber min={0} style={{ width: '100%' }} placeholder="1000" />
          </Form.Item>
          <Form.Item name="max-udp-relay-packet-size" label={t('listeners.maxUdpRelayPacketSize')} tooltip={fieldTip(t, 'listeners.max-udp-relay-packet-sizeHint')}>
            <InputNumber min={0} style={{ width: '100%' }} placeholder="1500" />
          </Form.Item>
          <Form.Item name="cwnd" label={t('listeners.cwnd')} tooltip={fieldTip(t, 'listeners.cwndHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="bbr-profile" label={t('listeners.bbrProfile')} tooltip={fieldTip(t, 'listeners.bbr-profileHint')}>
            <Input />
          </Form.Item>
        </>
      )}

      {sec('protocol') && protocol === 'shadowquic' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item name="alpn" label={t('listeners.alpn')} tooltip={fieldTip(t, 'listeners.alpnHint')}>
            <Select mode="tags" placeholder="h3" tokenSeparators={[',']} />
          </Form.Item>
          <Form.Item name="congestion-controller" label={t('listeners.congestionController')} initialValue="cubic" tooltip={fieldTip(t, 'listeners.congestion-controllerHint')}>
            <Select allowClear options={['cubic', 'new_reno', 'bbr'].map((v) => ({ value: v, label: v }))} />
          </Form.Item>
          <Form.Item name="zero-rtt" label={t('listeners.zeroRtt')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.zero-rttHint')}>
            <Switch />
          </Form.Item>
          <Form.Item name="up" label={t('listeners.up')} tooltip={fieldTip(t, 'listeners.upHint')}>
            <Input placeholder="100 Mbps" />
          </Form.Item>
          <Form.Item name="down" label={t('listeners.down')} tooltip={fieldTip(t, 'listeners.downHint')}>
            <Input placeholder="100 Mbps" />
          </Form.Item>
          <Form.Item name="ignore-client-bandwidth" label={t('listeners.ignoreClientBandwidth')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.ignore-client-bandwidthHint')}>
            <Switch />
          </Form.Item>
          <Form.Item name="max-idle-time" label={t('listeners.maxIdleTime')} tooltip={fieldTip(t, 'listeners.max-idle-timeHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="cwnd" label={t('listeners.cwnd')} tooltip={fieldTip(t, 'listeners.cwndHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="bbr-profile" label={t('listeners.bbrProfile')} tooltip={fieldTip(t, 'listeners.bbr-profileHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="quic-versions" label={t('listeners.quicVersions')} tooltip={fieldTip(t, 'listeners.quic-versionsHint')}>
            <Select mode="tags" tokenSeparators={[',']} />
          </Form.Item>
          <Form.Item name="max-datagram-frame-size" label={t('listeners.shadowquicMaxDatagramFrameSize', 'Max datagram frame size')} tooltip={fieldTip(t, 'listeners.max-datagram-frame-sizeHint')}>
            <InputNumber min={0} style={{ width: '100%' }} placeholder="1400" />
          </Form.Item>
          <Form.Item name="recv-window-conn" label={t('listeners.shadowquicRecvWindowConn', 'Recv window conn')} tooltip={fieldTip(t, 'listeners.recv-window-connHint')}>
            <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
          </Form.Item>
          <Form.Item name="recv-window" label={t('listeners.shadowquicRecvWindow', 'Recv window')} tooltip={fieldTip(t, 'listeners.recv-windowHint')}>
            <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
          </Form.Item>
          <Form.Item name="disable-mtu-discovery" label={t('listeners.shadowquicDisableMtuDiscovery', 'Disable MTU discovery')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.disable-mtu-discoveryHint')}>
            <Switch />
          </Form.Item>
        </>
      )}

      {sec('protocol') && protocol === 'anytls' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item name="padding-scheme" label={t('listeners.paddingScheme')} tooltip={fieldTip(t, 'listeners.padding-schemeHint')}>
            <Input.TextArea rows={2} />
          </Form.Item>
        </>
      )}

      {sec('protocol') && protocol === 'mieru' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item name="traffic-pattern" label={t('listeners.trafficPattern')} tooltip={fieldTip(t, 'listeners.traffic-patternHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="user-hint-is-mandatory" label={t('listeners.userHintMandatory')} valuePropName="checked" tooltip={t('listeners.userHintMandatoryHint')}>
            <Switch />
          </Form.Item>
          <Form.Item name="tcp-idle-timeout" label={t('listeners.tcpIdleTimeout')} tooltip={fieldTip(t, 'listeners.tcpIdleTimeoutHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
        </>
      )}

      {/* Hysteria2 QUIC obfuscation — Transport tab */}
      {sec('stream') && protocol === 'hysteria2' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 12 }}
            title={t('listeners.hy2TransportHint', 'Hysteria2 固定运行于 QUIC（UDP）传输，不支持 WS / gRPC / XHTTP。此页配置 QUIC 混淆（obfs）参数；服务端与客户端必须保持一致。')}
          />
          <Form.Item name="obfs" label={t('listeners.obfs')} tooltip={fieldTip(t, 'listeners.obfsHint')}>
            <Select allowClear options={[{ value: 'salamander', label: 'salamander' }, { value: 'gecko', label: 'gecko' }, { value: 'webrtc', label: 'webrtc' }]} placeholder={t('listeners.obfsDisabledPlaceholder', '不启用')} />
          </Form.Item>
          {hy2Obfs === 'webrtc' && (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 12 }}
              title={t('listeners.hy2WebRTCCoreHint', 'webrtc 混淆需要 mihomo Alpha 核心；客户端握手问题在 Alpha 65f9593 修复，请使用包含该修复的 Alpha 核心。sing-box、Surge、Loon 与 Shadowrocket 订阅会跳过 webrtc 节点。')}
            />
          )}
          {hy2Obfs && (
            <>
              <Form.Item
                name="obfs-password"
                label={t('listeners.obfsPassword')}
                tooltip={fieldTip(t, 'listeners.obfs-passwordHint')}
                rules={[{ required: true, whitespace: true, message: t('listeners.obfsPasswordRequired', '启用 obfs 时核心要求填写 obfs-password') }]}
              >
                <Input.Password />
              </Form.Item>
              {hy2Obfs === 'gecko' && (
                <>
                  <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
                    {t('listeners.obfsPacketSizeHint')}
                  </Text>
                  <Form.Item name="obfs-min-packet-size" label={t('listeners.obfsMinPacketSize')} tooltip={fieldTip(t, 'listeners.obfsPacketSizeHint')}>
                    <InputNumber min={1} precision={0} style={{ width: '100%' }} />
                  </Form.Item>
                  <Form.Item
                    name="obfs-max-packet-size"
                    label={t('listeners.obfsMaxPacketSize')}
                    dependencies={['obfs-min-packet-size']}
                    tooltip={fieldTip(t, 'listeners.obfsPacketSizeHint')}
                    rules={[
                      ({ getFieldValue }) => ({
                        validator(_, value) {
                          const min = Number(getFieldValue('obfs-min-packet-size'));
                          if (!value || !min || Number(value) >= min) return Promise.resolve();
                          return Promise.reject(new Error(t('listeners.obfsPacketRange')));
                        },
                      }),
                    ]}
                  >
                    <InputNumber min={1} precision={0} style={{ width: '100%' }} />
                  </Form.Item>
                </>
              )}
            </>
          )}
        </>
      )}

      {/* Mieru transport — TCP or UDP */}
      {sec('stream') && protocol === 'mieru' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          <Form.Item name="transport" label={t('listeners.transport')} initialValue="TCP" rules={[{ required: true }]} tooltip={fieldTip(t, 'listeners.transportHint')}>
            <Select options={[{ value: 'TCP', label: 'TCP' }, { value: 'UDP', label: 'UDP' }]} />
          </Form.Item>
          <Alert
            type="info"
            showIcon
            title={t('listeners.mieruTransportHint', 'Mieru 入站原生支持 TCP 或 UDP 传输（字段 transport），不支持 WebSocket / gRPC / XHTTP 传输层；切换后客户端订阅链接的 transport 参数同步更新。')}
          />
        </>
      )}

      {sec('protocol') && protocol === 'sudoku' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionProtocol')}</Divider>
          <Form.Item
            name="sudoku_version"
            label={t('listeners.sudokuVersion')}
            tooltip={t('listeners.sudokuVersionHint')}
          >
            <Radio.Group
              optionType="button"
              buttonStyle="solid"
              onChange={(e) => { void changeSudokuVersion(e.target.value); }}
              options={[
                { value: 'v1', label: 'v1' },
                { value: 'v2', label: t('listeners.sudokuV2Label') },
              ]}
            />
          </Form.Item>
          <Form.Item
            name="key"
            label={t('listeners.sudokuKey', 'Sudoku 密钥')}
            tooltip={sudokuVersion === 'v2'
              ? t('listeners.sudokuV2ServerKeyHint')
              : t('listeners.sudokuKeyHint')}
            rules={[{ required: true, message: t('listeners.sudokuKeyRequired') }]}
          >
            <Input.Password addonAfter={<Button type="link" size="small" onClick={() => { void genSudokuServerKey(); }}>{t('common.generate') || 'Generate'}</Button>} />
          </Form.Item>
          {sudokuVersion === 'v2' ? (
            <Form.List
              name="sudoku_users"
              rules={[{
                validator: async (_, value) => {
                  if (!Array.isArray(value) || value.length === 0 || !value.some((r: any) => String(r?.key || '').trim())) {
                    return Promise.reject(new Error(t('listeners.sudokuUsersRequired')));
                  }
                  return Promise.resolve();
                },
              }]}
            >
              {(fields, { add, remove }, { errors }) => (
                <>
                  <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
                    {t('listeners.sudokuV2UsersHint')}
                  </Text>
                  {fields.map((field) => (
                    <Space key={field.key} align="baseline" style={{ display: 'flex', marginBottom: 8 }}>
                      <Form.Item {...field} name={[field.name, 'alias']}>
                        <Input placeholder={t('listeners.sudokuUserAlias')} style={{ width: 220 }} />
                      </Form.Item>
                      <Form.Item
                        {...field}
                        name={[field.name, 'key']}
                        rules={[{ required: true, message: t('listeners.sudokuUserKeyRequired') }]}
                      >
                        <Input.Password placeholder={t('listeners.sudokuUserKey')} style={{ width: 320 }} />
                      </Form.Item>
                      <IconRemoveField onClick={() => remove(field.name)} />
                    </Space>
                  ))}
                  <Form.Item>
                    <Button type="dashed" onClick={() => { void addSudokuUser(add); }} block icon={<IconAddField />}>
                      {t('listeners.sudokuAddUser')}
                    </Button>
                  </Form.Item>
                  <Form.ErrorList errors={errors} />
                </>
              )}
            </Form.List>
          ) : null}
          <Form.Item name="padding-rate" label={t('listeners.sudokuPaddingRate')} tooltip={t('listeners.sudokuPaddingRateHint')}>
            <InputNumber min={0} max={1} step={0.05} style={{ width: '100%' }} placeholder="0" />
          </Form.Item>
          {sudokuVersion !== 'v2' && (
            <>
              <Form.Item name="aead-method" label={t('listeners.aeadMethod')} tooltip={fieldTip(t, 'listeners.aead-methodHint')}>
                <Select
                  allowClear
                  placeholder="chacha20-poly1305"
                  options={['chacha20-poly1305', 'aes-128-gcm', 'none'].map((v) => ({ value: v, label: v }))}
                />
              </Form.Item>
              <Form.Item name="table-type" label={t('listeners.tableType')} tooltip={t('listeners.sudokuTableTypeHint')}>
                <Select
                  allowClear
                  placeholder="prefer_entropy"
                  options={['prefer_ascii', 'prefer_entropy', 'up_ascii_down_entropy', 'up_entropy_down_ascii'].map((v) => ({ value: v, label: v }))}
                />
              </Form.Item>
              <Form.Item name="custom-table" label={t('listeners.customTable')} tooltip={t('listeners.sudokuCustomTableHint')}>
                <Input placeholder="xpxvvpvv" />
              </Form.Item>
              <Form.Item name="custom-tables" label={t('listeners.customTables')} tooltip={t('listeners.sudokuCustomTablesHint')}>
                <Input.TextArea rows={2} placeholder="xpxvvpvv\nvxpvxvvp" />
              </Form.Item>
              <Form.Item name="handshake-timeout" label={t('listeners.handshakeTimeout')} tooltip={fieldTip(t, 'listeners.handshake-timeoutHint')}>
                <InputNumber min={0} precision={0} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="enable-pure-downlink" label={t('listeners.enablePureDownlink')} valuePropName="checked" tooltip={t('listeners.sudokuPureDownlinkHint')}>
                <Switch />
              </Form.Item>
            </>
          )}
        </>
      )}

      {/* Sudoku network / HTTPMask — Transport tab */}
      {sec('stream') && protocol === 'sudoku' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 12 }}
            title={sudokuVersion === 'v2'
              ? t('listeners.sudokuV2TransportHint')
              : t('listeners.sudokuTransportHint')}
          />
          {sudokuVersion === 'v2' && (
            <Form.Item
              name="udp-mode"
              label={t('listeners.sudokuUdpMode')}
              initialValue="on"
              tooltip={t('listeners.sudokuUdpModeHint')}
            >
              <Select options={['on', 'off', 'force'].map((v) => ({ value: v, label: v }))} />
            </Form.Item>
          )}
          <EnableSection name="httpmask_enabled" label={t('listeners.sectionHttpmask')} hint={sudokuVersion === 'v2'
            ? t('listeners.sudokuV2HttpmaskBlockHint')
            : t('listeners.httpmaskBlockHint')}>
            <Form.Item name="httpmask_disable" label={t('listeners.httpmaskDisable')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.httpmask_disableHint')}>
              <Switch />
            </Form.Item>
            {sudokuVersion !== 'v2' && !httpmaskDisable && (
              <>
                <Form.Item name="httpmask_mode" label={t('listeners.httpmaskMode')} tooltip={fieldTip(t, 'listeners.httpmask_modeHint')}>
                  <Select
                    allowClear
                    options={['legacy', 'stream', 'poll', 'auto', 'ws'].map((v) => ({ value: v, label: v }))}
                    placeholder="legacy"
                  />
                </Form.Item>
                {httpmaskMode && ['stream', 'poll', 'auto', 'ws'].includes(httpmaskMode) && (
                  <Alert
                    type="info"
                    showIcon
                    style={{ marginBottom: 12 }}
                    title={t('listeners.httpmaskTunnelHint', 'stream / poll / auto / ws 属于 HTTP 隧道模式，支持经过 CDN 或反向代理；客户端订阅链接需同步使用该模式。')}
                  />
                )}
                <Form.Item name="httpmask_path_root" label={t('listeners.httpmaskPathRoot')} tooltip={fieldTip(t, 'listeners.httpmask_path_rootHint')}>
                  <Input placeholder="aabbcc" />
                </Form.Item>
              </>
            )}
          </EnableSection>
          <Form.Item name="fallback" label={t('listeners.sudokuFallback')} tooltip={t('listeners.sudokuFallbackHint')}>
            <Input placeholder="127.0.0.1:80" />
          </Form.Item>
        </>
      )}

      {sec('protocol') && (protocol === 'trusttunnel' || protocol === 'naive') && (
        <Alert
          type="info"
          showIcon
          title={
            protocol === 'trusttunnel'
              ? t('listeners.trusttunnelProtocolHint', 'TrustTunnel 基于 TLS / QUIC：证书与私钥在「安全」页签配置（必需），network（HTTP/2 或 HTTP/3）与 QUIC 拥塞控制参数在「传输」页签配置。')
              : t('listeners.naiveProtocolHint', 'Naive 的监听网络（tcp HTTPS / udp QUIC）及 QUIC 拥塞控制参数在「传输」页签配置；证书与私钥在「安全」页签配置（含 udp 时必需，留空自动生成自签）。')
          }
        />
      )}

      {sec('protocol') && protocol === 'tsubasa' && (
        <>
          <Alert type="info" showIcon title={t('listeners.tsubasaProtocolHint', 'Tsubasa v2 Streams 是 mihomo Alpha 的 UDP 流传输协议（需 Alpha 6d6c306d 及以后核心）。全部入站字段均可在此表单与「传输」页签配置，无需编辑高级 JSON。')} />
          <Divider titlePlacement="start" plain>{t('listeners.tsubasaCredentialsSection', '凭据')}</Divider>
          <Form.Item name="password" label={t('listeners.tsubasaSharedPassword', '共享密码')} tooltip={fieldTip(t, 'listeners.tsubasaSharedPasswordHint')}>
            <Input.Password />
          </Form.Item>
          <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
            {t('listeners.tsubasaUsersHint', 'users 为用户到密码的映射，可与共享密码并用；users 与 peers 合计不超过 64 条，密码不可重复。')}
          </Text>
          <Form.List name="tsubasa_users">
            {(fields, { add, remove }, { errors }) => (
              <>
                {fields.map((field) => (
                  <Space key={field.key} align="baseline" style={{ display: 'flex', marginBottom: 8 }}>
                    <Form.Item {...field} name={[field.name, 'username']}>
                      <Input placeholder={t('listeners.tsubasaUsernamePlaceholder', '用户名')} style={{ width: 180 }} />
                    </Form.Item>
                    <Form.Item {...field} name={[field.name, 'password']}>
                      <Input.Password placeholder={t('listeners.tsubasaPasswordPlaceholder', '密码')} style={{ width: 260 }} />
                    </Form.Item>
                    <IconRemoveField onClick={() => remove(field.name)} />
                  </Space>
                ))}
                <Form.Item>
                  <Button type="dashed" onClick={() => add({ username: '', password: '' })} block icon={<IconAddField />}>
                    {t('listeners.tsubasaAddUser', '添加用户')}
                  </Button>
                </Form.Item>
                <Form.ErrorList errors={errors} />
              </>
            )}
          </Form.List>
          <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
            {t('listeners.tsubasaRefuseHint', 'refuse 按用户名拒绝该用户的所有密码，停用原因不能为空。')}
          </Text>
          <Form.List name="tsubasa_refuse">
            {(fields, { add, remove }, { errors }) => (
              <>
                {fields.map((field) => (
                  <Space key={field.key} align="baseline" style={{ display: 'flex', marginBottom: 8 }}>
                    <Form.Item {...field} name={[field.name, 'username']}>
                      <Input placeholder={t('listeners.tsubasaUsernamePlaceholder', '用户名')} style={{ width: 180 }} />
                    </Form.Item>
                    <Form.Item {...field} name={[field.name, 'reason']}>
                      <Input placeholder={t('listeners.tsubasaReasonPlaceholder', '停用原因')} style={{ width: 260 }} />
                    </Form.Item>
                    <IconRemoveField onClick={() => remove(field.name)} />
                  </Space>
                ))}
                <Form.Item>
                  <Button type="dashed" onClick={() => add({ username: '', reason: '' })} block icon={<IconAddField />}>
                    {t('listeners.tsubasaAddRefuse', '添加拒绝条目')}
                  </Button>
                </Form.Item>
                <Form.ErrorList errors={errors} />
              </>
            )}
          </Form.List>
          <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
            {t('listeners.tsubasaPeersHint', 'peers 为同名用户追加密码以供轮换；条目内的 refuse 可单独停用旧密码。')}
          </Text>
          <Form.List name="tsubasa_peers">
            {(fields, { add, remove }, { errors }) => (
              <>
                {fields.map((field) => (
                  <Space key={field.key} align="baseline" style={{ display: 'flex', marginBottom: 8, flexWrap: 'wrap' }}>
                    <Form.Item {...field} name={[field.name, 'username']}>
                      <Input placeholder={t('listeners.tsubasaUsernamePlaceholder', '用户名')} style={{ width: 150 }} />
                    </Form.Item>
                    <Form.Item {...field} name={[field.name, 'password']}>
                      <Input.Password placeholder={t('listeners.tsubasaPasswordPlaceholder', '密码')} style={{ width: 200 }} />
                    </Form.Item>
                    <Form.Item {...field} name={[field.name, 'refuse']}>
                      <Input placeholder={t('listeners.tsubasaPeerReasonPlaceholder', '停用原因（可选）')} style={{ width: 200 }} />
                    </Form.Item>
                    <IconRemoveField onClick={() => remove(field.name)} />
                  </Space>
                ))}
                <Form.Item>
                  <Button type="dashed" onClick={() => add({ username: '', password: '', refuse: '' })} block icon={<IconAddField />}>
                    {t('listeners.tsubasaAddPeer', '添加凭据轮换条目')}
                  </Button>
                </Form.Item>
                <Form.ErrorList errors={errors} />
              </>
            )}
          </Form.List>

          <Divider titlePlacement="start" plain>{t('listeners.tsubasaWindowSection', '窗口与流控')}</Divider>
          <Form.Item name="idle" label={t('listeners.tsubasaIdle', '空闲超时')} tooltip={fieldTip(t, 'listeners.tsubasaIdleHint')}>
            <Input placeholder="2m" />
          </Form.Item>
          <Form.Item name="window" label={t('listeners.tsubasaWindow', '避让包长范围')} tooltip={fieldTip(t, 'listeners.tsubasaWindowHint')}>
            <Input placeholder="340-560" />
          </Form.Item>
          <Form.Item name="policy" label={t('listeners.tsubasaPolicy', '数据报策略')} tooltip={fieldTip(t, 'listeners.tsubasaPolicyHint')}>
            <Select allowClear options={['auto', 'padup', 'split'].map((v) => ({ value: v, label: v }))} />
          </Form.Item>
          <Form.Item name="mtu" label={t('listeners.tsubasaMtu', 'MTU')} tooltip={fieldTip(t, 'listeners.tsubasaMtuHint')}>
            <InputNumber min={508} max={65507} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="conn-window" label={t('listeners.tsubasaConnWindow', '连接接收窗口')} tooltip={fieldTip(t, 'listeners.tsubasaConnWindowHint')}>
            <Input placeholder="64M" />
          </Form.Item>
          <Form.Item name="stream-window" label={t('listeners.tsubasaStreamWindow', '单流接收窗口')} tooltip={fieldTip(t, 'listeners.tsubasaStreamWindowHint')}>
            <Input placeholder="16M" />
          </Form.Item>
          <Form.Item name="stream-send-buffer" label={t('listeners.tsubasaStreamSendBuffer', '单流发送缓冲')} tooltip={fieldTip(t, 'listeners.tsubasaStreamSendBufferHint')}>
            <Input placeholder="8M" />
          </Form.Item>
          <Form.Item name="max-rate" label={t('listeners.tsubasaMaxRate', '发送速率上限')} tooltip={fieldTip(t, 'listeners.tsubasaMaxRateHint')}>
            <Input placeholder="100M" />
          </Form.Item>

          <Divider titlePlacement="start" plain>{t('listeners.tsubasaObfsSection', '外观与混淆')}</Divider>
          <Form.Item name="obfs-prefix" label={t('listeners.tsubasaObfsPrefix', '混淆前缀')} tooltip={fieldTip(t, 'listeners.tsubasaObfsPrefixHint')}>
            <Select allowClear options={['none', 'tls'].map((v) => ({ value: v, label: v }))} />
          </Form.Item>
          <Form.Item name="look-site" label={t('listeners.tsubasaLookSite', '站点采样地址')} tooltip={fieldTip(t, 'listeners.tsubasaLookSiteHint')}>
            <Input placeholder="auto" />
          </Form.Item>
        </>
      )}

      {/* TrustTunnel network + QUIC parameters — Transport tab */}
      {sec('stream') && protocol === 'trusttunnel' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          <Form.Item name="network" label={t('listeners.network')} initialValue={['tcp', 'udp']} tooltip={fieldTip(t, 'listeners.networkHint')}>
            <Select mode="multiple" allowClear options={['tcp', 'udp'].map((v) => ({ value: v, label: v }))} placeholder="tcp, udp" />
          </Form.Item>
          <Alert
            type={networkHasUdp ? 'info' : 'warning'}
            showIcon
            style={{ marginBottom: 12 }}
            title={
              networkHasUdp
                ? t('listeners.ttNetworkBothHint', '当前 network 包含 udp：同时启用 HTTP/2（TCP）与 HTTP/3（QUIC），下方 QUIC 拥塞控制参数生效。')
                : t('listeners.ttNetworkTcpHint', '当前 network 仅含 tcp（或为空）：核心只启用 HTTP/2 模式；勾选 udp 后启用 HTTP/3 (QUIC) 与拥塞控制参数。')
            }
          />
          {networkHasUdp && (
            <>
              <Form.Item name="congestion-controller" label={t('listeners.congestionController')} tooltip={fieldTip(t, 'listeners.congestion-controllerHint')}>
                <Select allowClear options={['bbr', 'cubic', 'new_reno'].map((v) => ({ value: v, label: v }))} placeholder="bbr" />
              </Form.Item>
              {(watchCc === 'bbr' || watchCc === 'bbr_meta_v2') && (
                <Form.Item name="bbr-profile" label={t('listeners.bbrProfile')} tooltip={fieldTip(t, 'listeners.bbr-profileHint')}>
                  <Select allowClear options={['standard', 'conservative', 'aggressive'].map((v) => ({ value: v, label: v }))} placeholder="standard" />
                </Form.Item>
              )}
              <Form.Item name="cwnd" label={t('listeners.cwnd')} tooltip={fieldTip(t, 'listeners.cwndHint')}>
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
            </>
          )}
        </>
      )}

      {/* Naive network + QUIC parameters — Transport tab */}
      {sec('stream') && protocol === 'naive' && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          <Form.Item name="network" label={t('listeners.network')} initialValue={['tcp']} tooltip={fieldTip(t, 'listeners.naiveNetworkHint')}>
            <Select mode="multiple" allowClear options={['tcp', 'udp'].map((v) => ({ value: v, label: v }))} placeholder="tcp" />
          </Form.Item>
          <Alert
            type={networkHasUdp ? 'info' : 'warning'}
            showIcon
            style={{ marginBottom: 12 }}
            title={
              networkHasUdp
                ? t('listeners.naiveNetworkQuicHint', '已勾选 udp（QUIC / HTTP/3）：核心强制要求 certificate + private-key（在「安全」页签填写，留空保存时面板自动生成自签证书）。拥塞控制参数仅作用于 QUIC。')
                : t('listeners.naiveNetworkTcpOnlyHint', '当前仅监听 tcp（HTTP/2、HTTP/1.1，核心默认也为仅 tcp）：未填证书时以明文 HTTP/1.1 运行（仅限可信网络/前置反代），填写证书后启用 HTTPS。勾选 udp 可开启 QUIC 与拥塞控制参数。')
            }
          />
          {networkHasUdp && (
            <>
              <Form.Item name="congestion-controller" label={t('listeners.congestionController')} tooltip={fieldTip(t, 'listeners.naiveCongestionHint')}>
                <Select allowClear options={['cubic', 'new_reno', 'bbr_meta_v1', 'bbr_meta_v2', 'bbr'].map((v) => ({ value: v, label: v }))} placeholder="bbr" />
              </Form.Item>
              <Form.Item name="cwnd" label={t('listeners.cwnd')} tooltip={fieldTip(t, 'listeners.naiveCwndHint')}>
                <InputNumber min={0} style={{ width: '100%' }} placeholder="32" />
              </Form.Item>
              {(watchCc === 'bbr' || watchCc === 'bbr_meta_v2') && (
                <Form.Item name="bbr-profile" label={t('listeners.bbrProfile')} tooltip={fieldTip(t, 'listeners.naiveBbrProfileHint')}>
                  <Select allowClear options={['standard', 'conservative', 'aggressive'].map((v) => ({ value: v, label: v }))} placeholder="standard" />
                </Form.Item>
              )}
            </>
          )}
        </>
      )}

      {/* Protocols with a fixed native transport: explain instead of showing a blank tab */}
      {sec('stream') && FIXED_TRANSPORT_HINT_PROTOCOLS.has(protocol) && (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          <Alert
            type="info"
            showIcon
            title={
              protocol === 'tuic' || protocol === 'tuic-v4' || protocol === 'tuic-v5'
                ? t('listeners.fixedQuicTransportHint', 'TUIC 入站固定使用原生 QUIC（UDP）传输，不支持 WS / gRPC / XHTTP 等 TCP 传输层。拥塞控制算法、ALPN、空闲超时等参数在「协议」页签配置。')
                : protocol === 'shadowquic'
                  ? t('listeners.sqTransportHint', 'ShadowQUIC 入站固定基于 QUIC 传输（使用自身握手与 jls-upstream 伪装，无 TLS 证书字段），不支持 WS / gRPC / XHTTP。QUIC 版本、拥塞控制、ALPN 等在「协议」页签配置。')
                  : protocol === 'anytls'
                    ? t('listeners.anytlsTransportHint', 'AnyTLS 入站直接运行于 TLS 之上的自有流协议，不提供 WebSocket / gRPC / XHTTP 传输层切换。padding-scheme 在「协议」页签配置，TLS 证书与外层伪装在「安全」页签配置。')
                      : protocol === 'http'
                      ? t('listeners.httpTransportHint', 'HTTP 入站直接提供标准 HTTP 代理服务（TCP，可在「安全」页签配置证书升级为 HTTPS），不支持 WS / gRPC / XHTTP 隧道传输层。')
                      : protocol === 'mixed'
                        ? t('listeners.mixedTransportHint')
                        : protocol === 'tunnel'
                          ? t('listeners.tunnelTransportHint')
                          : protocol === 'hysteria2-realm'
                            ? t('listeners.realmTransportHint')
                      : protocol === 'tsubasa'
                        ? t('listeners.tsubasaTransportHint', 'Tsubasa v2 Streams 使用固定 UDP 流传输（需 mihomo Alpha 核心），同一端口承载 Streams TCP 与 UDP，并自动识别普通 UDP、obfs 与 QUIC 外观，不支持 WS / gRPC / XHTTP。凭据、窗口与混淆在「协议」页签配置；可靠性与 UDP 纠错在下方配置。')
                        : t('listeners.socksTransportHint', 'SOCKS 入站提供标准 SOCKS5 代理（TCP 连接代理；UDP associate 开关在「基础」页签），可选 TLS 证书在「安全」页签配置，不支持 WS / gRPC / XHTTP 隧道传输层。')
            }
          />
          {protocol === 'tsubasa' && (
            <div style={{ marginTop: 12 }}>
              <Divider titlePlacement="start" plain>{t('listeners.tsubasaReliabilitySection', '可靠性与重排')}</Divider>
              <Form.Item name="tail-repair" label={t('listeners.tsubasaTailRepair', '流尾修复')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.tsubasaTailRepairHint')}>
                <Switch />
              </Form.Item>
              <Form.Item name="reorder" label={t('listeners.tsubasaReorder', 'UDP 重排')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.tsubasaReorderHint')}>
                <Switch />
              </Form.Item>
              <Form.Item name="reorder-hold" label={t('listeners.tsubasaReorderHold', '重排等待时长')} tooltip={fieldTip(t, 'listeners.tsubasaReorderHoldHint')}>
                <Input placeholder="40ms" />
              </Form.Item>
              <Form.Item name="reorder-depth" label={t('listeners.tsubasaReorderDepth', '重排深度')} tooltip={fieldTip(t, 'listeners.tsubasaReorderDepthHint')}>
                <InputNumber min={0} max={65536} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="cc" label={t('listeners.tsubasaCc', '流内拥塞控制')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.tsubasaCcHint')}>
                <Switch />
              </Form.Item>

              <Divider titlePlacement="start" plain>{t('listeners.tsubasaFecSection', 'UDP 纠错')}</Divider>
              <Form.Item name="fec" label={t('listeners.tsubasaFec', 'UDP FEC')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.tsubasaFecHint')}>
                <Switch />
              </Form.Item>
              <Text type="secondary" style={{ display: 'block', marginBottom: 12 }}>
                {t('listeners.tsubasaFecNote', 'UDP 纠错需两端同时开启；下列分组纠错参数仅用于与旧版对端协商。')}
              </Text>
              <Form.Item name="fec-gen" label={t('listeners.tsubasaFecGen', '每组源包数')} tooltip={fieldTip(t, 'listeners.tsubasaFecGenHint')}>
                <InputNumber min={1} max={1024} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="fec-min" label={t('listeners.tsubasaFecMin', '最少修复包')} tooltip={fieldTip(t, 'listeners.tsubasaFecMinHint')}>
                <InputNumber min={0} max={1024} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="fec-max" label={t('listeners.tsubasaFecMax', '修复包上限')} tooltip={fieldTip(t, 'listeners.tsubasaFecMaxHint')}>
                <InputNumber min={0} max={1024} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="fec-flush" label={t('listeners.tsubasaFecFlush', '分组刷新等待')} tooltip={fieldTip(t, 'listeners.tsubasaFecFlushHint')}>
                <Input placeholder="25ms" />
              </Form.Item>
              <Form.Item name="fec-adapt" label={t('listeners.tsubasaFecAdapt', '冗余调整间隔')} tooltip={fieldTip(t, 'listeners.tsubasaFecAdaptHint')}>
                <Input placeholder="2s" />
              </Form.Item>
              <Form.Item name="fec-target" label={t('listeners.tsubasaFecTarget', '恢复后目标丢包率')} tooltip={fieldTip(t, 'listeners.tsubasaFecTargetHint')}>
                <InputNumber min={0.000001} max={0.999999} step={0.001} style={{ width: '100%' }} />
              </Form.Item>
              <Form.Item name="harq" label={t('listeners.tsubasaHarq', '额外修复包请求')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.tsubasaHarqHint')}>
                <Switch />
              </Form.Item>
            </div>
          )}
        </>
      )}

      {/* ---- TLS certificates (always-TLS protocols, or optional security_layer=tls) ---- */}
      {sec('security') && (
      <Form.Item noStyle shouldUpdate={(a, b) => a.security_layer !== b.security_layer}>
        {({ getFieldValue }) => {
          const layer = getFieldValue('security_layer');
          const visible =
            ALWAYS_TLS_PROTOCOLS.has(protocol) ||
            NAIVE_PROTOCOLS.has(protocol) ||
            (OPTIONAL_SECURITY_PROTOCOLS.has(protocol) && layer === 'tls');
          if (!visible) return null;
          return (
            <>
              <Divider titlePlacement="start" plain>{t('listeners.sectionTLS')}</Divider>
              <Space wrap style={{ marginBottom: 8 }}>
                <Button
                  size="small"
                  type="link"
                  disabled={!certInfo?.panel_self_signed}
                  title={t('listeners.clearSelfSignedHint')}
                  onClick={clearSelfSignedCert}
                >
                  {t('listeners.clearSelfSignedCert') || 'Clear self-signed cert'}
                </Button>
                <Button
                  size="small"
                  type="link"
                  onClick={() => {
                    setCertPrimary(String(form.getFieldValue('sni') || form.getFieldValue('public_host') || ''));
                    setCertModalOpen(true);
                  }}
                >
                  {t('listeners.genCustomSelfSigned') || 'Generate custom self-signed cert'}
                </Button>
              </Space>
              {certInfo?.valid && (
                <Text type="secondary" style={{ display: 'block', marginBottom: 8, fontSize: 12 }}>
                  {certInfo.common_name || '-'} · {certInfo.validity_days}d · {certInfo.panel_self_signed ? '3m-ui' : (certInfo.self_signed ? 'self-signed' : 'CA')}
                  {certInfo.dns_names?.length ? ` · SAN: ${certInfo.dns_names.join(', ')}` : ''}
                  {certInfo.ip_addresses?.length ? ` · IP: ${certInfo.ip_addresses.join(', ')}` : ''}
                </Text>
              )}
              <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
                {NAIVE_PROTOCOLS.has(protocol)
                  ? t('listeners.naiveTlsHint')
                  : ALWAYS_TLS_PROTOCOLS.has(protocol)
                    ? (t('listeners.tlsPairAutoHint') || 'Certificate + private-key required. Leave both empty → panel self-signed on save.')
                    : t('listeners.tlsPairHint')}
              </Text>
              <Form.Item name="certificate" label={t('listeners.certificate')} tooltip={fieldTip(t, 'listeners.certificateHint')}>
                <Input.TextArea rows={2} placeholder={ALWAYS_TLS_PROTOCOLS.has(protocol) ? 'auto' : './server.crt'} />
              </Form.Item>
              <Form.Item name="private-key" label={t('listeners.privateKey')} tooltip={fieldTip(t, 'listeners.private-keyHint')}>
                <Input.TextArea rows={2} placeholder={ALWAYS_TLS_PROTOCOLS.has(protocol) ? 'auto' : './server.key'} />
              </Form.Item>
              <Form.Item name="client-auth-type" label={t('listeners.clientAuthType')} tooltip={fieldTip(t, 'listeners.client_auth_typeHint')}>
                <Select
                  allowClear
                  options={['request', 'require-any', 'verify-if-given', 'require-and-verify'].map((v) => ({
                    value: v,
                    label: v,
                  }))}
                />
              </Form.Item>
              <Form.Item name="client-auth-cert" label={t('listeners.clientAuthCert')} tooltip={fieldTip(t, 'listeners.client_auth_certHint')}>
                <Input.TextArea rows={2} />
              </Form.Item>
              <Form.Item name="ech-key" label={t('listeners.echKey')} tooltip={fieldTip(t, 'listeners.ech_keyHint')}>
                <Input.TextArea rows={2} />
              </Form.Item>
              <Divider titlePlacement="start" plain>{t('listeners.diagClientSection')}</Divider>
              <Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>
                {t('listeners.diagClientHint')}
              </Text>
              <Form.Item
                name="diag_client_cert"
                label={t('listeners.diagClientCert')}
                tooltip={fieldTip(t, 'listeners.diag_client_certHint')}
                dependencies={['diag_client_key']}
                rules={[{
                  validator: async (_, value) => {
                    const other = form.getFieldValue('diag_client_key');
                    if (String(value || '').trim() !== '' && String(other || '').trim() === '') {
                      throw new Error(t('listeners.diagClientPairRequired'));
                    }
                  },
                }]}
              >
                <Input.TextArea rows={2} />
              </Form.Item>
              <Form.Item
                name="diag_client_key"
                label={t('listeners.diagClientKey')}
                tooltip={fieldTip(t, 'listeners.diag_client_keyHint')}
                dependencies={['diag_client_cert']}
                rules={[{
                  validator: async (_, value) => {
                    const other = form.getFieldValue('diag_client_cert');
                    if (String(value || '').trim() !== '' && String(other || '').trim() === '') {
                      throw new Error(t('listeners.diagClientPairRequired'));
                    }
                  },
                }]}
              >
                <Input.TextArea rows={2} />
              </Form.Item>
              {ALLOW_INSECURE_PROTOCOLS.has(protocol) && (
                <Form.Item
                  name="allow-insecure"
                  label={t('listeners.allowInsecure')}
                  valuePropName="checked"
                  tooltip={fieldTip(t, 'listeners.allowInsecureHint')}
                >
                  <Switch />
                </Form.Item>
              )}
            </>
          );
        }}
      </Form.Item>
      )}

      {/* ---- Reality ---- */}
      {sec('security') && REALITY_PROTOCOLS.has(protocol) && (
        <Form.Item noStyle shouldUpdate={(prev, cur) => prev.security_layer !== cur.security_layer}>
          {({ getFieldValue }) => getFieldValue('security_layer') === 'reality' ? <Card size="small" title={t('listeners.sectionReality')} style={{ marginBottom: 16 }}>
          <RealityTargetFields autoSelect={autoSelectReality} />
          <Form.Item name="reality_private_key" label={t('listeners.realityPrivateKey')} tooltip={fieldTip(t, 'listeners.reality_private_keyHint')}>
            <Input.Password placeholder="auto" addonAfter={<Button type="link" size="small" onClick={() => gen('reality')}>{t('common.generate') || 'Generate'}</Button>} />
          </Form.Item>
          <Form.Item name="reality_short_id" label={t('listeners.realityShortId')} tooltip={fieldTip(t, 'listeners.reality_short_idHint')}>
            <Select mode="tags" placeholder="auto" tokenSeparators={[',']} />
          </Form.Item>
          <Form.Item name="reality_server_names" label={t('listeners.realityServerNames')} tooltip={fieldTip(t, 'listeners.reality_server_namesHint')}>
            <Select mode="tags" placeholder="www.example.com" tokenSeparators={[',']} />
          </Form.Item>
          </Card> : null}
        </Form.Item>
      )}

      {/* ---- tlsmirror (VMess) ---- */}
      {sec('security') && TLSMIRROR_PROTOCOLS.has(protocol) && (
        <EnableSection
          name="tlsmirror_enabled"
          label={t('listeners.sectionTlsMirror') || 'TLS Mirror'}
          hint={t('listeners.tlsMirrorHint') || 'Advanced. Requires dest and primary-key; mutually exclusive with certificate TLS.'}
        >
          <Form.Item name="tlsmirror_dest" label={t('listeners.tlsMirrorDest') || 'Dest'} tooltip={fieldTip(t, 'listeners.tlsmirror_destHint')}>
            <Input placeholder="www.example.com:443" />
          </Form.Item>
          <Form.Item name="tlsmirror_primary_key" label={t('listeners.tlsMirrorPrimaryKey') || 'Primary key'} tooltip={fieldTip(t, 'listeners.tlsmirror_primary_keyHint')}>
            <Input.Password />
          </Form.Item>
          <Form.Item name="tlsmirror_proxy" label={t('listeners.tlsMirrorProxy') || 'Proxy'} tooltip={fieldTip(t, 'listeners.tlsmirror_proxyHint')}>
            <Input placeholder="DIRECT" />
          </Form.Item>
          <Form.Item
            name="tlsmirror_explicit_nonce_ciphersuites"
            label={t('listeners.tlsMirrorCipherSuites') || 'Explicit nonce cipher suites'}
            tooltip={fieldTip(t, 'listeners.tlsMirrorCipherSuitesHint')}
          >
            <Select
              mode="tags"
              tokenSeparators={[',', ' ']}
              placeholder="156, 157, 49195, …"
              style={{ width: '100%' }}
            />
          </Form.Item>
          <Form.Item
            name="tlsmirror_defer_base_ns"
            label={t('listeners.tlsMirrorDeferBase') || 'Defer write base (ns)'}
            tooltip={fieldTip(t, 'listeners.tlsMirrorDeferBaseHint')}
          >
            <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
          </Form.Item>
          <Form.Item
            name="tlsmirror_defer_random_ns"
            label={t('listeners.tlsMirrorDeferRandom') || 'Defer write random max (ns)'}
            tooltip={fieldTip(t, 'listeners.tlsMirrorDeferRandomHint')}
          >
            <InputNumber min={0} style={{ width: '100%' }} placeholder="0" />
          </Form.Item>
          <Form.Item
            name="tlsmirror_padding_enabled"
            label={t('listeners.tlsMirrorPadding') || 'Transport layer padding'}
            valuePropName="checked"
            tooltip={fieldTip(t, 'listeners.tlsMirrorPaddingHint')}
          >
            <Switch />
          </Form.Item>
          <Form.Item
            name="tlsmirror_enrolment_outbound"
            label={t('listeners.tlsMirrorEnrolment') || 'Enrolment primary ingress outbound'}
            tooltip={fieldTip(t, 'listeners.tlsMirrorEnrolmentHint')}
          >
            <Input placeholder="" />
          </Form.Item>
          <Form.Item
            name="tlsmirror_sequence_watermarking"
            label={t('listeners.tlsMirrorWatermark') || 'Sequence watermarking'}
            valuePropName="checked"
            tooltip={fieldTip(t, 'listeners.tlsMirrorWatermarkHint')}
          >
            <Switch />
          </Form.Item>
        </EnableSection>
      )}

      {/* ---- simple-obfs (SS) ---- */}
      {sec('stream') && SIMPLE_OBFS_PROTOCOLS.has(protocol) && (() => {
        // Client export priority in converter/client.go: applySSPluginWrappers
        // runs after simple-obfs and overrides p["plugin"] in order kcptun >
        // shadow-tls > restls > jls; simple-obfs maps to plugin: obfs first.
        const ssPlugins = [
          kcpTunEnabled ? 'kcptun' : '',
          shadowTlsOn ? 'shadow-tls' : '',
          resTlsOn ? 'restls' : '',
          jlsOn ? 'jls' : '',
          ssSimpleObfsEnabled ? 'obfs' : '',
        ].filter(Boolean);
        return (
        <>
          <Divider titlePlacement="start" plain>{t('listeners.sectionTransport')}</Divider>
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 12 }}
            title={t('listeners.ssFixedTransportHint', 'Shadowsocks 原生基于 TCP（及可选 UDP）传输，不支持 WS / gRPC / XHTTP 传输层。此页配置 simple-obfs 混淆、KCP Tun 与 mux-option。')}
          />
          {ssPlugins.length > 1 && (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 12 }}
              title={t('listeners.ssPluginConflictTitle', '同时开启了多个 SS 传输包装/混淆，客户端只会导出其中一个 plugin')}
              description={t('listeners.ssPluginConflictDesc', '当前客户端订阅生效的 plugin 为') + ` ${ssPlugins[0]}，` + t('listeners.ssPluginConflictRest', '以下已开启项在客户端导出中被覆盖：') + `${ssPlugins.slice(1).join(', ')}。` + t('listeners.ssPluginConflictAdvice', '客户端与服务端插件不一致会导致无法连接，建议只开启一种传输包装。')}
            />
          )}
          <EnableSection name="simple_obfs_enabled" label={t('listeners.sectionSimpleObfs')}>
          <Form.Item name="simple_obfs_mode" label={t('listeners.simpleObfsMode')} tooltip={fieldTip(t, 'listeners.simple_obfs_modeHint')}>
            <Select options={[{ value: 'http', label: 'http' }, { value: 'tls', label: 'tls' }]} />
          </Form.Item>
        </EnableSection>
        </>
        );
      })()}

      {/* ---- shadow-tls ---- */}
      {sec('security') && WRAPPER_TLS_PROTOCOLS.has(protocol) && (
        <EnableSection
          name="shadow_tls_enabled"
          label={t('listeners.sectionShadowTLS')}
          hint={t('listeners.shadowTlsHint')}
        >
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 8 }}
            title={t('listeners.shadowTlsLoonHint') || 'Loon only supports ShadowTLS on Shadowsocks listeners. VMess, VLESS and other protocols do not implement those fields, so the Loon export skips the node instead of producing one that cannot connect. Surge and Quantumult X have no ShadowTLS field at all.'}
          />
          <Form.Item name="shadow_tls_version" label={t('listeners.shadowTlsVersion')} tooltip={fieldTip(t, 'listeners.shadow_tls_versionHint')}>
            <Select options={[1, 2, 3].map((v) => ({ value: v, label: `v${v}` }))} />
          </Form.Item>
          <Form.Item name="shadow_tls_password" label={t('listeners.shadowTlsPassword')} tooltip={fieldTip(t, 'listeners.shadowTlsPasswordHint')}>
            <Input.Password />
          </Form.Item>
          <Form.Item name="shadow_tls_handshake_dest" label={t('listeners.shadowTlsHandshakeDest')} tooltip={fieldTip(t, 'listeners.shadow_tls_handshake_destHint')}>
            <Input placeholder="www.example.com:443" />
          </Form.Item>
          <Form.Item name="shadow_tls_handshake_proxy" label={t('listeners.shadowTlsHandshakeProxy')} tooltip={fieldTip(t, 'listeners.shadow_tls_handshake_proxyHint')}>
            <Input />
          </Form.Item>
          <Form.List name="shadow_tls_users">
            {(fields, { add, remove }) => (
              <>
                <Text type="secondary">{t('listeners.shadowTlsUsers')} (v3)</Text>
                {fields.map((field) => (
                  <Space key={field.key} align="baseline" style={{ display: 'flex', marginBottom: 8 }}>
                    <Form.Item {...field} name={[field.name, 'name']} rules={[{ required: true }]}>
                      <Input placeholder={t('common.username')} />
                    </Form.Item>
                    <Form.Item {...field} name={[field.name, 'password']} rules={[{ required: true }]}>
                      <Input.Password placeholder={t('common.password')} />
                    </Form.Item>
                    <IconRemoveField onClick={() => remove(field.name)} />
                  </Space>
                ))}
                <Button type="dashed" onClick={() => add()} block icon={<IconAddField />}>
                  {t('listeners.addUser')}
                </Button>
              </>
            )}
          </Form.List>
        </EnableSection>
      )}

      {/* ---- res-tls ---- */}
      {sec('security') && WRAPPER_TLS_PROTOCOLS.has(protocol) && (
        <EnableSection name="res_tls_enabled" label={t('listeners.sectionResTLS')} hint={t('listeners.resTlsHint')}>
          <Form.Item name="res_tls_dest" label={t('listeners.resTlsDest')} tooltip={fieldTip(t, 'listeners.res_tls_destHint')}>
            <Input placeholder="www.example.com:443" />
          </Form.Item>
          <Form.Item name="res_tls_password" label={t('listeners.resTlsPassword')} tooltip={fieldTip(t, 'listeners.res_tls_passwordHint')}>
            <Input.Password />
          </Form.Item>
          <Form.Item name="res_tls_restls_script" label={t('listeners.resTlsScript')} tooltip={fieldTip(t, 'listeners.res_tls_restls_scriptHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="res_tls_min_record_len" label={t('listeners.resTlsMinRecordLen')} tooltip={fieldTip(t, 'listeners.res_tls_min_record_lenHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="res_tls_proxy" label={t('listeners.resTlsProxy')} tooltip={fieldTip(t, 'listeners.res_tls_proxyHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="res_tls_rate_limit" label={t('listeners.rateLimit')} tooltip={fieldTip(t, 'listeners.rateLimitHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
        </EnableSection>
      )}

      {/* ---- jls-config ---- */}
      {sec('security') && WRAPPER_TLS_PROTOCOLS.has(protocol) && (
        <EnableSection name="jls_enabled" label={t('listeners.sectionJLS')} hint={t('listeners.jlsHint')}>
          <Form.Item name="jls_dest" label={t('listeners.jlsDest')} tooltip={fieldTip(t, 'listeners.jls_destHint')}>
            <Input placeholder="www.example.com:443" />
          </Form.Item>
          <Form.Item name="jls_sni" label={t('listeners.jlsSni')} tooltip={fieldTip(t, 'listeners.jlsSniHint')}>
            <Input placeholder="www.example.com" />
          </Form.Item>
          <Form.Item name="jls_alpn" label={t('listeners.alpn')} tooltip={fieldTip(t, 'listeners.jls_alpnHint')}>
            <Select mode="tags" tokenSeparators={[',']} placeholder="h2, http/1.1" />
          </Form.Item>
          <Form.Item name="jls_proxy" label={t('listeners.jlsProxy')} tooltip={fieldTip(t, 'listeners.jls_proxyHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="jls_rate_limit" label={t('listeners.rateLimit')} tooltip={fieldTip(t, 'listeners.rateLimitHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.List name="jls_users">
            {(fields, { add, remove }) => (
              <>
                <Text type="secondary">{t('listeners.jlsUsers')}</Text>
                {fields.map((field) => (
                  <Space key={field.key} align="baseline" style={{ display: 'flex', marginBottom: 8 }}>
                    <Form.Item {...field} name={[field.name, 'username']} rules={[{ required: true }]}>
                      <Input placeholder={t('common.username')} />
                    </Form.Item>
                    <Form.Item {...field} name={[field.name, 'password']} rules={[{ required: true }]}>
                      <Input.Password placeholder={t('common.password')} />
                    </Form.Item>
                    <IconRemoveField onClick={() => remove(field.name)} />
                  </Space>
                ))}
                <Button type="dashed" onClick={() => add()} block icon={<IconAddField />}>
                  {t('listeners.addUser')}
                </Button>
              </>
            )}
          </Form.List>
        </EnableSection>
      )}

      {/* ---- mux-option ---- */}
      {sec('stream') && MUX_PROTOCOLS.has(protocol) && (
        <EnableSection name="mux_enabled" label={t('listeners.sectionMux')}>
          <Form.Item name="mux_padding" label={t('listeners.muxPadding')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.mux_paddingHint')}>
            <Switch />
          </Form.Item>
          <Form.Item name="mux_brutal_enabled" label={t('listeners.muxBrutal')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.mux_brutal_enabledHint')}>
            <Switch />
          </Form.Item>
          <Form.Item noStyle shouldUpdate={(p, c) => p.mux_brutal_enabled !== c.mux_brutal_enabled}>
            {({ getFieldValue }) =>
              getFieldValue('mux_brutal_enabled') ? (
                <>
                  <Form.Item name="mux_brutal_up" label={t('listeners.muxBrutalUp')} tooltip={fieldTip(t, 'listeners.mux_brutal_upHint')}>
                    <InputNumber min={0} style={{ width: '100%' }} placeholder="1000" />
                  </Form.Item>
                  <Form.Item name="mux_brutal_down" label={t('listeners.muxBrutalDown')} tooltip={fieldTip(t, 'listeners.mux_brutal_downHint')}>
                    <InputNumber min={0} style={{ width: '100%' }} placeholder="1000" />
                  </Form.Item>
                </>
              ) : null
            }
          </Form.Item>
        </EnableSection>
      )}

      {/* ---- kcp-tun (SS) ---- */}
      {sec('stream') && KCP_TUN_PROTOCOLS.has(protocol) && (
        <EnableSection name="kcp_tun_enabled" label={t('listeners.sectionKcpTun')}>
          <Form.Item name="kcp_tun_key" label={t('listeners.kcpTunKey')} tooltip={fieldTip(t, 'listeners.kcp_tun_keyHint')}>
            <Input.Password />
          </Form.Item>
          <Form.Item name="kcp_tun_crypt" label={t('listeners.kcpTunCrypt')} tooltip={fieldTip(t, 'listeners.kcp_tun_cryptHint')}>
            <Select
              allowClear
              options={[
                'aes', 'aes-128', 'aes-128-gcm', 'aes-192', 'salsa20', 'blowfish', 'twofish',
                'cast5', '3des', 'tea', 'xtea', 'xor', 'none', 'null',
              ].map((v) => ({ value: v, label: v }))}
            />
          </Form.Item>
          <Form.Item name="kcp_tun_mode" label={t('listeners.kcpTunMode')} tooltip={fieldTip(t, 'listeners.kcp_tun_modeHint')}>
            <Select allowClear options={['fast3', 'fast2', 'fast', 'normal', 'manual'].map((v) => ({ value: v, label: v }))} />
          </Form.Item>
          <Form.Item name="kcp_tun_conn" label={t('listeners.kcpTunConn')} tooltip={fieldTip(t, 'listeners.kcp_tun_connHint')}>
            <InputNumber min={1} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="kcp_tun_mtu" label="MTU" tooltip={fieldTip(t, 'listeners.kcp_tun_mtuHint')}>
            <InputNumber min={0} style={{ width: '100%' }} placeholder="1350" />
          </Form.Item>
          <Form.Item name="kcp_tun_sndwnd" label={t('listeners.kcpTunSndwnd')} tooltip={fieldTip(t, 'listeners.kcp_tun_sndwndHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="kcp_tun_rcvwnd" label={t('listeners.kcpTunRcvwnd')} tooltip={fieldTip(t, 'listeners.kcp_tun_rcvwndHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="kcp_tun_nocomp" label={t('listeners.kcpTunNocomp')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.kcp_tun_nocompHint')}>
            <Switch />
          </Form.Item>
        </EnableSection>
      )}

      {/* XHTTP, mKCP and Mekya fields render inside the unified transport_layer selector above. */}

      {/* ---- jls-upstream (ShadowQUIC) ---- */}
      {sec('security') && protocol === 'shadowquic' && (
        <EnableSection name="jls_upstream_enabled" label={t('listeners.sectionJlsUpstream')}>
          <Form.Item name="jls_upstream_addr" label={t('listeners.jlsUpstreamAddr')} tooltip={fieldTip(t, 'listeners.jls_upstream_addrHint')}>
            <Input placeholder="www.example.com:443" />
          </Form.Item>
          <Form.Item name="jls_upstream_sni" label={t('listeners.jlsSni')} tooltip={fieldTip(t, 'listeners.jls_upstream_sniHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="jls_upstream_proxy" label={t('listeners.jlsProxy')} tooltip={fieldTip(t, 'listeners.jls_upstream_proxyHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="jls_upstream_rate_limit" label={t('listeners.rateLimit')} tooltip={fieldTip(t, 'listeners.jls_upstream_rate_limitHint')}>
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
        </EnableSection>
      )}

      {/* ---- realm-opts (Hysteria2) ---- */}
      {sec('security') && protocol === 'hysteria2' && (
        <EnableSection name="realm_enabled" label={t('listeners.sectionRealm')}>
          <Form.Item name="realm_server_url" label={t('listeners.realmServerUrl')} tooltip={fieldTip(t, 'listeners.realm_server_urlHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="realm_token" label={t('listeners.realmToken')} tooltip={fieldTip(t, 'listeners.realm_tokenHint')}>
            <Input.Password />
          </Form.Item>
          <Form.Item name="realm_id" label={t('listeners.realmId')} tooltip={fieldTip(t, 'listeners.realm_idHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="realm_stun" label={t('listeners.realmStun')} tooltip={fieldTip(t, 'listeners.realm_stunHint')}>
            <Select mode="tags" tokenSeparators={[',']} />
          </Form.Item>
          <Form.Item name="realm_proxy" label={t('listeners.realmProxy')} tooltip={fieldTip(t, 'listeners.realm_proxyHint')}>
            <Input />
          </Form.Item>
          <Form.Item name="realm_sni" label={t('listeners.realmSni') || 'Realm SNI'} tooltip={fieldTip(t, 'listeners.realm_sniHint')}>
            <Input placeholder="example.com" />
          </Form.Item>
          <Form.Item name="realm_skip_cert" label={t('listeners.realmSkipCert')} valuePropName="checked" tooltip={fieldTip(t, 'listeners.realm_skip_certHint')}>
            <Switch />
          </Form.Item>
          <Form.Item name="realm_name_cert_verify" label={t('listeners.realmNameCertVerify') || 'Realm certificate verification name'} tooltip={fieldTip(t, 'listeners.realm_name_cert_verifyHint')}>
            <Input placeholder="example.com" />
          </Form.Item>
          <Form.Item name="realm_fingerprint" label={t('listeners.realmFingerprint') || 'Realm TLS fingerprint'} tooltip={fieldTip(t, 'listeners.realm_fingerprintHint')}>
            <Input placeholder="chrome" />
          </Form.Item>
          <Form.Item name="realm_certificate" label={t('listeners.realmCertificate') || 'Realm client certificate'} tooltip={fieldTip(t, 'listeners.realm_certificateHint')}>
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item name="realm_private_key" label={t('listeners.realmPrivateKey') || 'Realm client private key'} tooltip={fieldTip(t, 'listeners.realm_private_keyHint')}>
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item name="realm_alpn" label={t('listeners.realmAlpn') || 'Realm ALPN'} tooltip={fieldTip(t, 'listeners.realm_alpnHint')}>
            <Select mode="tags" tokenSeparators={[',']} />
          </Form.Item>
        </EnableSection>
      )}
      <Modal
        title={t('listeners.genCustomSelfSigned') || 'Generate custom self-signed cert'}
        open={certModalOpen}
        onCancel={() => setCertModalOpen(false)}
        onOk={() => { void submitCustomCert(); }}
        confirmLoading={certBusy}
        destroyOnClose
      >
        <Space orientation="vertical" style={{ width: '100%' }} size={12}>
          <Alert type="info" showIcon message={t('listeners.customCertHint')} />
          <div>
            <Text>{t('listeners.customCertCN') || 'Primary domain (CN)'}</Text>
            <Input
              value={certPrimary}
              onChange={(e) => setCertPrimary(e.target.value)}
              placeholder="example.com"
            />
          </div>
          <div>
            <Text>{t('listeners.customCertSAN') || 'Additional SANs (domains or IPs, comma-separated)'}</Text>
            <Input.TextArea
              rows={2}
              value={certHosts}
              onChange={(e) => setCertHosts(e.target.value)}
              placeholder="alt.example.com, 1.2.3.4"
            />
          </div>
          <div>
            <Text>{t('listeners.customCertDays') || 'Validity (days)'}</Text>
            <InputNumber
              min={1}
              max={398}
              value={certDays}
              onChange={(v) => setCertDays(Number(v) || 365)}
              style={{ width: '100%' }}
            />
            <Text type="secondary" style={{ fontSize: 12, display: 'block' }}>
              {t('listeners.customCertDaysHint')}
            </Text>
          </div>
        </Space>
      </Modal>
    </Space>
  );
};

export default ListenerConfigFields;
