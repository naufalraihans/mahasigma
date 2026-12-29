import type { ApiClient } from '#lib/api/client.ts';
import {
  listBlogPosts,
  listLessonCategories,
  listLessonChapters,
  listLessonSubtests,
  listPackages,
  listReviews,
  listUniversities
} from '#lib/api/endpoints/public.ts';
import type {
  BlogPostSummary,
  LessonCategory,
  LessonChapterSummary,
  LessonSubtest,
  Package,
  ReviewSummary,
  University
} from '#lib/api/types.ts';
import {
  SITE_URL,
  blogPostPath,
  packagePath,
  reviewPath,
  universityPath
} from '#lib/public/catalog-helpers.ts';
import {
  lessonCategoryPath,
  lessonChapterPath,
  lessonSubtestPath
} from '#lib/public/lesson-helpers.ts';

/** Route publik statis yang selalu masuk sitemap, dalam urutan tampil. */
export const STATIC_SITEMAP_PATHS = [
  '/',
  '/about',
  '/lessons',
  '/kampus',
  '/shop',
  '/blog',
  '/reviews'
] as const;

/** Batas wajar agar satu request sitemap tidak menjelajah data tanpa henti. */
const LIST_PER_PAGE = 100;
const MAX_LESSON_CATEGORIES = 25;
const MAX_LESSON_SUBTESTS = 120;
const MAX_LESSON_CHAPTERS = 1000;
const LESSON_FETCH_CONCURRENCY = 6;

function asArray<T>(value: unknown): T[] {
  return Array.isArray(value) ? (value as T[]) : [];
}

function cleanSlug(value: unknown): string | null {
  if (typeof value !== 'string') return null;
  const slug = value.trim();
  return slug ? slug : null;
}

function cleanPositiveId(value: unknown): number | null {
  return typeof value === 'number' && Number.isSafeInteger(value) && value > 0 ? value : null;
}

export function escapeXml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&apos;');
}

function toAbsoluteUrl(path: string, siteUrl: string): string {
  if (/^https?:\/\//i.test(path)) return path;
  const base = siteUrl.replace(/\/+$/, '');
  return `${base}${path.startsWith('/') ? path : `/${path}`}`;
}

/**
 * Bangun XML sitemap valid dari daftar path. Path duplikat dibuang dengan
 * mempertahankan kemunculan pertama sehingga urutan keluaran stabil.
 */
export function buildSitemapXml(
  paths: readonly string[],
  siteUrl: string = SITE_URL
): string {
  const seen = new Set<string>();
  const urls: string[] = [];

  for (const rawPath of paths) {
    const path = rawPath.trim();
    if (!path) continue;
    const loc = toAbsoluteUrl(path, siteUrl);
    if (seen.has(loc)) continue;
    seen.add(loc);
    urls.push(`  <url>\n    <loc>${escapeXml(loc)}</loc>\n  </url>`);
  }

  return [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    ...urls,
    '</urlset>',
    ''
  ].join('\n');
}

async function collectBlogPaths(client: ApiClient): Promise<string[]> {
  try {
    const page = await listBlogPosts({ page: 1, per_page: LIST_PER_PAGE }, client);
    return asArray<BlogPostSummary>(page?.data).flatMap((post) => {
      const slug = cleanSlug(post?.slug);
      return slug ? [blogPostPath(slug)] : [];
    });
  } catch {
    return [];
  }
}

async function collectPackagePaths(client: ApiClient): Promise<string[]> {
  try {
    const page = await listPackages({ page: 1, per_page: LIST_PER_PAGE }, client);
    return asArray<Package>(page?.data).flatMap((pkg) => {
      const slug = cleanSlug(pkg?.slug);
      return slug ? [packagePath(slug)] : [];
    });
  } catch {
    return [];
  }
}

async function collectUniversityPaths(client: ApiClient): Promise<string[]> {
  try {
    const page = await listUniversities({ page: 1, per_page: LIST_PER_PAGE }, client);
    return asArray<University>(page?.data).flatMap((university) => {
      const slug = cleanSlug(university?.slug);
      return slug ? [universityPath(slug)] : [];
    });
  } catch {
    return [];
  }
}

async function collectReviewPaths(client: ApiClient): Promise<string[]> {
  try {
    const page = await listReviews({ page: 1, per_page: LIST_PER_PAGE }, client);
    return asArray<ReviewSummary>(page?.data).flatMap((review) => {
      const id = cleanPositiveId(review?.id);
      return id !== null ? [reviewPath(id)] : [];
    });
  } catch {
    return [];
  }
}

type SettledValue<T> = { ok: true; value: T } | { ok: false };

/** Jalankan worker async dengan batas konkurensi; error per item menjadi { ok: false }. */
async function mapSettled<T, R>(
  items: readonly T[],
  limit: number,
  worker: (item: T) => Promise<R>
): Promise<Array<SettledValue<R>>> {
  const results: Array<SettledValue<R>> = new Array(items.length);
  let next = 0;

  const run = async () => {
    while (next < items.length) {
      const index = next;
      next += 1;
      try {
        results[index] = { ok: true, value: await worker(items[index] as T) };
      } catch {
        results[index] = { ok: false };
      }
    }
  };

  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, () => run()));
  return results;
}

