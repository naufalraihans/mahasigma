import { listAdminEntitlements } from '#lib/api/endpoints/admin.ts';
import { adminListQueryFromSearch, adminLoadError } from '#lib/admin/helpers.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
  const query = adminListQueryFromSearch(url.searchParams);
  try {
    const result = await listAdminEntitlements({
      active_only: query.activeOnly,
      page: query.page,
      per_page: query.perPage
    });
    return { result, query, errorMessage: null };
  } catch (error) {
    return { result: null, query, errorMessage: adminLoadError(error) };
  }
};
