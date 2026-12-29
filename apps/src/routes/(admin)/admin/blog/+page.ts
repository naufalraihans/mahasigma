import { listAdminBlogPosts } from '#lib/api/endpoints/admin-blog.ts';
import type { BlogStatus } from '#lib/api/types/admin-blog.ts';
import { adminLoadError } from '#lib/admin/helpers.ts';
import { parsePagination } from '#lib/shared/pagination.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, depends }) => {
  depends('admin-blog:list');
  const query = parsePagination(url.searchParams);
  const statusValue = url.searchParams.get('status');
  const status: BlogStatus | undefined = statusValue === 'draft' || statusValue === 'published' ? statusValue : undefined;
  const q = url.searchParams.get('q')?.trim() || undefined;
  try {
    return { query: { ...query, status, q }, result: await listAdminBlogPosts({ ...query, status, q }), errorMessage: null };
  } catch (error) {
    return { query: { ...query, status, q }, result: null, errorMessage: adminLoadError(error) };
  }
};
