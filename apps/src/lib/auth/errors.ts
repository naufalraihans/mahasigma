import { ApiError } from '#lib/api/errors.ts';
import {
  mapFieldErrors,
  type AuthField,
  type AuthFieldErrors
} from '#lib/shared/validation/auth.ts';

export const RATE_LIMIT_FALLBACK = 'Kebanyakan percobaan. Coba lagi sebentar.';
export const SERVER_FALLBACK = 'Server lagi bermasalah. Coba beberapa saat lagi.';
export const NETWORK_FALLBACK = 'Koneksi bermasalah. Periksa koneksi internet kamu lalu coba lagi.';

export const GOOGLE_AUTH_ERROR_FALLBACK =
  'Masuk dengan Google gagal. Coba lagi atau gunakan email dan password.';

const GOOGLE_AUTH_ERROR_MESSAGES: Record<string, string> = {
  not_configured:
    'Masuk dengan Google belum tersedia saat ini. Silakan gunakan email dan password dulu, atau coba lagi nanti.',
  denied: 'Kamu membatalkan proses masuk dengan Google. Silakan coba lagi jika ingin melanjutkan.',
  state:
    'Proses masuk dengan Google sudah kedaluwarsa atau tidak valid. Silakan ulangi masuk dengan Google.',
  oauth_failed:
    'Gagal terhubung ke Google. Coba lagi beberapa saat lagi atau gunakan email dan password.',
  email_unverified:
    'Email akun Google kamu belum terverifikasi. Verifikasi email Google terlebih dahulu, lalu coba lagi.',
  email_not_supported:
    'Email ini belum didukung untuk masuk dengan Google. Silakan gunakan email dan password, atau akun Gmail/Google Workspace.',
  inactive: 'Akun kamu sedang tidak aktif. Hubungi dukungan Mahasigma untuk bantuan lebih lanjut.'
};

/** Petakan kode `google_error` dari backend ke pesan Bahasa Indonesia yang ramah. */
export function googleAuthErrorMessage(code: string | null | undefined): string {
  if (typeof code !== 'string') return GOOGLE_AUTH_ERROR_FALLBACK;
  const normalized = code.trim().toLowerCase();
  return GOOGLE_AUTH_ERROR_MESSAGES[normalized] ?? GOOGLE_AUTH_ERROR_FALLBACK;
}

/** 429: tampilkan pesan server bila ada, fallback ke pesan rate limit standar. */
export function rateLimitMessage(error: unknown): string {
  if (error instanceof ApiError) {
    const message = error.message.trim();
    if (message) return message;
  }
  return RATE_LIMIT_FALLBACK;
}

/** Pesan untuk error tak terduga (500/network/lainnya) dengan copy yang ramah. */
export function unexpectedErrorMessage(
  error: unknown,
  fallback = 'Terjadi kesalahan. Coba lagi ya.'
): string {
  if (error instanceof ApiError) {
    if (error.status === 0) return NETWORK_FALLBACK;
    if (error.status >= 500) return SERVER_FALLBACK;
    return error.message.trim() || fallback;
  }
  return fallback;
}

/** Pesan server apa adanya (fallback bila kosong) untuk kasus yang perlu menampilkan pesan backend. */
export function serverMessage(error: unknown, fallback = SERVER_FALLBACK): string {
  if (error instanceof ApiError) {
    return error.message.trim() || fallback;
  }
  return fallback;
}

export interface MappedValidationError {
  fields: AuthFieldErrors;
  general: string;
}

/** Petakan 422 `details[]` ke field form; detail field asing menjadi pesan umum. */
export function mapValidationError(
  error: ApiError,
  allowed: readonly AuthField[]
): MappedValidationError {
  const fields = mapFieldErrors(error.details, allowed);
  const hasFieldError = Object.keys(fields).length > 0;
  const unmapped = error.details.filter((detail) => !allowed.includes(detail.field as AuthField));
  const general =
    unmapped.length > 0
      ? unmapped[0].message.trim() || error.message
      : hasFieldError
        ? ''
        : error.message.trim() || 'Ada isian yang belum benar.';
  return { fields, general };
}
