import { error } from '@sveltejs/kit';
import type { PageMeta } from '#lib/api/client.ts';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { listPackages } from '#lib/api/endpoints/public.ts';
import { isNotFoundError } from '#lib/public/lesson-helpers.ts';
import { parsePagination } from '#lib/shared/pagination.ts';

export const load: PageServerLoad = async ({ url, fetch }) => {
  const { page, per_page } = parsePagination(url.searchParams);

  try {
    const result = await listPackages({ page, per_page }, apiServer(fetch));
    const packages = Array.isArray(result.data) ? result.data : [];
    const meta: PageMeta = result.meta ?? {
      page,
      per_page,
      total: packages.length,
      total_pages: 1
    };

    return { packages, meta, perPage: per_page };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Katalog paket tidak ditemukan');
    }
    throw err;
  }
};
