import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { listLessonCategories } from '#lib/api/endpoints/public.ts';
import { isNotFoundError } from '#lib/public/lesson-helpers.ts';

export const load: PageServerLoad = async ({ fetch }) => {
  try {
    const { data } = await listLessonCategories(apiServer(fetch));
    return { categories: Array.isArray(data) ? data : [] };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Materi pembelajaran tidak ditemukan');
    }
    throw err;
  }
};
