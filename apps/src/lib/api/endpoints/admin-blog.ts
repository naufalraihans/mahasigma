import type { ApiClient, Page } from '#lib/api/client.ts';
import type {
  AdminBlogPost,
  AdminBlogPostInput,
  AdminBlogPostListParams,
  AdminBlogPostUpdate,
  AdminBlogUpload
} from '#lib/api/types/admin-blog.ts';

async function resolveClient(client?: ApiClient): Promise<ApiClient> {
  if (client) return client;
  const mod = await import('#lib/api/client.ts');
  return { get: mod.get, post: mod.post, patch: mod.patch, put: mod.put, del: mod.del, upload: mod.upload, download: mod.download };
}

export async function listAdminBlogPosts(params: AdminBlogPostListParams = {}, client?: ApiClient): Promise<Page<AdminBlogPost>> {
  const api = await resolveClient(client);
  return api.get<Page<AdminBlogPost>>('/v1/admin/posts', { query: params });
}
export async function createAdminBlogPost(input: AdminBlogPostInput, client?: ApiClient): Promise<AdminBlogPost> {
  const api = await resolveClient(client);
  return api.post<AdminBlogPost>('/v1/admin/posts', input);
}
export async function getAdminBlogPost(id: number, client?: ApiClient): Promise<AdminBlogPost> {
  const api = await resolveClient(client);
  return api.get<AdminBlogPost>(`/v1/admin/posts/${id}`);
}
export async function updateAdminBlogPost(id: number, input: AdminBlogPostUpdate, client?: ApiClient): Promise<AdminBlogPost> {
  const api = await resolveClient(client);
  return api.patch<AdminBlogPost>(`/v1/admin/posts/${id}`, input);
}
export async function deleteAdminBlogPost(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/posts/${id}`);
}
export async function uploadAdminBlogCover(file: File, client?: ApiClient): Promise<AdminBlogUpload> {
  const api = await resolveClient(client);
  const form = new FormData();
  form.set('file', file);
  return api.upload<AdminBlogUpload>('/v1/admin/uploads', form);
}
