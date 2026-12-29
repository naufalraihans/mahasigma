import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { getReview } from '#lib/api/endpoints/public.ts';
import { parseReviewId } from '#lib/public/catalog-helpers.ts';
import { isNotFoundError } from '#lib/public/lesson-helpers.ts';

export const load: PageServerLoad = async ({ params, fetch }) => {
  const id = parseReviewId(params.id);
  if (id === null) {
    error(404, 'Testimoni tidak ditemukan');
  }

  try {
    const review = await getReview(id, apiServer(fetch));
    return { review };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Testimoni tidak ditemukan');
    }
    throw err;
  }
};
