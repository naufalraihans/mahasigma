import { API_BASE_URL } from '#lib/api/env.ts';
import { buildGoogleStartUrl } from '#lib/api/endpoints/auth.ts';

/**
 * URL mulai login/daftar Google memakai PUBLIC_API_BASE_URL aplikasi.
 * Dipakai sebagai href `<a>` (navigasi top-level), bukan fetch.
 */
export function googleStartUrl(next?: string | null, baseUrl: string = API_BASE_URL): string {
  return buildGoogleStartUrl(baseUrl, next);
}
