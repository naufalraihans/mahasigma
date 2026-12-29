import { error, redirect } from '@sveltejs/kit';
import { dev } from '$app/env';
import { adminHostAction, adminHostRedirectUrl, adminLoginRedirectUrl, adminRoleAction } from '#lib/admin/access.ts';
import { getMe } from '#lib/api/endpoints/auth.ts';
import { ApiError } from '#lib/api/errors.ts';
import { reset, setUser } from '#lib/stores/session.svelte.ts';
import type { LayoutLoad } from './$types';

export const ssr = false;

export const load: LayoutLoad = async ({ url }) => {
  const hostAction = adminHostAction(url.hostname, dev);
  if (hostAction === 'redirect') {
    redirect(308, adminHostRedirectUrl(url.pathname, url.search));
  }
  if (hostAction === 'reject') error(404, 'Halaman tidak ditemukan.');

  let user;
  try {
    user = await getMe();
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 401) {
      reset();
      redirect(307, adminLoginRedirectUrl(url.hostname, url.pathname, url.search));
    }
    throw cause;
  }

  setUser(user);
  if (adminRoleAction(user.role) === 'forbidden') {
    error(403, 'Akun ini tidak memiliki akses admin.');
  }

  return { user };
};
