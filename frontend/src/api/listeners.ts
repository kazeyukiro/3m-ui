import client from './client';

export {
  fetchListeners,
  createListener,
  updateListener,
  deleteListener,
  reloadListener,
  exportNodeURI,
  quickCreateListener,
} from './nodes';
export type { Listener } from './nodes';

export interface ListenerTemplate {
  id: number;
  name: string;
  protocol: string;
  config: string;
  created_at?: string;
  updated_at?: string;
}

export interface ListenerVersion {
  id: number;
  listener_id: number;
  version: number;
  created_at: string;
  reason?: string;
  snapshot: string;
}

export const listListenerTemplates = () => client.get<ListenerTemplate[]>('/nodes/templates').then(r => r.data);
export const createListenerTemplate = (payload: Partial<ListenerTemplate>) => client.post<ListenerTemplate>('/nodes/templates', payload).then(r => r.data);
export const deleteListenerTemplate = (id: number) => client.delete(`/nodes/templates/${id}`).then(r => r.data);
export const instantiateListenerTemplate = (id: number, payload: { name: string; port: string }) => client.post(`/nodes/templates/${id}/instantiate`, payload).then(r => r.data);
export const cloneListener = (id: number, payload: { name: string; port: string }) => client.post(`/nodes/${id}/clone`, payload).then(r => r.data);
export const batchSetListenersEnabled = (ids: number[], enabled: boolean) => client.post('/nodes/batch/enabled', { ids, enabled }).then(r => r.data);
export const listListenerVersions = (id: number) => client.get<ListenerVersion[]>(`/nodes/${id}/versions`).then(r => r.data);
export const diffListenerVersion = (id: number, version: number) => client.get<string>(`/nodes/${id}/versions/${version}/diff`, { responseType: 'text' }).then(r => r.data);
export const rollbackListenerVersion = (id: number, version: number) => client.post(`/nodes/${id}/versions/${version}/rollback`).then(r => r.data);

export interface MaterialOptions {
  kind: string;
  cipher?: string;
  primary?: string;
  hosts?: string[];
  days?: number;
  certificate?: string;
}

export interface CertificateInfo {
  valid: boolean;
  panel_self_signed: boolean;
  self_signed: boolean;
  common_name: string;
  dns_names: string[];
  ip_addresses: string[];
  not_before: string;
  not_after: string;
  validity_days: number;
  error?: string;
}

export interface GeneratedCertificate extends CertificateInfo {
  certificate: string;
  'private-key': string;
}

export const generateMaterial = (payload: MaterialOptions): Promise<any> =>
  client.post('/listeners/generate', payload).then((r) => r.data);

export interface RealityTarget {
  target: string;
  server_name: string;
  latency_ms: number;
  eligible: boolean;
  reason?: string;
}

export interface RealityScanResponse {
  selected: RealityTarget | null;
  candidates: RealityTarget[];
  scanned: number;
  checked_at: string;
}

export const scanRealityTargets = (signal: AbortSignal) =>
  client.post<RealityScanResponse>('/listeners/reality/scan', {}, { signal, timeout: 40000 }).then(r => r.data);

export interface ApplyCertificateResult {
  updated: number[];
  /** Nodes left untouched because their protocol has no certificate fields. */
  skipped?: { id: number; name?: string; protocol?: string; reason: string }[];
  failed: { id: number; name?: string; error: string }[];
}

/** Apply TLS certificate/private-key to multiple listeners in one request. */
export const batchApplyCertificate = (payload: {
  ids: number[];
  certificate?: string;
  private_key?: string;
  cert_file?: string;
  key_file?: string;
  from_panel_ssl?: boolean;
}) => client.post<ApplyCertificateResult>('/nodes/batch/certificate', payload).then((r) => r.data);
