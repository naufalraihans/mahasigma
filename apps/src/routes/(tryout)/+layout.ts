import { redirect } from '@sveltejs/kit';
import { getMe } from '#lib/api/endpoints/auth.ts';
import { ApiError } from '#lib/api/errors.ts';
import { verifyEmailHref } from '#lib/shared/validation/auth.ts';
import { reset, setUser } from '#lib/stores/session.svelte.ts';
import type { LayoutLoad } from './$types';

export const ssr = false;

/**
 * Guard area user: marker cookie hanya petunjuk UX di hooks.server.ts; validasi sesungguhnya
 * lewat GET /v1/auth/me di browser. 401 -> login dengan next; belum verifikasi -> verify-email.
 */
export const load: LayoutLoad = async ({ url }) => {
  let me;
  try {
    me = await getMe();
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      reset();
      redirect(307, `/login?next=${encodeURIComponent(`${url.pathname}${url.search}`)}`);
    }
    throw error;
  }

  setUser(me);
  if (!me.email_verified_at) {
    redirect(
      307,
      verifyEmailHref({ email: me.email, next: `${url.pathname}${url.search}` })
    );
  }

  return { user: me };
};
