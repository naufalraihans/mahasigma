import { error } from '@sveltejs/kit';
import type { PageMeta } from '#lib/api/client.ts';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { listUniversities } from '#lib/api/endpoints/public.ts';
import { normalizeQueryText } from '#lib/public/catalog-helpers.ts';
import { isNotFoundError } from '#lib/public/lesson-helpers.ts';
import { parsePagination } from '#lib/shared/pagination.ts';

export const load: PageServerLoad = async ({ url, fetch }) => {
  const { page, per_page } = parsePagination(url.searchParams);
  const q = normalizeQueryText(url.searchParams.get('q'));
  const province = normalizeQueryText(url.searchParams.get('province'));

  try {
    const result = await listUniversities(
      {
        q: q || undefined,
        province: province || undefined,
        page,
        per_page
      },
      apiServer(fetch)
    );
    const universities = Array.isArray(result.data) ? result.data : [];
    const meta: PageMeta = result.meta ?? {
      page,
      per_page,
      total: universities.length,
      total_pages: 1
    };

    return { universities, meta, q, province, perPage: per_page };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Data kampus tidak ditemukan');
    }
    throw err;
  }
};
