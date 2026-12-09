import client from './client';
import { useAuthStore } from '../stores/authStore';

export interface LoginInput {
  username: string;
  password: string;
  totp_code?: string;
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
  if (data?.totp_required && !data?.token) {
    return data;
  }
  if (!data?.token) {
    throw new Error('Login response missing token');
  }
  useAuthStore.getState().login(data.token, data.username || input.username, !!data.must_change_password);
  return data;
}

// exchangeOAuthCode redeems the one-time code from the GitHub callback.
// The callback no longer puts the JWT in the URL, so this swap is required
// before the session can be stored.
export async function exchangeOAuthCode(code: string): Promise<{
  token: string;
  username: string;
  must_change_password?: boolean;
}> {
  const { data } = await client.post<{
    token: string;
    username: string;
    must_change_password?: boolean;
  }>('/auth/oauth/github/exchange', { code });
  if (!data?.token) {
    throw new Error('OAuth exchange returned no token');
  }
  return data;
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
    token?: string;
    username?: string;
    must_change_password?: boolean;
    relogin?: boolean;
  }>('/auth/password', {
    current_password: current,
    new_password: next,
  });
  if (data?.token) {
    useAuthStore.getState().login(data.token, data.username || useAuthStore.getState().username || '', false);
  } else {
    // Older backends invalidate the session without returning a token.
    useAuthStore.getState().logout();
    throw new Error(data?.message || 'Password changed; please log in again with the new password');
  }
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
