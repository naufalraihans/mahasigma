import { redirect } from '@sveltejs/kit';
import { getDashboard, listUserTryouts } from '#lib/api/endpoints/user.ts';
import { ApiError } from '#lib/api/errors.ts';
import { reset } from '#lib/stores/session.svelte.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
  try {
    const [dashboard, tryouts] = await Promise.all([
      getDashboard(),
      // TryoutAccess dipakai untuk CTA /tryout/{slug}; kegagalannya tidak menggagalkan dashboard.
      listUserTryouts().catch(() => ({ data: [] }))
    ]);
    return {
      dashboard,
      tryouts: Array.isArray(tryouts.data) ? tryouts.data : []
    };
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      reset();
      redirect(307, `/login?next=${encodeURIComponent(`${url.pathname}${url.search}`)}`);
    }
    throw error;
  }
};
