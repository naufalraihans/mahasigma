import { get, type ApiClient, type Page } from '#lib/api/client.ts';
import type {
  BlogPostDetail,
  BlogPostListParams,
  BlogPostSummary,
  LessonCategory,
  LessonChapterDetail,
  LessonChapterSummary,
  LessonSubtest,
  Package,
  PackageDetail,
  PackageListParams,
  ReviewDetail,
  ReviewListParams,
  ReviewSummary,
  University,
  UniversityDetail,
  UniversityListParams
} from '#lib/api/types.ts';

export type {
  BlogPostDetail,
  BlogPostListParams,
  BlogPostSummary,
  Degree,
  LessonCategory,
  LessonChapterDetail,
  LessonChapterSummary,
  LessonSubtest,
  Major,
  Package,
  PackageDetail,
  PackageListParams,
  PackageTryoutRef,
  Review,
  ReviewDetail,
  ReviewListParams,
  ReviewSummary,
  University,
  UniversityDetail,
  UniversityListParams
} from '#lib/api/types.ts';

type DataList<T> = { data: T[] };

const encodeSegment = (value: string): string => encodeURIComponent(value);

/**
 * GET /v1/shop/packages - katalog paket aktif (paginasi).
 * `client` opsional untuk adapter `apiServer(fetch)` dari load SSR public.
 */
export function listPackages(
  params: PackageListParams = {},
  client?: ApiClient
): Promise<Page<Package>> {
  const opt = { query: { page: params.page, per_page: params.per_page } };
  return client ? client.get<Page<Package>>('/v1/shop/packages', opt) : get<Page<Package>>('/v1/shop/packages', opt);
}

/** GET /v1/shop/packages/{slug} - detail paket aktif + tryout published di dalamnya. */
export function getPackage(slug: string, client?: ApiClient): Promise<PackageDetail> {
  const path = `/v1/shop/packages/${encodeSegment(slug)}`;
  return client
    ? client.get<PackageDetail>(path)
    : get<PackageDetail>(path);
}

/** GET /v1/kampus - daftar kampus (paginasi + filter q, province). */
export function listUniversities(
  params: UniversityListParams = {},
  client?: ApiClient
): Promise<Page<University>> {
  const opt = {
    query: {
      q: params.q,
      province: params.province,
      page: params.page,
      per_page: params.per_page
    }
  };
  return client
    ? client.get<Page<University>>('/v1/kampus', opt)
    : get<Page<University>>('/v1/kampus', opt);
}

/** GET /v1/kampus/{slug} - detail kampus beserta majors[]. */
export function getUniversity(slug: string, client?: ApiClient): Promise<UniversityDetail> {
  const path = `/v1/kampus/${encodeSegment(slug)}`;
  return client
    ? client.get<UniversityDetail>(path)
    : get<UniversityDetail>(path);
}

/** GET /v1/blog - daftar artikel published (paginasi + pencarian q). */
export function listBlogPosts(
  params: BlogPostListParams = {},
  client?: ApiClient
): Promise<Page<BlogPostSummary>> {
  const opt = { query: { q: params.q, page: params.page, per_page: params.per_page } };
  return client
    ? client.get<Page<BlogPostSummary>>('/v1/blog', opt)
    : get<Page<BlogPostSummary>>('/v1/blog', opt);
}

/** GET /v1/blog/{slug} - detail artikel (content HTML tersanitasi backend). */
export function getBlogPost(slug: string, client?: ApiClient): Promise<BlogPostDetail> {
  const path = `/v1/blog/${encodeSegment(slug)}`;
  return client
    ? client.get<BlogPostDetail>(path)
    : get<BlogPostDetail>(path);
}

/** GET /v1/reviews - daftar testimoni published (paginasi). */
export function listReviews(
  params: ReviewListParams = {},
  client?: ApiClient
): Promise<Page<ReviewSummary>> {
  const opt = { query: { page: params.page, per_page: params.per_page } };
  return client
    ? client.get<Page<ReviewSummary>>('/v1/reviews', opt)
    : get<Page<ReviewSummary>>('/v1/reviews', opt);
}

/** GET /v1/reviews/{id} - detail testimoni; `id` numerik. */
export function getReview(id: number, client?: ApiClient): Promise<ReviewDetail> {
  const path = `/v1/reviews/${encodeSegment(String(id))}`;
  return client
    ? client.get<ReviewDetail>(path)
    : get<ReviewDetail>(path);
}

/**
 * GET /v1/lessons/categories - daftar kategori materi (list kecil `{ data }`, tanpa paginasi).
 * Urutan dari API dipertahankan; jangan disortir ulang di UI.
 */
export function listLessonCategories(client?: ApiClient): Promise<DataList<LessonCategory>> {
  return client
    ? client.get<DataList<LessonCategory>>('/v1/lessons/categories')
    : get<DataList<LessonCategory>>('/v1/lessons/categories');
}

/** GET /v1/lessons/categories/{category}/subtests - subtes dalam satu kategori. */
export function listLessonSubtests(
  category: string,
  client?: ApiClient
): Promise<DataList<LessonSubtest>> {
  const path = `/v1/lessons/categories/${encodeSegment(category)}/subtests`;
  return client
    ? client.get<DataList<LessonSubtest>>(path)
    : get<DataList<LessonSubtest>>(path);
}

/** GET /v1/lessons/{category}/{subtest}/chapters - ringkasan bab dalam urutan API. */
export function listLessonChapters(
  category: string,
  subtest: string,
  client?: ApiClient
): Promise<DataList<LessonChapterSummary>> {
  const path = `/v1/lessons/${encodeSegment(category)}/${encodeSegment(subtest)}/chapters`;
  return client
    ? client.get<DataList<LessonChapterSummary>>(path)
    : get<DataList<LessonChapterSummary>>(path);
}

/** GET /v1/lessons/{category}/{subtest}/{chapter} - detail bab (objek tunggal, bukan `{ data }`). */
export function getLessonChapter(
  category: string,
  subtest: string,
  chapter: string,
  client?: ApiClient
): Promise<LessonChapterDetail> {
  const path = `/v1/lessons/${encodeSegment(category)}/${encodeSegment(subtest)}/${encodeSegment(chapter)}`;
  return client
    ? client.get<LessonChapterDetail>(path)
    : get<LessonChapterDetail>(path);
}
