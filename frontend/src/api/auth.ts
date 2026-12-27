import client from './client';
import { useAuthStore } from '../stores/authStore';

export interface LoginInput {
  username: string;
  password: string;
  totp_code?: string;
  recovery_code?: string;
}

export interface LoginResult {
  token?: string;
  username: string;
  must_change_password?: boolean;
  expires_at?: string;
  role?: string;
  totp_required?: boolean;
  totp_enabled?: boolean;
}

export async function login(input: LoginInput): Promise<LoginResult> {
  const { data } = await client.post<LoginResult>('/auth/login', input);
  if (data?.totp_required) {
    return data;
  }
  // The session JWT is delivered in an httpOnly cookie, not in the response.
  useAuthStore.getState().login(data.username || input.username, !!data.must_change_password);
  return data;
}

// exchangeOAuthCode redeems the one-time code from the GitHub callback.
// The callback no longer puts the JWT in the URL, so this swap is required
// before the session can be stored.
export async function exchangeOAuthCode(code: string): Promise<{
  username: string;
  must_change_password?: boolean;
}> {
  const { data } = await client.post<{
    username: string;
    must_change_password?: boolean;
  }>('/auth/oauth/github/exchange', { code });
  useAuthStore.getState().login(data.username || 'admin', !!data.must_change_password);
  return data;
}

/** Clears both the server-side httpOnly cookie and local auth state. */
export async function logoutRequest() {
  try {
    await client.post('/auth/logout');
  } catch {
    /* clearing local state still logs the UI out */
  } finally {
    useAuthStore.getState().logout();
  }
}

/** Restores the session from the httpOnly cookie on app boot. */
export async function restoreSession(): Promise<void> {
  const store = useAuthStore.getState();
  if (store.status !== 'unknown') {
    return;
  }
  try {
    const { data } = await client.get<{
      totp_enabled?: boolean;
      username?: string;
      must_change_password?: boolean;
    }>('/auth/me', { skipAuthRedirect: true } as never);
    store.login(data.username || 'admin', !!data.must_change_password);
  } catch {
    store.logout();
  }
}

export async function setupTOTP() {
  const { data } = await client.post<{ secret: string; otpauth_url: string }>('/auth/totp/setup');
  return data;
}
export async function enableTOTP(code: string) {
  const { data } = await client.post('/auth/totp/enable', { code });
  return data;
}
export async function disableTOTP(password: string, code?: string) {
  const { data } = await client.post('/auth/totp/disable', { password, code });
  return data;
}
export async function fetchRecoveryStatus(): Promise<{ remaining: number }> {
  const { data } = await client.get<{ remaining: number }>('/auth/totp/recovery');
  return data;
}
export async function generateRecoveryCodes(password: string, code: string): Promise<{ codes: string[]; remaining: number }> {
  const { data } = await client.post<{ codes: string[]; remaining: number }>('/auth/totp/recovery', { password, code });
  return data;
}
export async function revokeRecoveryCodes(password: string): Promise<{ ok: boolean; remaining: number }> {
  const { data } = await client.delete<{ ok: boolean; remaining: number }>('/auth/totp/recovery', {
    data: { password },
  });
  return data;
}
export async function fetchMe() {
  const { data } = await client.get<{
    totp_enabled?: boolean;
    username?: string;
    must_change_password?: boolean;
  }>('/auth/me');
  return data;
}

export async function changePassword(current: string, next: string) {
  const { data } = await client.post<{
    status?: string;
    message?: string;
    username?: string;
    must_change_password?: boolean;
  }>('/auth/password', {
    current_password: current,
    new_password: next,
  });
  // The backend rotates session_version and sets a fresh httpOnly cookie.
  useAuthStore.getState().login(data.username || useAuthStore.getState().username || 'admin', false);
  return data;
}


export interface GithubOAuthPublic {
  enabled: boolean;
  client_id?: string;
}

export async function fetchGithubOAuthPublic(): Promise<GithubOAuthPublic> {
  const { data } = await client.get<GithubOAuthPublic>('/auth/oauth/github');
  return data;
}

export interface GithubOAuthSettings {
  enabled: boolean;
  client_id: string;
  client_secret: string;
  allowed_logins: string[];
}

export async function fetchGithubOAuthSettings(): Promise<GithubOAuthSettings> {
  const { data } = await client.get<GithubOAuthSettings>('/auth/oauth/github/settings');
  return data;
}

export async function saveGithubOAuthSettings(s: GithubOAuthSettings): Promise<{ callback_url?: string }> {
  const { data } = await client.put<{ callback_url?: string }>('/auth/oauth/github/settings', s);
  return data;
}
