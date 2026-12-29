import { describe, expect, test } from 'bun:test';
import {
  DEFAULT_PER_PAGE,
  MAX_PER_PAGE,
  buildFilterHref,
  buildListHref,
  buildQueryHref,
  parsePagination
} from '#lib/shared/pagination.ts';

describe('parsePagination', () => {
  test('default page 1 dan per_page 20 saat query kosong', () => {
    expect(DEFAULT_PER_PAGE).toBe(20);
    expect(MAX_PER_PAGE).toBe(100);
    expect(parsePagination(new URLSearchParams())).toEqual({ page: 1, per_page: 20 });
    expect(parsePagination(undefined)).toEqual({ page: 1, per_page: 20 });
    expect(parsePagination(null)).toEqual({ page: 1, per_page: 20 });
  });

  test('membaca page dan per_page valid', () => {
    expect(parsePagination(new URLSearchParams('page=3&per_page=50'))).toEqual({
      page: 3,
      per_page: 50
    });
    expect(parsePagination(new URLSearchParams('page=+4&per_page=+15'))).toEqual({
      page: 4,
      per_page: 15
    });
  });

  test('page tidak valid atau di bawah 1 jatuh ke 1', () => {
    expect(parsePagination(new URLSearchParams('page=0')).page).toBe(1);
    expect(parsePagination(new URLSearchParams('page=-2')).page).toBe(1);
    expect(parsePagination(new URLSearchParams('page=abc')).page).toBe(1);
    expect(parsePagination(new URLSearchParams('page=1.9')).page).toBe(1);
    expect(parsePagination(new URLSearchParams('page=')).page).toBe(1);
    expect(parsePagination(new URLSearchParams('page= 4 ')).page).toBe(4);
  });

  test('per_page di-clamp ke 1..100 dan non-numerik kembali ke default', () => {
    expect(parsePagination(new URLSearchParams('per_page=0')).per_page).toBe(1);
    expect(parsePagination(new URLSearchParams('per_page=-5')).per_page).toBe(1);
    expect(parsePagination(new URLSearchParams('per_page=250')).per_page).toBe(100);
    expect(parsePagination(new URLSearchParams('per_page=abc')).per_page).toBe(20);
    expect(parsePagination(new URLSearchParams('per_page=100')).per_page).toBe(MAX_PER_PAGE);
  });

  test('menerima record query, array, dan opsi defaultPerPage', () => {
    expect(parsePagination({ page: '2', per_page: '10' }, { defaultPerPage: 12 })).toEqual({
      page: 2,
      per_page: 10
    });
    expect(parsePagination({ q: 'snbt' }, { defaultPerPage: 12 })).toEqual({
      page: 1,
      per_page: 12
    });
    expect(parsePagination({ per_page: ['15', '30'] }).per_page).toBe(15);
    expect(parsePagination({ per_page: [] }, { defaultPerPage: 999 }).per_page).toBe(100);
  });
});

describe('buildQueryHref', () => {
  test('hanya menulis query yang terisi dan mempertahankan urutan', () => {
    expect(
      buildQueryHref('/kampus', {
        q: 'snbt',
        province: 'DKI Jakarta',
        page: 2,
        per_page: undefined,
        kosong: '',
        spasi: '   ',
        nol: null
      })
    ).toBe('/kampus?q=snbt&province=DKI+Jakarta&page=2');

    expect(buildQueryHref('/kampus', {})).toBe('/kampus');
    expect(buildQueryHref('/kampus', { q: '  ', province: null })).toBe('/kampus');
    expect(buildQueryHref('', {})).toBe('/');
  });

  test('meng-encode karakter khusus dan nilai boolean/angka', () => {
    expect(buildQueryHref('/kampus', { q: 'sains & teknologi', province: 'Jawa Barat' })).toBe(
      '/kampus?q=sains+%26+teknologi&province=Jawa+Barat'
    );
    expect(buildQueryHref('/shop', { page: 2, aktif: true })).toBe('/shop?page=2&aktif=true');
  });
});

describe('buildFilterHref', () => {
  test('mengganti filter dan selalu mereset halaman ke 1', () => {
    expect(
      buildFilterHref(
        '/kampus',
        { q: 'lama', province: 'DKI Jakarta', page: 3, per_page: 10 },
        { q: 'baru' }
      )
    ).toBe('/kampus?q=baru&province=DKI+Jakarta&per_page=10');

    expect(
      buildFilterHref(
        '/kampus',
        { q: 'lama', province: 'DKI Jakarta', page: 3 },
        { province: '' }
      )
    ).toBe('/kampus?q=lama');

    // page dari changes pun tidak boleh lolos: filter selalu mulai dari halaman 1.
    expect(buildFilterHref('/blog', { page: 4 }, { q: 'snbt', page: 5 })).toBe('/blog?q=snbt');
  });
});

describe('buildListHref', () => {
  test('menyusun filter, page, dan per_page dengan menghilangkan nilai default', () => {
    expect(
      buildListHref('/kampus', {
        filters: { q: 'snbt', province: 'DKI Jakarta' },
        page: 2,
        perPage: 10,
        defaultPerPage: 20
      })
    ).toBe('/kampus?q=snbt&province=DKI+Jakarta&page=2&per_page=10');

    expect(
      buildListHref('/kampus', {
        filters: { q: 'snbt' },
        page: 1,
        perPage: 20,
        defaultPerPage: 20
      })
    ).toBe('/kampus?q=snbt');

    expect(buildListHref('/reviews', { page: 3 })).toBe('/reviews?page=3');
    expect(buildListHref('/shop')).toBe('/shop');
  });
});
