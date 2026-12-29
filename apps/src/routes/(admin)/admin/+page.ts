import { getAdminDashboard } from '#lib/api/endpoints/admin.ts';
import { adminLoadError } from '#lib/admin/helpers.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async () => {
  try {
    return { dashboard: await getAdminDashboard(), errorMessage: null };
  } catch (error) {
    return { dashboard: null, errorMessage: adminLoadError(error) };
  }
};
