import { ApiError } from '#lib/api/errors.ts';

/**
 * Akronim umum yang muncul di slug materi. Token dicocokkan utuh (bukan substring),
 * jadi `persiapan-snbt` menjadi `Persiapan SNBT`, bukan `Persiapan Snbt`.
 */
const ACRONYMS: Record<string, string> = {
  snbt: 'SNBT',
  utbk: 'UTBK',
  tps: 'TPS',
  pu: 'PU',
  ppu: 'PPU',
  pbm: 'PBM',
  pk: 'PK',
  lip: 'LIP',
  lbe: 'LBE',
  pm: 'PM',
  tka: 'TKA',
  tkd: 'TKD',
  to: 'TO',
  osn: 'OSN',
  cpns: 'CPNS'
};

export interface LessonCardItem {
  id: number;
  slug: string;
  name: string;
  description: string | null;
}

export interface LessonNavItem {
  id: number;
  title: string;
  href: string;
}

export interface LessonNeighbors<T> {
  previous: T | null;
  next: T | null;
}

/** Ubah slug menjadi label yang enak dibaca: `persiapan-snbt` -> `Persiapan SNBT`. */
export function formatLessonSlug(slug: string): string {
  return slug
    .trim()
    .split(/[-_\s]+/)
    .filter(Boolean)
    .map((word) => {
      const lower = word.toLowerCase();
      return ACRONYMS[lower] ?? `${lower.charAt(0).toUpperCase()}${lower.slice(1)}`;
    })
    .join(' ');
}

export function lessonCategoryPath(category: string): string {
  return `/lessons/${encodeURIComponent(category)}`;
}

export function lessonSubtestPath(category: string, subtest: string): string {
  return `${lessonCategoryPath(category)}/${encodeURIComponent(subtest)}`;
}

export function lessonChapterPath(category: string, subtest: string, chapter: string): string {
  return `${lessonSubtestPath(category, subtest)}/${encodeURIComponent(chapter)}`;
}

/** True hanya untuk ApiError yang menandakan resource tidak ditemukan (404 / NOT_FOUND). */
export function isNotFoundError(error: unknown): boolean {
  return error instanceof ApiError && (error.status === 404 || error.code === 'NOT_FOUND');
}

/**
 * Pilih bab sebelumnya/berikutnya berdasarkan urutan array dari API.
 * Array tidak diurutkan ulang; jika `currentId` tidak ada di daftar, keduanya null.
 */
export function findLessonNeighbors<T extends { id: number }>(
  items: readonly T[],
  currentId: number
): LessonNeighbors<T> {
  const index = items.findIndex((item) => item.id === currentId);
  if (index === -1) {
    return { previous: null, next: null };
  }
  return {
    previous: index > 0 ? items[index - 1] : null,
    next: index < items.length - 1 ? items[index + 1] : null
  };
}

/** Deskripsi nullable dari API: pakai fallback bila null atau kosong. */
export function resolveLessonDescription(
  description: string | null | undefined,
  fallback: string
): string {
  const trimmed = description?.trim();
  return trimmed ? trimmed : fallback;
}

const NAMED_ENTITIES: Record<string, string> = {
  amp: '&',
  lt: '<',
  gt: '>',
  quot: '"',
  apos: "'",
  nbsp: ' ',
  colon: ':',
  ndash: '–',
  mdash: '-',
  hellip: '…',
  lsquo: '‘',
  rsquo: '’',
  ldquo: '“',
  rdquo: '”',
  copy: '©'
};

function decodeHtmlEntities(text: string): string {
  return text.replace(/&(#x[0-9a-fA-F]+|#\d+|[a-zA-Z][a-zA-Z0-9]+);/g, (match, entity: string) => {
    if (entity.startsWith('#x') || entity.startsWith('#X')) {
      const code = Number.parseInt(entity.slice(2), 16);
      return Number.isFinite(code) && code > 0 && code <= 0x10ffff
        ? String.fromCodePoint(code)
        : match;
    }
    if (entity.startsWith('#')) {
      const code = Number.parseInt(entity.slice(1), 10);
      return Number.isFinite(code) && code > 0 && code <= 0x10ffff
        ? String.fromCodePoint(code)
        : match;
    }
    return NAMED_ENTITIES[entity.toLowerCase()] ?? match;
  });
}

/**
 * Ringkasan teks polos dari konten HTML untuk meta description.
 * Tag dibuang (termasuk script/style), entitas dasar didekode, spasi dirapikan,
 * lalu dipotong di batas kata dengan elipsis. Tidak pernah mengembalikan HTML.
 */
export function extractPlainTextExcerpt(html: string, maxLength = 160, fallback = ''): string {
  const stripped = html
    .replace(/<!--[\s\S]*?-->/g, ' ')
    .replace(/<(script|style)\b[^>]*>[\s\S]*?<\/\1\s*>/gi, ' ')
    .replace(
      /<\/?(?:address|article|aside|blockquote|br|dd|div|dl|dt|figcaption|figure|footer|h[1-6]|header|hr|li|main|nav|ol|p|pre|section|table|tbody|td|tfoot|th|thead|tr|ul)\b[^>]*>/gi,
      ' '
    )
    .replace(/<[^>]*>/g, '');
  const text = decodeHtmlEntities(stripped).replace(/\s+/g, ' ').trim();

  if (!text) return fallback;
  if (maxLength <= 0) return '';
  if (text.length <= maxLength) return text;

  const slice = text.slice(0, Math.max(1, maxLength - 1));
  const lastSpace = slice.lastIndexOf(' ');
  const clipped = lastSpace > Math.floor(slice.length * 0.6) ? slice.slice(0, lastSpace) : slice;
  return `${clipped.trimEnd()}…`;
}
