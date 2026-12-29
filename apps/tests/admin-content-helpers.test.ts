import { describe, expect, test } from 'bun:test';
import { ApiError } from '#lib/api/errors.ts';
import {
  contentApiErrors, contentChanges, contentError, majorDraft, majorErrors, majorInput,
  publishedFilter, reviewDraft, reviewErrors, reviewInput, universityDraft, universityErrors, universityInput
} from '#lib/admin/content-helpers.ts';
import type { MajorAdmin, ReviewAdmin, UniversityAdmin } from '#lib/api/types/admin-content.ts';

const university: UniversityAdmin = {
  id: 9, slug: 'kampus', name: 'Kampus', short_name: null, city: 'Bandung', province: null,
  logo_url: '', website_url: null, description: null, created_at: '2026-12-21T01:00:00Z', updated_at: '2026-12-21T01:00:00Z'
};
const review: ReviewAdmin = {
  id: 3, user_id: 12, author_name: 'Peserta', author_school: 'Sekolah', rating: 4,
  content: '<p>tetap teks biasa</p>', is_published: false, created_at: '2026-12-21T01:00:00Z', updated_at: '2026-12-21T01:00:00Z'
};

describe('CMS drafts and partial nullable payloads', () => {
  test('university PATCH omits untouched nullable values, sends null on clear and string on replace', () => {
    const baseline = universityDraft(university);
    expect(contentChanges(universityInput(baseline), baseline, baseline)).toEqual({});
    const draft = { ...baseline, city: '', province: 'Jawa Barat' };
    expect(contentChanges(universityInput(draft), draft, baseline)).toEqual({ city: null, province: 'Jawa Barat' });
    expect(universityInput(universityDraft()).description).toBeNull();
    expect(universityErrors(universityDraft())).toEqual({ slug: 'Slug kampus wajib diisi.', name: 'Nama kampus wajib diisi.' });
  });

  test('review user and school clear to null; content is sent as plain text', () => {
    const baseline = reviewDraft(review);
    const draft = { ...baseline, user_id: '', author_school: '', is_published: true };
    expect(contentChanges(reviewInput(draft), draft, baseline)).toEqual({ user_id: null, author_school: null, is_published: true });
    expect(reviewInput(baseline).content).toBe('<p>tetap teks biasa</p>');
    expect(reviewErrors({ ...baseline, user_id: '1.5', rating: '6', content: ' ' })).toEqual({
      content: 'Isi testimoni wajib diisi.', rating: 'Rating harus bilangan bulat 1 sampai 5.', user_id: 'ID pengguna harus bilangan bulat positif atau kosong.'
    });
    for (const id of ['0', '-1', '1e3', '9007199254740992']) expect(reviewErrors({ ...baseline, user_id: id }).user_id).toBeTruthy();
    expect(reviewErrors({ ...baseline, user_id: '', rating: '1' })).toEqual({});
  });

  test('major optional grade supports zero, decimal, clear, and no invented range', () => {
    const item: MajorAdmin = { id: 2, university_id: 9, name: 'Statistika', degree: 'S1', description: null, passing_grade: 0, created_at: '', updated_at: '' };
    const baseline = majorDraft(item);
    expect(baseline.passing_grade).toBe('0');
    expect(majorInput({ ...baseline, passing_grade: '25.5' }).passing_grade).toBe(25.5);
    const draft = { ...baseline, passing_grade: '' };
    expect(contentChanges(majorInput(draft), draft, baseline)).toEqual({ passing_grade: null });
    expect(majorErrors({ ...baseline, passing_grade: 'NaN' }).passing_grade).toBeTruthy();
  });
});

describe('CMS filters and API errors', () => {
  test('publish filter preserves false and ignores malformed values', () => {
    expect(publishedFilter(new URLSearchParams('is_published=false'))).toBe(false);
    expect(publishedFilter(new URLSearchParams('is_published=true'))).toBe(true);
    expect(publishedFilter(new URLSearchParams('is_published=1'))).toBeUndefined();
  });

  test('maps 404/409/422 and exposes exact server field details', () => {
    expect(contentError(new ApiError(404, 'NOT_FOUND'))).toContain('sudah dihapus');
    expect(contentError(new ApiError(409, 'CONFLICT'), true)).toContain('Slug kampus');
    const error = new ApiError(422, 'VALIDATION_ERROR', '', [{ field: 'rating', message: 'Pilih 1–5' }]);
    expect(contentApiErrors(error)).toEqual({ rating: 'Pilih 1–5' });
    expect(contentError(error)).toContain('belum valid');
    expect(contentApiErrors(new Error('network'))).toEqual({});
  });
});
