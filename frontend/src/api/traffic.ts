import client from './client';

export interface TrafficStatus {
  upload_bytes?: number;
  download_bytes?: number;
  upload_rate?: number;
  download_rate?: number;
  connections?: number;
}

export interface UserTraffic {
  user_id: number;
  username: string;
  upload_bytes: number;
  download_bytes: number;
  traffic_used: number;
  traffic_limit: number;
  online: boolean;
  blocked: boolean;
  expire_time?: string;
  last_seen?: string | null;
  upload_rate?: number;
  download_rate?: number;
}

export interface ConnectionView {
  id?: string;
  network?: string;
  type?: string;
  metadata?: Record<string, unknown>;
  upload?: number;
  download?: number;
  start?: string;
  chains?: string[];
  rule?: string;
  rulePayload?: string;
  username?: string;
  listener_id?: number;
  listener_name?: string;
}

export interface TrafficHistoryPoint {
  time: string;
  upload_bytes: number;
  download_bytes: number;
}

export interface TrafficHistory {
  user_id: number;
  range: string;
  from: string;
  to: string;
  interval_seconds: number;
  points: TrafficHistoryPoint[];
  total_upload_bytes: number;
  total_download_bytes: number;
}

export const fetchTrafficStatus = () =>
  client.get<TrafficStatus>('/traffic/status').then((r) => r.data);
export const fetchTrafficUsers = () =>
  client.get<UserTraffic[]>('/traffic/users').then((r) => r.data);
export const fetchConnections = () =>
  client.get<{ connections: ConnectionView[] }>('/traffic/connections').then((r) => r.data.connections || []);

export const fetchTrafficHistory = (
  userId: number,
  params: { range?: string; interval?: string } = {},
  signal?: AbortSignal,
) =>
  client
    .get<TrafficHistory>('/traffic/history', {
      params: { user_id: userId, range: params.range || '24h', interval: params.interval || 'auto' },
      signal,
    })
    .then((r) => r.data);

export const clearTrafficHistory = (userId?: number) =>
  client
    .delete<{ deleted: number }>('/traffic/history', { params: userId ? { user_id: userId } : undefined })
    .then((r) => r.data);
