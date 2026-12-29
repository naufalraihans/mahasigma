export const DEFAULT_SCORE_FALLBACK = 'Belum ada';

/**
 * Format skor/angka desimal gaya Indonesia (koma desimal), maksimal 2 angka di belakang koma.
 * Nilai null/undefined/NaN menjadi fallback teks.
 */
export function formatScore(
  value: number | null | undefined,
  fallback: string = DEFAULT_SCORE_FALLBACK
): string {
  if (value === null || value === undefined || !Number.isFinite(value)) return fallback;
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(value);
}
