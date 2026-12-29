import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';
import { apiServer } from '#lib/api/client.ts';
import { getPackage } from '#lib/api/endpoints/public.ts';
import { isNotFoundError } from '#lib/public/lesson-helpers.ts';

export const load: PageServerLoad = async ({ params, fetch }) => {
  const slug = params.slug.trim();
  if (!slug) {
    error(404, 'Paket tidak ditemukan');
  }

  // Hanya endpoint publik; endpoint user/order dipanggil dari browser saat CTA diklik.
  try {
    const pkg = await getPackage(slug, apiServer(fetch));
    return { pkg };
  } catch (err) {
    if (isNotFoundError(err)) {
      error(404, 'Paket tidak ditemukan');
    }
    throw err;
  }
};
