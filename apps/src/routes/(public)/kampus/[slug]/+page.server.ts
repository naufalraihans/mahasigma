import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { getUniversity } from '#lib/api/endpoints/public.ts';
import { isNotFoundError } from '#lib/public/lesson-helpers.ts';

export const load: PageServerLoad = async ({ params, fetch }) => {
  const slug = params.slug.trim();
  if (!slug) {
    error(404, 'Kampus tidak ditemukan');
  }

  try {
    const university = await getUniversity(slug, apiServer(fetch));
    return { university };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Kampus tidak ditemukan');
    }
    throw err;
  }
};
