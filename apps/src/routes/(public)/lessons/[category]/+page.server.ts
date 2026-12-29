import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { listLessonSubtests } from '#lib/api/endpoints/public.ts';
import { formatLessonSlug, isNotFoundError } from '#lib/public/lesson-helpers.ts';

export const load: PageServerLoad = async ({ params, fetch }) => {
  const category = params.category.trim();
  if (!category) {
    error(404, 'Kategori materi tidak ditemukan');
  }

  try {
    const { data } = await listLessonSubtests(category, apiServer(fetch));
    return {
      categorySlug: category,
      categoryLabel: formatLessonSlug(category),
      subtests: Array.isArray(data) ? data : []
    };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Kategori materi tidak ditemukan');
    }
    throw err;
  }
};
