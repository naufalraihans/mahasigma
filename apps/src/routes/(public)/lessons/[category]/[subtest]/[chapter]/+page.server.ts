import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { getLessonChapter, listLessonChapters } from '#lib/api/endpoints/public.ts';
import type { LessonChapterSummary } from '#lib/api/types.ts';
import {
  extractPlainTextExcerpt,
  findLessonNeighbors,
  isNotFoundError
} from '#lib/public/lesson-helpers.ts';

export const load: PageServerLoad = async ({ params, fetch }) => {
  const category = params.category.trim();
  const subtest = params.subtest.trim();
  const chapterSlug = params.chapter.trim();
  if (!category || !subtest || !chapterSlug) {
    error(404, 'Bab materi tidak ditemukan');
  }

  const client = apiServer(fetch);
  // Detail dan daftar bab diambil paralel; kegagalan daftar tidak boleh menutupi 404 detail.
  const [detailResult, chaptersResult] = await Promise.allSettled([
    getLessonChapter(category, subtest, chapterSlug, client),
    listLessonChapters(category, subtest, client)
  ]);

  if (detailResult.status === 'rejected') {
    if (isNotFoundError(detailResult.reason)) {
      error(404, 'Bab materi tidak ditemukan');
    }
    throw detailResult.reason;
  }

  const chapter = detailResult.value;
  const currentSummary: LessonChapterSummary = {
    id: chapter.id,
    slug: chapter.slug,
    title: chapter.title,
    order_index: chapter.order_index
  };

  // Fallback ke [bab saat ini] bila daftar gagal atau tidak memuat bab ini; urutan API tidak diubah.
  let chapters: LessonChapterSummary[] = [currentSummary];
  if (chaptersResult.status === 'fulfilled') {
    const fetched = Array.isArray(chaptersResult.value.data) ? chaptersResult.value.data : [];
    if (fetched.some((item) => item.id === chapter.id)) {
      chapters = fetched;
    }
  }

  const { previous, next } = findLessonNeighbors(chapters, chapter.id);
  const excerpt = extractPlainTextExcerpt(
    chapter.content,
    160,
    `${chapter.title}: materi ${chapter.subtest.name} pada kategori ${chapter.category.name} di Mahasigma.`
  );

  return { chapter, chapters, previous, next, excerpt };
};
