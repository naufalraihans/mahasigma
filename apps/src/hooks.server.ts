import { error, redirect } from '@sveltejs/kit';
import type { Handle } from '@sveltejs/kit/hooks';
import { dev } from '$app/env';
import {
  ADMIN_HOST,
  adminHostAction,
  adminHostRedirectUrl
} from '#lib/admin/access.ts';
const USER_PATH_PREFIXES = ['/dashboard', '/tryout', '/transaksi', '/profil'];

function isAdminPath(pathname: string): boolean {
  return pathname === '/admin' || pathname.startsWith('/admin/');
}

function isUserPath(pathname: string): boolean {
  return USER_PATH_PREFIXES.some((prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`));
}

/**
 * Kerangka guard host + cookie penanda grup user (structure.md).
 * Validasi session/role tetap di API dan load universal grup terkait.
 */
export const handle: Handle = async ({ event, resolve }) => {
  const hostname = event.url.hostname;
  const pathname = event.url.pathname;
  const onAdminHost = hostname === ADMIN_HOST;

  event.locals.hostKind = onAdminHost ? 'admin' : 'public';

  if (isAdminPath(pathname)) {
    const hostAction = adminHostAction(hostname, dev);
    if (hostAction === 'redirect') {
      return new Response(null, {
        status: 308,
        headers: { location: adminHostRedirectUrl(pathname, event.url.search) }
      });
    }
    if (hostAction === 'reject') error(404, 'Halaman tidak ditemukan');
  }

  // Host admin hanya melayani /admin*; path lain diarahkan ke /admin.
  if (onAdminHost && !isAdminPath(pathname)) {
    redirect(308, '/admin');
  }

  // Grup user: cukup cek cookie penanda non-HttpOnly, bukan session API.
  if (isUserPath(pathname) && !event.cookies.get('mahasigma_authed')) {
    const next = encodeURIComponent(`${pathname}${event.url.search}`);
    redirect(303, `/login?next=${next}`);
  }

  return resolve(event);
};
