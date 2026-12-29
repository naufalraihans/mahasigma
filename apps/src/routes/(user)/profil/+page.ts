import { redirect } from '@sveltejs/kit';
import { getProfile } from '#lib/api/endpoints/user.ts';
import { ApiError } from '#lib/api/errors.ts';
import { reset } from '#lib/stores/session.svelte.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
  try {
    return { profile: await getProfile() };
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      reset();
      redirect(307, `/login?next=${encodeURIComponent(`${url.pathname}${url.search}`)}`);
    }
    throw error;
  }
};
