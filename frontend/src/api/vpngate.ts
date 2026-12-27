import client from './client';

export interface VPNGateServer {
  host_name: string;
  ip: string;
  country_long: string;
  country_short: string;
  score: number;
  ping: number;
  speed: number;
  sessions: number;
  log_type: string;
  operator: string;
  isp?: string;
  org?: string;
  as?: string;
  has_ovpn: boolean;
}

export interface VPNGateCountry {
  code: string;
  name: string;
  count: number;
}

export interface VPNGateListResponse {
  servers: VPNGateServer[];
  countries: VPNGateCountry[];
  total_matching: number;
  fetched_at: string;
  cached: boolean;
  isp_lookup_error?: string;
}

export interface VPNGateImportResult {
  created: string[];
  failed?: { ip: string; error: string }[];
  count: number;
  message?: string;
}

export const fetchVPNGateServers = (params: { country?: string; isp?: string; keyword?: string; refresh?: boolean }) =>
  client.get<VPNGateListResponse>('/vpngate/servers', { params, timeout: 60000 }).then((r) => r.data);

export const importVPNGateServers = (body: { ips: string[] }) =>
  client.post<VPNGateImportResult>('/vpngate/import', body, { timeout: 60000 }).then((r) => r.data);