interface LessonRef {
  category: string;
  subtest: string;
}

async function collectLessonSubtestSlugs(
  category: string,
  client: ApiClient
): Promise<string[]> {
  try {
    const result = await listLessonSubtests(category, client);
    return asArray<LessonSubtest>(result?.data).flatMap((subtest) => {
      const slug = cleanSlug(subtest?.slug);
      return slug ? [slug] : [];
    });
  } catch {
    return [];
  }
}

async function collectLessonChapterSlugs(
  ref: LessonRef,
  client: ApiClient
): Promise<string[]> {
  try {
    const result = await listLessonChapters(ref.category, ref.subtest, client);
    return asArray<LessonChapterSummary>(result?.data).flatMap((chapter) => {
      const slug = cleanSlug(chapter?.slug);
      return slug ? [slug] : [];
    });
  } catch {
    return [];
  }
}

async function collectLessonPaths(client: ApiClient): Promise<string[]> {
  let categories: string[];
  try {
    const result = await listLessonCategories(client);
    categories = asArray<LessonCategory>(result?.data).flatMap((category) => {
      const slug = cleanSlug(category?.slug);
      return slug ? [slug] : [];
    });
  } catch {
    return [];
  }

  const uniqueCategories = [...new Set(categories)].slice(0, MAX_LESSON_CATEGORIES);
  const paths: string[] = uniqueCategories.map((category) => lessonCategoryPath(category));

  const subtestResults = await mapSettled(uniqueCategories, LESSON_FETCH_CONCURRENCY, (category) =>
    collectLessonSubtestSlugs(category, client)
  );

  const refs: LessonRef[] = [];
  subtestResults.forEach((result, categoryIndex) => {
    if (!result.ok) return;
    const category = uniqueCategories[categoryIndex];
    if (!category) return;
    for (const subtest of new Set(result.value)) {
      if (refs.length >= MAX_LESSON_SUBTESTS) break;
      refs.push({ category, subtest });
    }
  });

  for (const ref of refs) {
    paths.push(lessonSubtestPath(ref.category, ref.subtest));
  }

  const chapterResults = await mapSettled(refs, LESSON_FETCH_CONCURRENCY, (ref) =>
    collectLessonChapterSlugs(ref, client)
  );

  let chapterCount = 0;
  chapterResults.forEach((result, refIndex) => {
    if (!result.ok) return;
    const ref = refs[refIndex];
    if (!ref) return;
    for (const chapter of new Set(result.value)) {
      if (chapterCount >= MAX_LESSON_CHAPTERS) break;
      chapterCount += 1;
      paths.push(lessonChapterPath(ref.category, ref.subtest, chapter));
    }
  });

  return paths;
}

function comparePaths(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

/**
 * Kumpulkan seluruh path sitemap: route statis diikuti URL dinamis dari API
 * publik. Kegagalan satu sumber (atau satu kategori/subtes materi) di-skip
 * tanpa menggagalkan sumber lain, jadi hasil minimal selalu berisi route statis.
 */
export async function collectSitemapPaths(client: ApiClient): Promise<string[]> {
  const [blog, packages, universities, reviews, lessons] = await Promise.allSettled([
    collectBlogPaths(client),
    collectPackagePaths(client),
    collectUniversityPaths(client),
    collectReviewPaths(client),
    collectLessonPaths(client)
  ]);

  const dynamicPaths = [blog, packages, universities, reviews, lessons].flatMap((result) =>
    result.status === 'fulfilled' ? result.value : []
  );

  // Urutan dinamis diurutkan stabil berdasar path; duplikat dibuang.
  const sortedDynamic = [...dynamicPaths].sort(comparePaths);
  return [...new Set<string>([...STATIC_SITEMAP_PATHS, ...sortedDynamic])];
}
