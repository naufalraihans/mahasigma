import { error, redirect } from '@sveltejs/kit';
import { getUserTryout } from '#lib/api/endpoints/tryout.ts';
import { ApiError } from '#lib/api/errors.ts';
import { loginHref } from '#lib/shared/validation/auth.ts';
import { reset } from '#lib/stores/session.svelte.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, url }) => {
  try {
    const tryout = await getUserTryout(params.slug);
    return { tryout, slug: params.slug };
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) {
      reset();
      redirect(307, loginHref({ next: `${url.pathname}${url.search}` }));
    }
    if (err instanceof ApiError && err.status === 404) {
      error(404, 'Tryout tidak ditemukan');
    }
    throw err;
  }
};
