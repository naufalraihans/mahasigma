import type { ApiClient, Page } from '#lib/api/client.ts';
import type {
  ChapterAdmin,
  ChapterInput,
  ChapterListParams,
  ChapterUpdate,
  LessonAdminListParams,
  LessonCategoryAdmin,
  LessonCategoryInput,
  LessonCategoryUpdate,
  LessonSubtestAdmin,
  LessonSubtestInput,
  LessonSubtestListParams,
  LessonSubtestUpdate
} from '#lib/api/types/admin-lessons.ts';

async function resolveClient(client?: ApiClient): Promise<ApiClient> {
  if (client) return client;
  const mod = await import('#lib/api/client.ts');
  return { get: mod.get, post: mod.post, patch: mod.patch, put: mod.put, del: mod.del, upload: mod.upload, download: mod.download };
}

export async function listAdminLessonCategories(
  params: LessonAdminListParams = {}, client?: ApiClient
): Promise<Page<LessonCategoryAdmin>> {
  const api = await resolveClient(client);
  return api.get<Page<LessonCategoryAdmin>>('/v1/admin/lesson-categories', { query: params });
}

export async function listAllAdminLessonCategories(client?: ApiClient): Promise<LessonCategoryAdmin[]> {
  const categories: LessonCategoryAdmin[] = [];
  let page = 1;
  let totalPages = 1;
  do {
    const result = await listAdminLessonCategories({ page, per_page: 100 }, client);
    categories.push(...result.data);
    totalPages = result.meta.total_pages;
    page += 1;
  } while (page <= totalPages);
  return categories;
}

export async function createAdminLessonCategory(input: LessonCategoryInput, client?: ApiClient): Promise<LessonCategoryAdmin> {
  const api = await resolveClient(client);
  return api.post<LessonCategoryAdmin>('/v1/admin/lesson-categories', input);
}
export async function getAdminLessonCategory(id: number, client?: ApiClient): Promise<LessonCategoryAdmin> {
  const api = await resolveClient(client);
  return api.get<LessonCategoryAdmin>(`/v1/admin/lesson-categories/${id}`);
}
export async function updateAdminLessonCategory(id: number, input: LessonCategoryUpdate, client?: ApiClient): Promise<LessonCategoryAdmin> {
  const api = await resolveClient(client);
  return api.patch<LessonCategoryAdmin>(`/v1/admin/lesson-categories/${id}`, input);
}
export async function deleteAdminLessonCategory(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/lesson-categories/${id}`);
}

export async function listAdminSubtests(params: LessonSubtestListParams = {}, client?: ApiClient): Promise<Page<LessonSubtestAdmin>> {
  const api = await resolveClient(client);
  return api.get<Page<LessonSubtestAdmin>>('/v1/admin/subtests', { query: params });
}
export async function listAllAdminSubtests(client?: ApiClient): Promise<LessonSubtestAdmin[]> {
  const subtests: LessonSubtestAdmin[] = [];
  let page = 1;
  let totalPages = 1;
  do {
    const result = await listAdminSubtests({ page, per_page: 100 }, client);
    subtests.push(...result.data);
    totalPages = result.meta.total_pages;
    page += 1;
  } while (page <= totalPages);
  return subtests;
}
export async function createAdminSubtest(input: LessonSubtestInput, client?: ApiClient): Promise<LessonSubtestAdmin> {
  const api = await resolveClient(client);
  return api.post<LessonSubtestAdmin>('/v1/admin/subtests', input);
}
export async function getAdminSubtest(id: number, client?: ApiClient): Promise<LessonSubtestAdmin> {
  const api = await resolveClient(client);
  return api.get<LessonSubtestAdmin>(`/v1/admin/subtests/${id}`);
}
export async function updateAdminSubtest(id: number, input: LessonSubtestUpdate, client?: ApiClient): Promise<LessonSubtestAdmin> {
  const api = await resolveClient(client);
  return api.patch<LessonSubtestAdmin>(`/v1/admin/subtests/${id}`, input);
}
export async function deleteAdminSubtest(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/subtests/${id}`);
}

export async function listAdminChapters(params: ChapterListParams = {}, client?: ApiClient): Promise<Page<ChapterAdmin>> {
  const api = await resolveClient(client);
  return api.get<Page<ChapterAdmin>>('/v1/admin/chapters', { query: params });
}
export async function createAdminChapter(input: ChapterInput, client?: ApiClient): Promise<ChapterAdmin> {
  const api = await resolveClient(client);
  return api.post<ChapterAdmin>('/v1/admin/chapters', input);
}
export async function getAdminChapter(id: number, client?: ApiClient): Promise<ChapterAdmin> {
  const api = await resolveClient(client);
  return api.get<ChapterAdmin>(`/v1/admin/chapters/${id}`);
}
export async function updateAdminChapter(id: number, input: ChapterUpdate, client?: ApiClient): Promise<ChapterAdmin> {
  const api = await resolveClient(client);
  return api.patch<ChapterAdmin>(`/v1/admin/chapters/${id}`, input);
}
export async function deleteAdminChapter(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/chapters/${id}`);
}
