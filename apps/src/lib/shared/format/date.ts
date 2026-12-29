/** Fallback aman bila tanggal tidak tersedia atau tidak valid. */
export const DEFAULT_DATE_FALLBACK = 'Tanggal belum tersedia';
export const DEFAULT_DATETIME_FALLBACK = 'Tanggal belum tersedia';

const DATE_FORMATTER = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
  timeZone: 'Asia/Jakarta'
});

const DATETIME_PARTS = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
  timeZone: 'Asia/Jakarta'
});

function toValidDate(value: string | number | Date | null | undefined): Date | null {
  if (value === null || value === undefined) return null;
  if (typeof value === 'string' && !value.trim()) return null;
  const date = value instanceof Date ? new Date(value.getTime()) : new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

/**
 * Format tanggal ISO/string menjadi tanggal Indonesia (contoh: `19 Desember 2026`)
 * pada zona waktu Asia/Jakarta. Nilai kosong/tidak valid mengembalikan fallback.
 */
export function formatDate(
  value: string | number | Date | null | undefined,
  fallback: string = DEFAULT_DATE_FALLBACK
): string {
  const date = toValidDate(value);
  if (!date) return fallback;

  try {
    return DATE_FORMATTER.format(date);
  } catch {
    return fallback;
  }
}

/**
 * Format tanggal + jam WIB (Asia/Jakarta), contoh: `21 Desember 2026, 14.05 WIB`.
 * Nilai kosong/tidak valid mengembalikan fallback.
 */
export function formatDateTimeWIB(
  value: string | number | Date | null | undefined,
  fallback: string = DEFAULT_DATETIME_FALLBACK
): string {
  const date = toValidDate(value);
  if (!date) return fallback;

  try {
    const parts = DATETIME_PARTS.formatToParts(date);
    const pick = (type: Intl.DateTimeFormatPartTypes): string =>
      parts.find((part) => part.type === type)?.value ?? '';
    const day = pick('day');
    const month = pick('month');
    const year = pick('year');
    const hour = pick('hour');
    const minute = pick('minute');
    if (!day || !month || !year || !hour || !minute) return fallback;
    return `${day} ${month} ${year}, ${hour}.${minute} WIB`;
  } catch {
    return fallback;
  }
}
