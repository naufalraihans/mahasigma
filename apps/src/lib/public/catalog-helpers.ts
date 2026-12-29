import { isUsableImageUrl } from '#lib/public/package-display.ts';
import { PLACEHOLDER_IMAGE } from '#lib/public/landing-content.ts';

export const SITE_URL = 'https://mahasigma.cloud';

/** Rapikan teks query/filter: trim dan kolaps spasi beruntun. */
export function normalizeQueryText(value: string | null | undefined): string {
  return (value ?? '').trim().replace(/\s+/g, ' ');
}

/** Path kanonik dengan segmen ter-encode. */
export function universityPath(slug: string): string {
  return `/kampus/${encodeURIComponent(slug)}`;
}

export function blogPostPath(slug: string): string {
  return `/blog/${encodeURIComponent(slug)}`;
}

export function packagePath(slug: string): string {
  return `/shop/${encodeURIComponent(slug)}`;
}

export function reviewPath(id: number | string): string {
  return `/reviews/${encodeURIComponent(String(id))}`;
}

/** URL absolut untuk canonical/OG berdasarkan path internal. */
export function absoluteUrl(path: string): string {
  if (/^https?:\/\//i.test(path)) return path;
  return `${SITE_URL}${path.startsWith('/') ? path : `/${path}`}`;
}

/**
 * ID review harus bilangan bulat positif tanpa leading zero (misal `53`).
 * Selain itu (termasuk `abc`, `0`, `1.5`, `01`) dianggap tidak valid.
 */
export function parseReviewId(raw: string | null | undefined): number | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (!/^[1-9]\d*$/.test(trimmed)) return null;
  const id = Number(trimmed);
  return Number.isSafeInteger(id) && id > 0 ? id : null;
}

/** Hanya izinkan URL situs eksternal http(s) absolut; selain itu null. */
export function safeHttpUrl(value: string | null | undefined): string | null {
  if (!value) return null;
  const trimmed = value.trim();
  if (!trimmed) return null;
  try {
    const url = new URL(trimmed);
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return null;
    return trimmed;
  } catch {
    return null;
  }
}

/** Cover blog valid (http(s) atau path root-relative) atau placeholder lokal. */
export function resolveBlogCover(coverUrl: string | null | undefined): string {
  return isUsableImageUrl(coverUrl) ? coverUrl.trim() : PLACEHOLDER_IMAGE;
}

/** Logo kampus hanya bila URL valid; selain itu UI memakai fallback inisial. */
export function resolveUniversityLogo(logoUrl: string | null | undefined): string | null {
  return isUsableImageUrl(logoUrl) ? logoUrl.trim() : null;
}

/** Inisial singkat untuk fallback logo kampus, misal "Universitas Contoh Nusantara" -> "UC". */
export function universityInitials(name: string, shortName?: string | null): string {
  const source = normalizeQueryText(shortName) || normalizeQueryText(name);
  if (!source) return 'K';
  const words = source.split(' ');
  if (words.length === 1) {
    const word = words[0] ?? '';
    return word.length <= 3 ? word.toUpperCase() : word.slice(0, 2).toUpperCase();
  }
  return `${words[0]?.[0] ?? ''}${words[1]?.[0] ?? ''}`.toUpperCase();
}

/** Gabungkan kota dan provinsi yang tersedia; selain itu fallback. */
export function resolveUniversityLocation(
  city: string | null | undefined,
  province: string | null | undefined,
  fallback = 'Lokasi belum tersedia'
): string {
  const parts = [city, province].map((part) => normalizeQueryText(part)).filter(Boolean);
  return parts.length > 0 ? parts.join(', ') : fallback;
}

/** Rating dibulatkan dan dibatasi 0..5. */
export function normalizeRating(rating: number): number {
  if (!Number.isFinite(rating)) return 0;
  return Math.min(5, Math.max(0, Math.round(rating)));
}

/** Label rating untuk pembaca layar/teks pendamping. */
export function ratingLabel(rating: number): string {
  const value = normalizeRating(rating);
  return value > 0 ? `Rating ${value} dari 5` : 'Belum ada rating';
}

/** Passing grade terformat locale Indonesia; null bila tidak tersedia. */
export function formatPassingGrade(value: number | null | undefined): string | null {
  if (value === null || value === undefined || !Number.isFinite(value)) return null;
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(value);
}

/** Potong teks polos di batas kata dengan elipsis; fallback bila kosong. */
export function truncateText(
  value: string | null | undefined,
  maxLength = 160,
  fallback = ''
): string {
  const text = normalizeQueryText(value);
  if (!text) return fallback;
  if (maxLength <= 0) return '';
  if (text.length <= maxLength) return text;

  const slice = text.slice(0, Math.max(1, maxLength - 1));
  const lastSpace = slice.lastIndexOf(' ');
  const clipped = lastSpace > Math.floor(slice.length * 0.6) ? slice.slice(0, lastSpace) : slice;
  return `${clipped.trimEnd()}…`;
}
