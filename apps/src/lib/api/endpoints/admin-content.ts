import type { ApiClient, Page } from '#lib/api/client.ts';
import type {
  MajorAdmin,
  MajorInput,
  MajorUpdate,
  ReviewAdmin,
  ReviewAdminListParams,
  ReviewInput,
  ReviewUpdate,
  UniversityAdmin,
  UniversityAdminDetail,
  UniversityAdminListParams,
  UniversityInput,
  UniversityUpdate
} from '#lib/api/types/admin-content.ts';

async function resolveClient(client?: ApiClient): Promise<ApiClient> {
  if (client) return client;
  const mod = await import('#lib/api/client.ts');
  return {
    get: mod.get,
    post: mod.post,
    patch: mod.patch,
    put: mod.put,
    del: mod.del,
    upload: mod.upload,
    download: mod.download
  };
}

export async function listAdminUniversities(
  params: UniversityAdminListParams = {},
  client?: ApiClient
): Promise<Page<UniversityAdmin>> {
  const api = await resolveClient(client);
  return api.get<Page<UniversityAdmin>>('/v1/admin/universities', { query: params });
}

export async function createAdminUniversity(
  input: UniversityInput,
  client?: ApiClient
): Promise<UniversityAdminDetail> {
  const api = await resolveClient(client);
  return api.post<UniversityAdminDetail>('/v1/admin/universities', input);
}

export async function getAdminUniversity(
  id: number,
  client?: ApiClient
): Promise<UniversityAdminDetail> {
  const api = await resolveClient(client);
  return api.get<UniversityAdminDetail>(`/v1/admin/universities/${id}`);
}

export async function updateAdminUniversity(
  id: number,
  input: UniversityUpdate,
  client?: ApiClient
): Promise<UniversityAdminDetail> {
  const api = await resolveClient(client);
  return api.patch<UniversityAdminDetail>(`/v1/admin/universities/${id}`, input);
}

export async function deleteAdminUniversity(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/universities/${id}`);
}

export async function createAdminMajor(
  universityId: number,
  input: MajorInput,
  client?: ApiClient
): Promise<MajorAdmin> {
  const api = await resolveClient(client);
  return api.post<MajorAdmin>(`/v1/admin/universities/${universityId}/majors`, input);
}

export async function updateAdminMajor(
  id: number,
  input: MajorUpdate,
  client?: ApiClient
): Promise<MajorAdmin> {
  const api = await resolveClient(client);
  return api.patch<MajorAdmin>(`/v1/admin/majors/${id}`, input);
}

export async function deleteAdminMajor(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/majors/${id}`);
}

export async function listAdminReviews(
  params: ReviewAdminListParams = {},
  client?: ApiClient
): Promise<Page<ReviewAdmin>> {
  const api = await resolveClient(client);
  return api.get<Page<ReviewAdmin>>('/v1/admin/reviews', { query: params });
}

export async function createAdminReview(
  input: ReviewInput,
  client?: ApiClient
): Promise<ReviewAdmin> {
  const api = await resolveClient(client);
  return api.post<ReviewAdmin>('/v1/admin/reviews', input);
}

export async function updateAdminReview(
  id: number,
  input: ReviewUpdate,
  client?: ApiClient
): Promise<ReviewAdmin> {
  const api = await resolveClient(client);
  return api.patch<ReviewAdmin>(`/v1/admin/reviews/${id}`, input);
}

export async function deleteAdminReview(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/reviews/${id}`);
}
