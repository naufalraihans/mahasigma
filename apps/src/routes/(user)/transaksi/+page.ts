import { redirect } from '@sveltejs/kit';
import type { PageMeta } from '#lib/api/client.ts';
import { listOrders } from '#lib/api/endpoints/order.ts';
import { ApiError } from '#lib/api/errors.ts';
import { parsePagination } from '#lib/shared/pagination.ts';
import { reset } from '#lib/stores/session.svelte.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
  const { page, per_page } = parsePagination(url.searchParams);
  try {
    const result = await listOrders({ page, per_page });
    const orders = Array.isArray(result.data) ? result.data : [];
    const meta: PageMeta = result.meta ?? {
      page,
      per_page,
      total: orders.length,
      total_pages: 1
    };
    return { orders, meta, page, perPage: per_page };
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      reset();
      redirect(307, `/login?next=${encodeURIComponent(`${url.pathname}${url.search}`)}`);
    }
    throw error;
  }
};
