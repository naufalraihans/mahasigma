import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { listPackages } from '#lib/api/endpoints/public.ts';
import type { Package } from '#lib/api/types.ts';

export const load: PageServerLoad = async ({ fetch }) => {
  let packages: Package[] = [];

  try {
    const page = await listPackages({ per_page: 3 }, apiServer(fetch));
    packages = (page.data ?? []).slice(0, 3);
  } catch {
    // API gagal tidak boleh menggagalkan landing; section paket menampilkan empty state.
    packages = [];
  }

  return { packages };
};
