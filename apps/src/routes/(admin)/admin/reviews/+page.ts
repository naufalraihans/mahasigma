import { listAdminReviews } from '#lib/api/endpoints/admin-content.ts';
import { adminLoadError } from '#lib/admin/helpers.ts';
import { publishedFilter } from '#lib/admin/content-helpers.ts';
import { parsePagination } from '#lib/shared/pagination.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, depends }) => {
  depends('admin-content:reviews');
  const query = { ...parsePagination(url.searchParams), is_published: publishedFilter(url.searchParams) };
  try {
    return { query, result: await listAdminReviews(query), errorMessage: null };
  } catch (error) {
    return { query, result: null, errorMessage: adminLoadError(error) };
  }
};
