export const DEFAULT_PER_PAGE = 20;
export const MAX_PER_PAGE = 100;

export type PaginationParams = {
  page: number;
  per_page: number;
};

export type QueryValue = string | number | boolean | null | undefined;
export type QueryParams = Record<string, QueryValue>;

export type ParamSource =
  | URLSearchParams
  | Record<string, string | string[] | null | undefined>;

export type ListHrefOptions = {
  /** Filter tambahan selain paginasi, misal `{ q, province }`. */
  filters?: QueryParams;
  /** Halaman tujuan; 1 dihilangkan dari URL. */
  page?: number;
  /** Jumlah item per halaman; nilai default dihilangkan dari URL. */
  perPage?: number;
  defaultPerPage?: number;
};

function readParam(source: ParamSource, key: string): string | null {
  if (source instanceof URLSearchParams) return source.get(key);
  const value = source[key];
  if (Array.isArray(value)) return value.length > 0 ? (value[0] ?? null) : null;
  return value ?? null;
}

function parseInteger(value: string | null): number | null {
  if (value === null) return null;
  const trimmed = value.trim();
  if (!/^[+-]?\d+$/.test(trimmed)) return null;
  const parsed = Number(trimmed);
  return Number.isSafeInteger(parsed) ? parsed : null;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

/**
 * Baca `page` dan `per_page` dari query URL.
 * - `page` minimal 1; nilai kosong/tidak valid menjadi 1.
 * - `per_page` di-clamp ke 1..100; nilai kosong/tidak valid memakai `defaultPerPage` (20).
 */
export function parsePagination(
  source?: ParamSource | null,
  options: { defaultPerPage?: number } = {}
): PaginationParams {
  const fallbackCandidate = Math.trunc(options.defaultPerPage ?? DEFAULT_PER_PAGE);
  const fallback = Number.isFinite(fallbackCandidate)
    ? clamp(fallbackCandidate, 1, MAX_PER_PAGE)
    : DEFAULT_PER_PAGE;

  if (!source) return { page: 1, per_page: fallback };

  const rawPage = parseInteger(readParam(source, 'page'));
  const rawPerPage = parseInteger(readParam(source, 'per_page'));

  return {
    page: rawPage !== null && rawPage >= 1 ? rawPage : 1,
    per_page: rawPerPage !== null ? clamp(rawPerPage, 1, MAX_PER_PAGE) : fallback
  };
}

/**
 * Susun href dengan query string. Nilai kosong (`undefined`, `null`, string kosong/spasi)
 * dilewati; urutan key dipertahankan agar URL stabil dan bisa dibagikan.
 */
export function buildQueryHref(pathname: string, params: QueryParams = {}): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null) continue;
    if (typeof value === 'string') {
      const trimmed = value.trim();
      if (!trimmed) continue;
      search.set(key, trimmed);
    } else {
      search.set(key, String(value));
    }
  }

  const query = search.toString();
  const base = pathname || '/';
  if (!query) return base;
  return `${base}${base.includes('?') ? '&' : '?'}${query}`;
}

/**
 * Terapkan perubahan filter ke URL saat ini dan reset halaman ke 1
 * (`page` selalu dihapus dari query hasil).
 */
export function buildFilterHref(
  pathname: string,
  current: QueryParams = {},
  changes: QueryParams = {}
): string {
  const next: QueryParams = { ...current, ...changes };
  delete next.page;
  return buildQueryHref(pathname, next);
}

/**
 * Href daftar berhalaman: filter dulu, lalu `page` (bila > 1) dan `per_page`
 * (bila berbeda dari default). Halaman 1 dan per_page default tidak ditulis.
 */
export function buildListHref(pathname: string, options: ListHrefOptions = {}): string {
  const {
    filters = {},
    page = 1,
    perPage = DEFAULT_PER_PAGE,
    defaultPerPage = DEFAULT_PER_PAGE
  } = options;

  const params: QueryParams = { ...filters };
  delete params.page;
  delete params.per_page;

  if (Number.isFinite(page) && page > 1) params.page = Math.trunc(page);
  if (Number.isFinite(perPage) && perPage !== defaultPerPage) {
    params.per_page = Math.trunc(perPage);
  }

  return buildQueryHref(pathname, params);
}
