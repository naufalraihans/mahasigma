import { describe, expect, test } from 'bun:test';
import { ApiError } from '#lib/api/errors.ts';
import {
  absoluteUrl,
  blogPostPath,
  formatPassingGrade,
  normalizeQueryText,
  normalizeRating,
  packagePath,
  parseReviewId,
  ratingLabel,
  resolveBlogCover,
  resolveUniversityLocation,
  resolveUniversityLogo,
  reviewPath,
  safeHttpUrl,
  truncateText,
  universityInitials,
  universityPath
} from '#lib/public/catalog-helpers.ts';
import { isNotFoundError } from '#lib/public/lesson-helpers.ts';
import { PLACEHOLDER_IMAGE } from '#lib/public/landing-content.ts';
import { formatDate } from '#lib/shared/format/date.ts';

describe('formatDate', () => {
  test('memformat tanggal Indonesia pada zona waktu Asia/Jakarta', () => {
    expect(formatDate('2026-12-19T01:21:12.481656+07:00')).toBe('19 Desember 2026');
    expect(formatDate('2026-01-01T00:00:00+07:00')).toBe('1 Januari 2026');
    // 18:30 UTC = 01:30 WIB keesokan harinya.
    expect(formatDate('2026-12-19T18:30:00Z')).toBe('20 Desember 2026');
    expect(formatDate(new Date('2026-08-17T03:00:00Z'))).toBe('17 Agustus 2026');
  });

  test('fallback aman untuk nilai kosong atau tidak valid', () => {
    const fallback = 'Tanggal belum tersedia';
    expect(formatDate(null)).toBe(fallback);
    expect(formatDate(undefined)).toBe(fallback);
    expect(formatDate('')).toBe(fallback);
    expect(formatDate('   ')).toBe(fallback);
    expect(formatDate('bukan-tanggal')).toBe(fallback);
    expect(formatDate(new Date('invalid'))).toBe(fallback);
    expect(formatDate(null, '-')).toBe('-');
  });
});

describe('path dan encoding', () => {
  test('meng-encode slug dan id di path', () => {
    expect(universityPath('universitas-contoh-nusantara')).toBe(
      '/kampus/universitas-contoh-nusantara'
    );
    expect(universityPath('kampus satu/dua?')).toBe('/kampus/kampus%20satu%2Fdua%3F');
    expect(blogPostPath('strategi belajar')).toBe('/blog/strategi%20belajar');
    expect(blogPostPath('a/b#c')).toBe('/blog/a%2Fb%23c');
    expect(packagePath('paket/intensif')).toBe('/shop/paket%2Fintensif');
    expect(reviewPath(53)).toBe('/reviews/53');
    expect(reviewPath('a b')).toBe('/reviews/a%20b');
  });

  test('absoluteUrl menghasilkan canonical absolut', () => {
    expect(absoluteUrl('/kampus/universitas-contoh-nusantara')).toBe(
      'https://mahasigma.cloud/kampus/universitas-contoh-nusantara'
    );
    expect(absoluteUrl('kampus')).toBe('https://mahasigma.cloud/kampus');
    expect(absoluteUrl('https://mahasigma.cloud/blog')).toBe('https://mahasigma.cloud/blog');
  });
});

describe('parseReviewId', () => {
  test('menerima bilangan bulat positif', () => {
    expect(parseReviewId('53')).toBe(53);
    expect(parseReviewId(' 7 ')).toBe(7);
    expect(parseReviewId('1')).toBe(1);
  });

  test('menolak non-numerik, nol, negatif, desimal, leading zero, dan di luar safe integer', () => {
    expect(parseReviewId('abc')).toBeNull();
    expect(parseReviewId('0')).toBeNull();
    expect(parseReviewId('-1')).toBeNull();
    expect(parseReviewId('1.5')).toBeNull();
    expect(parseReviewId('01')).toBeNull();
    expect(parseReviewId('1e3')).toBeNull();
    expect(parseReviewId('')).toBeNull();
    expect(parseReviewId(null)).toBeNull();
    expect(parseReviewId(undefined)).toBeNull();
    expect(parseReviewId('999999999999999999999')).toBeNull();
  });
});

describe('mapping 404', () => {
  test('isNotFoundError true untuk ApiError 404 atau NOT_FOUND', () => {
    expect(isNotFoundError(new ApiError(404, 'NOT_FOUND', 'Kampus tidak ditemukan'))).toBe(true);
    expect(isNotFoundError(new ApiError(404, 'NOT_FOUND', 'Artikel tidak ditemukan'))).toBe(true);
    expect(isNotFoundError(new ApiError(404, 'NOT_FOUND', 'Paket tidak ditemukan'))).toBe(true);
    expect(isNotFoundError(new ApiError(404, 'NOT_FOUND', 'Testimoni tidak ditemukan'))).toBe(true);
    expect(isNotFoundError(new ApiError(400, 'NOT_FOUND'))).toBe(true);
  });

  test('isNotFoundError false untuk error lain', () => {
    expect(isNotFoundError(new ApiError(500, 'INTERNAL_ERROR'))).toBe(false);
    expect(isNotFoundError(new ApiError(0, 'NETWORK_ERROR'))).toBe(false);
    expect(isNotFoundError(new ApiError(422, 'VALIDATION_ERROR'))).toBe(false);
    expect(isNotFoundError(new ApiError(409, 'CONFLICT'))).toBe(false);
    expect(isNotFoundError(new Error('NOT_FOUND'))).toBe(false);
    expect(isNotFoundError(null)).toBe(false);
  });
});

