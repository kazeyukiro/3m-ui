/**
 * JWT helpers.
 *
 * The session JWT is now stored in an httpOnly cookie and never exposed to
 * frontend JavaScript; the backend is authoritative for expiry. This helper
 * is kept only for defensive decoding of legacy tokens and tooling.
 */

/**
 * Returns true if the supplied JWT is missing, malformed, or past its
 * `exp` claim. Returns false if the token is present, well-formed, and
 * either has no `exp` claim or has not yet expired.
 *
 * Defensive: any decode / parse error is treated as "expired" so the
 * caller will log the user out rather than sending a bad token.
 */
export function isTokenExpired(token: string | null | undefined): boolean {
  if (!token) return true;
  try {
    const parts = token.split('.');
    if (parts.length !== 3) return true;
    // JWT uses base64url without padding; restore padding for atob.
    const b64 = parts[1].replace(/-/g, '+').replace(/_/g, '/');
    const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4);
    const payload = JSON.parse(atob(padded));
    if (!payload.exp) return false;
    // exp is seconds since epoch; Date.now() is milliseconds.
    return Date.now() >= payload.exp * 1000;
  } catch {
    return true;
  }
}
