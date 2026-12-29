import type { UserRole } from '#lib/api/types.ts';

export const ADMIN_HOST = 'admin.mahasigma.cloud';
export const PUBLIC_HOST = 'mahasigma.cloud';

export type AdminHostAction = 'allow' | 'redirect' | 'reject';
export type AdminRoleAction = 'allow' | 'login' | 'forbidden';

export function isLocalAdminHost(hostname: string): boolean {
  return hostname === 'localhost' || hostname === '127.0.0.1' || hostname === '::1' || hostname === '[::1]';
}

export function adminHostAction(hostname: string, isDev: boolean): AdminHostAction {
  if (hostname === ADMIN_HOST || (isDev && isLocalAdminHost(hostname))) return 'allow';
  if (hostname === PUBLIC_HOST) return 'redirect';
  return 'reject';
}

function safeAdminLocation(pathname: string, search: string): string {
  const pathIsSafe =
    pathname.startsWith('/') &&
    !pathname.startsWith('//') &&
    !pathname.includes('\\') &&
    !/[\u0000-\u001f\u007f]/u.test(pathname);
  const queryIsSafe = search.startsWith('?') && !/[\u0000-\u001f\u007f]/u.test(search);
  return `${pathIsSafe ? pathname : '/admin'}${queryIsSafe ? search : ''}`;
}

export function adminHostRedirectUrl(pathname: string, search: string): string {
  return `https://${ADMIN_HOST}${safeAdminLocation(pathname, search)}`;
}

export function adminLoginRedirectUrl(
  hostname: string,
  pathname: string,
  search: string
): string {
  const next = safeAdminLocation(pathname, search);
  const loginPath = `/login?next=${encodeURIComponent(next)}`;
  return isLocalAdminHost(hostname) ? loginPath : `https://${PUBLIC_HOST}${loginPath}`;
}

export function adminRoleAction(role: UserRole | null | undefined): AdminRoleAction {
  if (role === 'admin') return 'allow';
  return role ? 'forbidden' : 'login';
}
