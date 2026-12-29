import { describe, expect, test } from 'bun:test';
import type { ApiClient, RequestOptions } from '#lib/api/client.ts';
import { ApiError } from '#lib/api/errors.ts';
import {
  createAdminMajor,
  createAdminReview,
  createAdminUniversity,
  deleteAdminMajor,
  deleteAdminReview,
  deleteAdminUniversity,
  getAdminUniversity,
  listAdminReviews,
  listAdminUniversities,
  updateAdminMajor,
  updateAdminReview,
  updateAdminUniversity
} from '#lib/api/endpoints/admin-content.ts';

type Call = { method: string; path: string; body?: unknown; options?: RequestOptions };

function stubClient(response: unknown = undefined): { client: ApiClient; calls: Call[] } {
  const calls: Call[] = [];
  const invoke = async (method: string, path: string, body?: unknown, options?: RequestOptions) => {
    calls.push({ method, path, body, options });
    if (response instanceof Error) throw response;
    return response;
  };
  const client = {
    get: (path: string, options?: RequestOptions) => invoke('GET', path, undefined, options),
    post: (path: string, body?: unknown, options?: RequestOptions) => invoke('POST', path, body, options),
    patch: (path: string, body?: unknown, options?: RequestOptions) => invoke('PATCH', path, body, options),
    put: (path: string, body?: unknown, options?: RequestOptions) => invoke('PUT', path, body, options),
    del: (path: string, options?: RequestOptions) => invoke('DELETE', path, undefined, options),
    upload: (path: string, body: FormData, options?: RequestOptions) => invoke('UPLOAD', path, body, options)
  } as unknown as ApiClient;
  return { client, calls };
}

describe('admin content API endpoints', () => {
  test('university list sends only contract query fields', async () => {
    const { client, calls } = stubClient({ data: [], meta: { page: 2 } });
    await listAdminUniversities({ q: 'nusantara', page: 2, per_page: 20 }, client);
    expect(calls).toEqual([{
      method: 'GET',
      path: '/v1/admin/universities',
      body: undefined,
      options: { query: { q: 'nusantara', page: 2, per_page: 20 } }
    }]);
  });

  test('university and major mutations use the documented paths and bodies', async () => {
    const { client, calls } = stubClient({ id: 8 });
    const university = { slug: 'kampus-baru', name: 'Kampus Baru', city: null };
    await createAdminUniversity(university, client);
    await getAdminUniversity(8, client);
    await updateAdminUniversity(8, { city: null, province: 'Jawa Barat' }, client);
    await deleteAdminUniversity(8, client);
    await createAdminMajor(8, { name: 'Ilmu Data', degree: 'S1', passing_grade: null }, client);
    await updateAdminMajor(9, { description: null }, client);
    await deleteAdminMajor(9, client);
    expect(calls).toEqual([
      { method: 'POST', path: '/v1/admin/universities', body: university, options: undefined },
      { method: 'GET', path: '/v1/admin/universities/8', body: undefined, options: undefined },
      { method: 'PATCH', path: '/v1/admin/universities/8', body: { city: null, province: 'Jawa Barat' }, options: undefined },
      { method: 'DELETE', path: '/v1/admin/universities/8', body: undefined, options: undefined },
      { method: 'POST', path: '/v1/admin/universities/8/majors', body: { name: 'Ilmu Data', degree: 'S1', passing_grade: null }, options: undefined },
      { method: 'PATCH', path: '/v1/admin/majors/9', body: { description: null }, options: undefined },
      { method: 'DELETE', path: '/v1/admin/majors/9', body: undefined, options: undefined }
    ]);
  });

  test('reviews filter, create, patch, and delete use only supported operations', async () => {
    const { client, calls } = stubClient({ id: 4 });
    await listAdminReviews({ is_published: false, page: 3, per_page: 10 }, client);
    await createAdminReview({
      user_id: null,
      author_name: 'Peserta',
      author_school: null,
      rating: 5,
      content: 'Teks plain',
      is_published: false
    }, client);
    await updateAdminReview(4, { user_id: null, author_school: null, is_published: true }, client);
    await deleteAdminReview(4, client);
    expect(calls).toEqual([
      { method: 'GET', path: '/v1/admin/reviews', body: undefined, options: { query: { is_published: false, page: 3, per_page: 10 } } },
      { method: 'POST', path: '/v1/admin/reviews', body: { user_id: null, author_name: 'Peserta', author_school: null, rating: 5, content: 'Teks plain', is_published: false }, options: undefined },
      { method: 'PATCH', path: '/v1/admin/reviews/4', body: { user_id: null, author_school: null, is_published: true }, options: undefined },
      { method: 'DELETE', path: '/v1/admin/reviews/4', body: undefined, options: undefined }
    ]);
  });

  test('preserves 404, 409, and 422 errors with field details for form recovery', async () => {
    for (const [status, code] of [[404, 'NOT_FOUND'], [409, 'CONFLICT'], [422, 'VALIDATION_ERROR']] as const) {
      const error = new ApiError(status, code, 'Pesan API', [{ field: 'slug', message: 'Slug sudah digunakan' }]);
      const { client } = stubClient(error);
      await expect(updateAdminUniversity(8, { name: 'Kampus' }, client)).rejects.toBe(error);
      await expect(updateAdminReview(4, { author_school: null }, client)).rejects.toBe(error);
    }
  });
});
