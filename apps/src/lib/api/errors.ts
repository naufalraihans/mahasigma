export type FieldError = {
  field: string;
  message: string;
};

export const API_ERROR_CODES = [
  'VALIDATION_ERROR',
  'BAD_REQUEST',
  'UNAUTHORIZED',
  'FORBIDDEN',
  'NOT_FOUND',
  'CONFLICT',
  'TOO_MANY_REQUESTS',
  'INTERNAL_ERROR',
  'PAYMENT_GATEWAY_ERROR',
  'PAKET_DIPERLUKAN',
  'SUDAH_PUNYA_PAKET',
  'ATTEMPT_EXPIRED',
  'ATTEMPT_FINAL',
  'ATTEMPT_BELUM_SELESAI',
  'ATTEMPT_INCOMPLETE',
  'SUBTEST_EXPIRED',
  'NO_ACTIVE_SUBTEST',
  'QUESTION_NOT_IN_ACTIVE_SUBTEST',
  'SUBTEST_NOT_SUPPORTED',
  'TRYOUT_PUBLISHED',
  'PDF_TOOLS_UNAVAILABLE',
  'PDF_TOO_LARGE',
  'PAYLOAD_TOO_LARGE',
  'JOB_NOT_EDITABLE',
  'JOB_NOT_READY',
  'JOB_ACTIVE',
  'MARKDOWN_TOO_LARGE',
  'ASSET_REFERENCE_INVALID',
  'ASSET_MISSING',
  'EXPORT_TOO_LARGE',
  'PROVIDER_NOT_CONFIGURED',
  'PROVIDER_KEY_UNREADABLE'
] as const;

export type ApiErrorCode = (typeof API_ERROR_CODES)[number];
export type NormalizedErrorCode = ApiErrorCode | 'NETWORK_ERROR';

const KNOWN_CODES = new Set<string>(API_ERROR_CODES);

const CODE_MESSAGES: Record<NormalizedErrorCode, string> = {
  VALIDATION_ERROR: 'Ada isian yang belum benar.',
  BAD_REQUEST: 'Permintaan nggak bisa diproses.',
  UNAUTHORIZED: 'Sesi kamu habis. Masuk lagi ya.',
  FORBIDDEN: 'Akun kamu nggak punya akses ke sini.',
  NOT_FOUND: 'Datanya nggak ada atau sudah dihapus.',
  CONFLICT: 'Bentrok sama data yang sudah ada.',
  TOO_MANY_REQUESTS: 'Kebanyakan percobaan. Coba lagi sebentar.',
  INTERNAL_ERROR: 'Server lagi bermasalah. Coba beberapa saat lagi.',
  PAYMENT_GATEWAY_ERROR: 'Gateway pembayaran lagi bermasalah.',
  PAKET_DIPERLUKAN: 'Tryout ini butuh paket aktif.',
  SUDAH_PUNYA_PAKET: 'Kamu sudah punya paket ini.',
  ATTEMPT_EXPIRED: 'Waktu pengerjaan sudah habis.',
  ATTEMPT_FINAL: 'Attempt ini sudah selesai.',
  ATTEMPT_BELUM_SELESAI: 'Selesaikan dulu tryout-nya.',
  ATTEMPT_INCOMPLETE: 'Masih ada subtes yang belum selesai.',
  SUBTEST_EXPIRED: 'Waktu subtes aktif sudah habis. Mulai subtes berikutnya.',
  NO_ACTIVE_SUBTEST: 'Tidak ada subtes aktif. Mulai subtes berikutnya terlebih dahulu.',
  QUESTION_NOT_IN_ACTIVE_SUBTEST: 'Soal ini bukan bagian dari subtes yang sedang aktif.',
  SUBTEST_NOT_SUPPORTED: 'Attempt ini tidak menggunakan mode subtes.',
  TRYOUT_PUBLISHED: 'Subtes tryout published tidak dapat diubah. Ubah status ke draft terlebih dahulu.',
  PDF_TOOLS_UNAVAILABLE: 'Fitur Alat PDF sedang tidak tersedia.',
  PDF_TOO_LARGE: 'Ukuran file PDF melebihi batas 32 MiB.',
  PAYLOAD_TOO_LARGE: 'Ukuran permintaan melebihi batas.',
  JOB_NOT_EDITABLE: 'Markdown hanya dapat diedit setelah job berhasil diproses.',
  JOB_NOT_READY: 'Job belum berhasil diproses.',
  JOB_ACTIVE: 'Job yang masih antre atau berjalan tidak dapat dihapus.',
  MARKDOWN_TOO_LARGE: 'Markdown melebihi batas 1.000.000 byte UTF-8.',
  ASSET_REFERENCE_INVALID: 'Referensi gambar tidak didukung; gunakan assets/<nama>.png|.jpg|.jpeg|.webp.',
  ASSET_MISSING: 'Ada gambar yang dirujuk Markdown tetapi tidak ditemukan pada job ini.',
  EXPORT_TOO_LARGE: 'Paket impor melebihi batas ukuran ekspor.',
  PROVIDER_NOT_CONFIGURED: 'Konfigurasi provider AI belum lengkap. Buka Pengaturan AI dan isi Base URL, Model, serta API Key.',
  PROVIDER_KEY_UNREADABLE: 'API key provider tersimpan tidak dapat dibaca. Simpan ulang API key di Pengaturan AI.',
  NETWORK_ERROR: 'Koneksi bermasalah.'
};

export function isKnownApiErrorCode(code: string): code is ApiErrorCode {
  return KNOWN_CODES.has(code);
}

export function messageForCode(code: NormalizedErrorCode): string {
  return CODE_MESSAGES[code];
}

export function codeForStatus(status: number): ApiErrorCode {
  switch (status) {
    case 400:
      return 'BAD_REQUEST';
    case 401:
      return 'UNAUTHORIZED';
    case 403:
      return 'FORBIDDEN';
    case 404:
      return 'NOT_FOUND';
    case 409:
      return 'CONFLICT';
    case 413:
      return 'PAYLOAD_TOO_LARGE';
    case 422:
      return 'VALIDATION_ERROR';
    case 429:
      return 'TOO_MANY_REQUESTS';
    default:
      return 'INTERNAL_ERROR';
  }
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: NormalizedErrorCode;
  readonly details: FieldError[];

  constructor(
    status: number,
    code: NormalizedErrorCode,
    message?: string,
    details: FieldError[] = []
  ) {
    super(message?.trim() || messageForCode(code));
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

function parseFieldErrors(raw: unknown): FieldError[] {
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((item) => {
    if (!item || typeof item !== 'object') return [];
    const record = item as Record<string, unknown>;
    if (typeof record.field !== 'string' || typeof record.message !== 'string') return [];
    return [{ field: record.field, message: record.message }];
  });
}

/** Ubah envelope error API `{error:{code,message,details?}}` menjadi ApiError. */
export function toApiError(status: number, payload: unknown): ApiError {
  const envelope =
    payload && typeof payload === 'object' && 'error' in payload
      ? (payload as { error?: unknown }).error
      : null;
  const errorObj =
    envelope && typeof envelope === 'object' ? (envelope as Record<string, unknown>) : null;
  const rawCode = typeof errorObj?.code === 'string' ? errorObj.code : '';
  const code = isKnownApiErrorCode(rawCode) ? rawCode : codeForStatus(status);
  const rawMessage = typeof errorObj?.message === 'string' ? errorObj.message.trim() : '';
  return new ApiError(status, code, rawMessage || messageForCode(code), parseFieldErrors(errorObj?.details));
}
