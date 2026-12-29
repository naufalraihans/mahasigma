import { describe, expect, test } from 'bun:test';
import {
  blogChanges, blogDraftErrors, resolveBlogCoverUrl, validateBlogCoverFile
} from '#lib/admin/blog-editor-helpers.ts';
import { lessonChanges, lessonDraftErrors, lessonInput, isValidContentSlug } from '#lib/admin/lessons-editor-helpers.ts';

describe('lessons/blog admin helper validation', () => {
  test('accepts only URL-safe content slugs', () => {
    expect(isValidContentSlug('logika-dasar')).toBe(true);
    expect(isValidContentSlug('Logika Dasar')).toBe(false);
    expect(isValidContentSlug('-awal')).toBe(false);
  });

  test('validates lesson parents, order, and required content', () => {
    const errors = lessonDraftErrors('chapter', {
      category_id: '', subtest_id: '', slug: 'Chapter 1', name: '', title: '', description: '', content: '', order_index: '-1', is_published: false
    });
    expect(errors.slug).toBeTruthy();
    expect(errors.subtest_id).toBeTruthy();
    expect(errors.content).toBeTruthy();
    expect(errors.order_index).toBeTruthy();
    expect(lessonInput('category', {
      category_id: '', subtest_id: '', slug: 'dasar', name: 'Dasar', title: '', description: '', content: '', order_index: '0', is_published: false
    })).toEqual({ slug: 'dasar', name: 'Dasar', description: null, order_index: 0 });
  });

  test('lesson changes omit untouched values and keep explicit null clears', () => {
    const current: { name: string; description: string | null; order_index: number } = { name: 'Kategori', description: null, order_index: 1 };
    const previous: { name: string; description: string | null; order_index: number } = { name: 'Kategori', description: 'Deskripsi', order_index: 1 };
    expect(lessonChanges(
      current,
      previous
    )).toEqual({ description: null });
  });

  test('blog patch preserves omission and supports explicit nullable clears', () => {
    const previous = { slug: 'lama', title: 'Judul', excerpt: 'Ringkas', content: '<p>A</p>', cover_image_url: '/uploads/x.webp', status: 'draft' as const, published_at: '' };
    const next = { ...previous, excerpt: '', cover_image_url: '', status: 'published' as const };
    expect(blogChanges(next, previous)).toEqual({ excerpt: null, cover_image_url: null, status: 'published' });
    expect(blogChanges(previous, previous)).toEqual({});
  });

  test('validates blog fields, upload limits/mimes, and resolves relative cover URLs', () => {
    const errors = blogDraftErrors({ slug: 'Bad slug', title: '', excerpt: '', content: '', cover_image_url: 'javascript:alert(1)', status: 'draft', published_at: 'invalid' });
    expect(errors.slug).toBeTruthy();
    expect(errors.title).toBeTruthy();
    expect(errors.cover_image_url).toBeTruthy();
    expect(errors.published_at).toBeTruthy();
    expect(validateBlogCoverFile({ size: 5 * 1024 * 1024, type: 'image/png' })).toBeNull();
    expect(validateBlogCoverFile({ size: 5 * 1024 * 1024 + 1, type: 'image/png' })).toContain('5 MiB');
    expect(validateBlogCoverFile({ size: 10, type: 'image/gif' })).toContain('JPEG');
    expect(resolveBlogCoverUrl('/uploads/abc.webp', 'https://api.example.test/')).toBe('https://api.example.test/uploads/abc.webp');
    expect(resolveBlogCoverUrl('javascript:alert(1)', 'https://api.example.test')).toBeNull();
  });
});
