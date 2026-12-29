export const DEFAULT_API_BASE_URL = 'https://api.mahasigma.cloud';

/** Normalisasi base URL API: trim, fallback default, tanpa slash di akhir. */
export function normalizeApiBaseUrl(value: string | null | undefined): string {
  return (value?.trim() || DEFAULT_API_BASE_URL).replace(/\/+$/, '');
}