describe('safeHttpUrl dan gambar', () => {
  test('hanya menerima URL http(s) absolut', () => {
    expect(safeHttpUrl('https://example.test/ucn')).toBe('https://example.test/ucn');
    expect(safeHttpUrl('  http://example.com/kampus  ')).toBe('http://example.com/kampus');
    expect(safeHttpUrl('javascript:alert(1)')).toBeNull();
    expect(safeHttpUrl('data:text/html,hi')).toBeNull();
    expect(safeHttpUrl('//evil.example/kampus')).toBeNull();
    expect(safeHttpUrl('/kampus')).toBeNull();
    expect(safeHttpUrl('bukan url')).toBeNull();
    expect(safeHttpUrl('')).toBeNull();
    expect(safeHttpUrl(null)).toBeNull();
  });

  test('resolveBlogCover memakai cover valid atau placeholder lokal', () => {
    expect(resolveBlogCover('https://cdn.example.com/cover.webp')).toBe(
      'https://cdn.example.com/cover.webp'
    );
    expect(resolveBlogCover('/uploads/cover.png')).toBe('/uploads/cover.png');
    expect(resolveBlogCover(null)).toBe(PLACEHOLDER_IMAGE);
    expect(resolveBlogCover('javascript:alert(1)')).toBe(PLACEHOLDER_IMAGE);
    expect(resolveBlogCover('//evil.example/a.png')).toBe(PLACEHOLDER_IMAGE);
  });

  test('resolveUniversityLogo menolak URL tidak valid', () => {
    expect(resolveUniversityLogo('https://cdn.example.com/logo.png')).toBe(
      'https://cdn.example.com/logo.png'
    );
    expect(resolveUniversityLogo('/uploads/logo.png')).toBe('/uploads/logo.png');
    expect(resolveUniversityLogo('javascript:alert(1)')).toBeNull();
    expect(resolveUniversityLogo(null)).toBeNull();
  });
});

describe('helper tampilan kampus dan review', () => {
  test('universityInitials memakai short_name lalu nama', () => {
    expect(universityInitials('Universitas Contoh Nusantara', 'UCN')).toBe('UCN');
    expect(universityInitials('Universitas Contoh Nusantara', null)).toBe('UC');
    expect(universityInitials('Institut Teknologi', '')).toBe('IT');
    expect(universityInitials('Akademi', null)).toBe('AK');
    expect(universityInitials('', null)).toBe('K');
  });

  test('resolveUniversityLocation menggabungkan kota dan provinsi yang ada', () => {
    expect(resolveUniversityLocation('Jakarta', 'DKI Jakarta')).toBe('Jakarta, DKI Jakarta');
    expect(resolveUniversityLocation('Jakarta', null)).toBe('Jakarta');
    expect(resolveUniversityLocation('  ', 'DKI Jakarta')).toBe('DKI Jakarta');
    expect(resolveUniversityLocation(null, undefined)).toBe('Lokasi belum tersedia');
  });

  test('rating dinormalisasi dan labelnya terbaca', () => {
    expect(normalizeRating(5)).toBe(5);
    expect(normalizeRating(9)).toBe(5);
    expect(normalizeRating(-1)).toBe(0);
    expect(normalizeRating(3.6)).toBe(4);
    expect(normalizeRating(Number.NaN)).toBe(0);
    expect(ratingLabel(5)).toBe('Rating 5 dari 5');
    expect(ratingLabel(0)).toBe('Belum ada rating');
  });

  test('formatPassingGrade dan normalizeQueryText/truncateText', () => {
    expect(formatPassingGrade(650)).toBe('650');
    expect(formatPassingGrade(650.5)).toBe('650,5');
    expect(formatPassingGrade(null)).toBeNull();
    expect(formatPassingGrade(Number.NaN)).toBeNull();

    expect(normalizeQueryText('  snbt   utbk  ')).toBe('snbt utbk');
    expect(normalizeQueryText(null)).toBe('');

    const long = 'Belajar SNBT lebih efektif bila dilakukan rutin dengan target yang terukur setiap hari.';
    const cut = truncateText(long, 40);
    expect(cut.length).toBeLessThanOrEqual(40);
    expect(cut.endsWith('…')).toBe(true);
    expect(truncateText('Pendek', 40)).toBe('Pendek');
    expect(truncateText('   ', 40, 'fallback')).toBe('fallback');
  });
});
