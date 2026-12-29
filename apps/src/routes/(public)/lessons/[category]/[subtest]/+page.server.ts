import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { listLessonChapters } from '#lib/api/endpoints/public.ts';
import { formatLessonSlug, isNotFoundError } from '#lib/public/lesson-helpers.ts';

export const load: PageServerLoad = async ({ params, fetch }) => {
  const category = params.category.trim();
  const subtest = params.subtest.trim();
  if (!category || !subtest) {
    error(404, 'Subtes materi tidak ditemukan');
  }

  try {
    const { data } = await listLessonChapters(category, subtest, apiServer(fetch));
    return {
      categorySlug: category,
      subtestSlug: subtest,
      categoryLabel: formatLessonSlug(category),
      subtestLabel: formatLessonSlug(subtest),
      // Urutan bab dari API dipertahankan apa adanya.
      chapters: Array.isArray(data) ? data : []
    };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Kategori atau subtes materi tidak ditemukan');
    }
    throw err;
  }
};
