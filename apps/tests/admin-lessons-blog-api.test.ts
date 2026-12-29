import { describe, expect, test } from 'bun:test';
import type { ApiClient, RequestOptions } from '#lib/api/client.ts';
import { createAdminLessonCategory, deleteAdminChapter, listAdminChapters, updateAdminLessonCategory } from '#lib/api/endpoints/admin-lessons.ts';
import { createAdminBlogPost, updateAdminBlogPost, uploadAdminBlogCover } from '#lib/api/endpoints/admin-blog.ts';

type Call = { method: string; path: string; body?: unknown; options?: RequestOptions };

function stubClient(response: unknown = undefined): { client: ApiClient; calls: Call[] } {
  const calls: Call[] = [];
  const invoke = async (method: string, path: string, body?: unknown, options?: RequestOptions) => {
    calls.push({ method, path, body, options });
    return response;
  };
  return {
    client: {
      get: (path: string, options?: RequestOptions) => invoke('GET', path, undefined, options),
      post: (path: string, body?: unknown, options?: RequestOptions) => invoke('POST', path, body, options),
      patch: (path: string, body?: unknown, options?: RequestOptions) => invoke('PATCH', path, body, options),
      put: (path: string, body?: unknown, options?: RequestOptions) => invoke('PUT', path, body, options),
      del: (path: string, options?: RequestOptions) => invoke('DELETE', path, undefined, options),
      upload: (path: string, body: FormData, options?: RequestOptions) => invoke('UPLOAD', path, body, options)
    } as unknown as ApiClient,
    calls
  };
}

describe('lessons admin endpoint builders', () => {
  test('uses documented lesson paths and query filters', async () => {
    const { client, calls } = stubClient({ data: [], meta: { page: 1 } });
    await listAdminChapters({ subtest_id: 12, page: 2, per_page: 10 }, client);
    await createAdminLessonCategory({ slug: 'bahasa', name: 'Bahasa', description: null, order_index: 0 }, client);
    await updateAdminLessonCategory(7, { description: null }, client);
    await deleteAdminChapter(31, client);
    expect(calls).toEqual([
      { method: 'GET', path: '/v1/admin/chapters', body: undefined, options: { query: { subtest_id: 12, page: 2, per_page: 10 } } },
      { method: 'POST', path: '/v1/admin/lesson-categories', body: { slug: 'bahasa', name: 'Bahasa', description: null, order_index: 0 }, options: undefined },
      { method: 'PATCH', path: '/v1/admin/lesson-categories/7', body: { description: null }, options: undefined },
      { method: 'DELETE', path: '/v1/admin/chapters/31', body: undefined, options: undefined }
    ]);
  });
});

describe('blog admin endpoint builders', () => {
  test('does not add omitted nullable fields to create or patch bodies', async () => {
    const { client, calls } = stubClient({ id: 9 });
    await createAdminBlogPost({ slug: 'judul', title: 'Judul', content: '<p>Isi</p>', status: 'draft' }, client);
    await updateAdminBlogPost(9, { status: 'published' }, client);
    expect(calls[0]?.body).toEqual({ slug: 'judul', title: 'Judul', content: '<p>Isi</p>', status: 'draft' });
    expect(calls[1]?.body).toEqual({ status: 'published' });
  });

  test('upload builder creates the multipart file field', async () => {
    const { client, calls } = stubClient({ url: '/uploads/server.webp' });
    const file = new File(['image bytes'], 'cover.webp', { type: 'image/webp' });
    await uploadAdminBlogCover(file, client);
    const form = calls[0]?.body as FormData;
    expect(calls[0]?.method).toBe('UPLOAD');
    expect(form.get('file')).toBeInstanceOf(File);
  });
});
