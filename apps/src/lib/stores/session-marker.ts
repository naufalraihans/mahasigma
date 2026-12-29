export const AUTH_MARKER_COOKIE = 'mahasigma_authed';
export const AUTH_MARKER_PATH = '/';

/**
 * Cookie penanda non-HttpOnly untuk guard UX di hooks.server.ts (bukan session).
 * Atribut: Path=/, SameSite=Lax, Secure hanya di origin https.
 */
export function buildAuthMarkerCookie(options: { secure: boolean; clear?: boolean }): string {
  const clear = options.clear === true;
  const parts = [`${AUTH_MARKER_COOKIE}=${clear ? '' : '1'}`, `Path=${AUTH_MARKER_PATH}`, 'SameSite=Lax'];
  if (clear) parts.push('Max-Age=0');
  if (options.secure) parts.push('Secure');
  return parts.join('; ');
}

function isSecureOrigin(): boolean {
  return typeof window !== 'undefined' && window.location.protocol === 'https:';
}

export function setAuthMarker(): void {
  if (typeof document === 'undefined') return;
  document.cookie = buildAuthMarkerCookie({ secure: isSecureOrigin() });
}

export function clearAuthMarker(): void {
  if (typeof document === 'undefined') return;
  document.cookie = buildAuthMarkerCookie({ secure: isSecureOrigin(), clear: true });
}
