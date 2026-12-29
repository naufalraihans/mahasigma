import { getAdminOrder, listAdminOrders } from '#lib/api/endpoints/admin.ts';
import { adminListQueryFromSearch, adminLoadError } from '#lib/admin/helpers.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
  const query = adminListQueryFromSearch(url.searchParams);
  const orderParam = url.searchParams.get('order');
  const selectedOrderId = orderParam && /^[1-9]\d*$/u.test(orderParam) ? Number(orderParam) : null;
  try {
    const result = await listAdminOrders({
      q: query.q,
      status: query.status,
      page: query.page,
      per_page: query.perPage
    });
    let selectedOrder = null;
    let detailError = null;
    if (selectedOrderId !== null) {
      try {
        selectedOrder = await getAdminOrder(selectedOrderId);
      } catch (error) {
        detailError = adminLoadError(error);
      }
    }
    return { result, query, selectedOrder, selectedOrderId, detailError, errorMessage: null };
  } catch (error) {
    return { result: null, query, selectedOrder: null, selectedOrderId, detailError: null, errorMessage: adminLoadError(error) };
  }
};
