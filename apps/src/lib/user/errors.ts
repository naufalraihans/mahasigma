import { ApiError } from '#lib/api/errors.ts';

export const USER_NETWORK_MESSAGE =
  'Koneksi bermasalah. Periksa koneksi internet kamu lalu coba lagi.';
export const USER_SERVER_MESSAGE = 'Server lagi bermasalah. Coba beberapa saat lagi.';

/** Pesan error Bahasa Indonesia yang konsisten untuk aksi area user. */
export function apiErrorMessage(
  error: unknown,
  fallback = 'Terjadi kesalahan. Coba lagi ya.'
): string {
  if (error instanceof ApiError) {
    if (error.status === 0) return USER_NETWORK_MESSAGE;
    if (error.status >= 500) return USER_SERVER_MESSAGE;
    if (error.status === 429) return error.message.trim() || 'Kebanyakan percobaan. Coba lagi sebentar.';
    return error.message.trim() || fallback;
  }
  return fallback;
}

/** Error jaringan / 5xx / rate limit yang aman diulang hanya untuk operasi idempotent. */
export function isRetryableApiError(error: unknown): boolean {
  if (!(error instanceof ApiError)) return false;
  return error.status === 0 || error.status === 408 || error.status === 429 || error.status >= 500;
}

/** Ambil pesan validasi 422 untuk field tertentu (mis. `name`, `new_password`). */
export function fieldErrorMessage(error: ApiError, field: string): string | null {
  const detail = error.details.find((item) => item.field === field);
  const message = detail?.message.trim();
  return message ? message : null;
}
