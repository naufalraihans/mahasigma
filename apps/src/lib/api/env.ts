import { PUBLIC_API_BASE_URL } from '$app/env/public';
import { normalizeApiBaseUrl } from '#lib/api/base-url.ts';

export { DEFAULT_API_BASE_URL } from '#lib/api/base-url.ts';

/** Base URL API publik yang sudah dinormalisasi tanpa slash di akhir. */
export const API_BASE_URL = normalizeApiBaseUrl(PUBLIC_API_BASE_URL);
