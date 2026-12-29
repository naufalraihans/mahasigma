import { listAllAdminLessonCategories, listAllAdminSubtests, listAdminChapters, listAdminLessonCategories, listAdminSubtests } from '#lib/api/endpoints/admin-lessons.ts';
import { adminLoadError } from '#lib/admin/helpers.ts';
import type { LessonKind } from '#lib/admin/lessons-editor-helpers.ts';
import { parsePagination } from '#lib/shared/pagination.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, depends }) => {
  depends('admin-lessons:list');
  const tabValue = url.searchParams.get('tab');
  const tab: LessonKind = tabValue === 'subtest' || tabValue === 'chapter' ? tabValue : 'category';
  const query = parsePagination(url.searchParams);

  try {
    if (tab === 'category') {
      return { tab, query, categoryResult: await listAdminLessonCategories(query), parentCategories: [], subtestResult: null, chapterResult: null, subtests: [], errorMessage: null };
    }
    if (tab === 'subtest') {
      const [subtestResult, parentCategories] = await Promise.all([
        listAdminSubtests(query), listAllAdminLessonCategories()
      ]);
      return { tab, query, categoryResult: null, parentCategories, subtestResult, chapterResult: null, subtests: [], errorMessage: null };
    }
    const [chapterResult, parentCategories, subtests] = await Promise.all([
      listAdminChapters(query), listAllAdminLessonCategories(), listAllAdminSubtests()
    ]);
    return { tab, query, categoryResult: null, parentCategories, subtestResult: null, chapterResult, subtests, errorMessage: null };
  } catch (error) {
    return { tab, query, categoryResult: null, parentCategories: [], subtestResult: null, chapterResult: null, subtests: [], errorMessage: adminLoadError(error) };
  }
};
