import { describe, expect, test } from 'bun:test';
import { ApiError } from '#lib/api/errors.ts';
import {
  extractPlainTextExcerpt,
  findLessonNeighbors,
  formatLessonSlug,
  isNotFoundError,
  lessonCategoryPath,
  lessonChapterPath,
  lessonSubtestPath,
  resolveLessonDescription
} from '#lib/public/lesson-helpers.ts';

describe('formatLessonSlug', () => {
  test('mengubah slug menjadi label yang enak dibaca', () => {
    expect(formatLessonSlug('persiapan-snbt')).toBe('Persiapan SNBT');
    expect(formatLessonSlug('penalaran-umum')).toBe('Penalaran Umum');
    expect(formatLessonSlug('pengantar-penalaran-umum')).toBe('Pengantar Penalaran Umum');
  });

  test('mengkapitalisasi akronim umum dan merapikan pemisah', () => {
    expect(formatLessonSlug('utbk-tps-pu')).toBe('UTBK TPS PU');
    expect(formatLessonSlug('literasi_bahasa-inggris')).toBe('Literasi Bahasa Inggris');
    expect(formatLessonSlug('  penalaran--matematika  ')).toBe('Penalaran Matematika');
    expect(formatLessonSlug('PERSIAPAN-SNBT')).toBe('Persiapan SNBT');
    expect(formatLessonSlug('')).toBe('');
  });
});

describe('path helpers', () => {
  test('membangun path kategori, subtes, dan bab', () => {
    expect(lessonCategoryPath('persiapan-snbt')).toBe('/lessons/persiapan-snbt');
    expect(lessonSubtestPath('persiapan-snbt', 'penalaran-umum')).toBe(
      '/lessons/persiapan-snbt/penalaran-umum'
    );
    expect(
      lessonChapterPath('persiapan-snbt', 'penalaran-umum', 'pengantar-penalaran-umum')
    ).toBe('/lessons/persiapan-snbt/penalaran-umum/pengantar-penalaran-umum');
  });

  test('meng-encode tiap segmen path', () => {
    expect(lessonCategoryPath('kategori satu')).toBe('/lessons/kategori%20satu');
    expect(lessonSubtestPath('kategori/satu', 'sub tes')).toBe(
      '/lessons/kategori%2Fsatu/sub%20tes'
    );
    expect(lessonChapterPath('a b', 'c/d', 'bab?1')).toBe('/lessons/a%20b/c%2Fd/bab%3F1');
  });
});

describe('isNotFoundError', () => {
  test('true untuk ApiError 404 / NOT_FOUND', () => {
    expect(isNotFoundError(new ApiError(404, 'NOT_FOUND', 'Kategori lessons tidak ditemukan'))).toBe(
      true
    );
    expect(isNotFoundError(new ApiError(404, 'NOT_FOUND'))).toBe(true);
    expect(isNotFoundError(new ApiError(400, 'NOT_FOUND'))).toBe(true);
  });

  test('false untuk error lain, termasuk 500 dan transport', () => {
    expect(isNotFoundError(new ApiError(500, 'INTERNAL_ERROR'))).toBe(false);
    expect(isNotFoundError(new ApiError(0, 'NETWORK_ERROR'))).toBe(false);
    expect(isNotFoundError(new ApiError(403, 'FORBIDDEN'))).toBe(false);
    expect(isNotFoundError(new Error('NOT_FOUND'))).toBe(false);
    expect(isNotFoundError(null)).toBe(false);
    expect(isNotFoundError(undefined)).toBe(false);
  });
});

describe('findLessonNeighbors', () => {
  const chapters = [
    { id: 10, slug: 'satu', title: 'Bab Satu', order_index: 30 },
    { id: 20, slug: 'dua', title: 'Bab Dua', order_index: 10 },
    { id: 30, slug: 'tiga', title: 'Bab Tiga', order_index: 20 }
  ];

  test('memilih tetangga berdasarkan urutan array dari API tanpa sortir ulang', () => {
    const middle = findLessonNeighbors(chapters, 20);
    expect(middle.previous?.id).toBe(10);
    expect(middle.next?.id).toBe(30);

    // Urutan array (bukan order_index) yang dipakai: id 10 berada sebelum id 20.
    expect(middle.previous?.order_index).toBe(30);
    expect(middle.next?.order_index).toBe(20);
  });

  test('bab pertama tidak punya previous, bab terakhir tidak punya next', () => {
    const first = findLessonNeighbors(chapters, 10);
    expect(first.previous).toBeNull();
    expect(first.next?.id).toBe(20);

    const last = findLessonNeighbors(chapters, 30);
    expect(last.previous?.id).toBe(20);
    expect(last.next).toBeNull();
  });

  test('satu bab atau id yang tidak ada menghasilkan previous dan next null', () => {
    expect(findLessonNeighbors([{ id: 1 }], 1)).toEqual({ previous: null, next: null });
    expect(findLessonNeighbors(chapters, 999)).toEqual({ previous: null, next: null });
    expect(findLessonNeighbors([], 1)).toEqual({ previous: null, next: null });
  });
});

describe('resolveLessonDescription', () => {
  test('memakai fallback saat deskripsi null, undefined, atau kosong', () => {
    const fallback = 'Belum ada deskripsi untuk materi ini.';
    expect(resolveLessonDescription(null, fallback)).toBe(fallback);
    expect(resolveLessonDescription(undefined, fallback)).toBe(fallback);
    expect(resolveLessonDescription('', fallback)).toBe(fallback);
    expect(resolveLessonDescription('   ', fallback)).toBe(fallback);
  });

  test('mempertahankan deskripsi yang ada dan merapikan spasi tepi', () => {
    expect(resolveLessonDescription('  Latihan memahami informasi.  ', 'fallback')).toBe(
      'Latihan memahami informasi.'
    );
    expect(resolveLessonDescription('Latihan memahami informasi.', 'fallback')).toBe(
      'Latihan memahami informasi.'
    );
  });
});

describe('extractPlainTextExcerpt', () => {
  test('membuang tag HTML dan merapikan spasi', () => {
    const html =
      '<h2>Pengantar Penalaran Umum</h2><p>Penalaran umum menguji kemampuan memahami informasi.</p><ul><li>Baca stimulus dengan cermat.</li><li>Pilih kesimpulan yang paling didukung.</li></ul>';
    expect(extractPlainTextExcerpt(html)).toBe(
      'Pengantar Penalaran Umum Penalaran umum menguji kemampuan memahami informasi. Baca stimulus dengan cermat. Pilih kesimpulan yang paling didukung.'
    );
  });

  test('tidak menyisakan spasi sebelum tanda baca dari tag inline', () => {
    expect(extractPlainTextExcerpt('<p>Halo <strong>dunia</strong>!</p>')).toBe('Halo dunia!');
  });

  test('membuang script, style, dan komentar', () => {
    const html =
      '<!-- catatan --><h2>Judul</h2><script>alert("xss")</script><style>.x{color:red}</style><p>Isi materi.</p>';
    const result = extractPlainTextExcerpt(html);
    expect(result).toBe('Judul Isi materi.');
    expect(result).not.toContain('alert');
    expect(result).not.toContain('color:red');
  });

  test('mendekode entitas dasar', () => {
    expect(extractPlainTextExcerpt('<p>A &amp; B &#39;ok&#39; &mdash; selesai</p>')).toBe(
      "A & B 'ok' - selesai"
    );
  });

  test('memakai fallback bila konten tidak punya teks', () => {
    const fallback = 'Pengantar Penalaran Umum: materi Penalaran Umum di Mahasigma.';
    expect(extractPlainTextExcerpt('', 160, fallback)).toBe(fallback);
    expect(extractPlainTextExcerpt('<h2> </h2><p>&nbsp;</p>', 160, fallback)).toBe(fallback);
    expect(extractPlainTextExcerpt('<p>   </p>')).toBe('');
  });

  test('memotong teks panjang di batas kata dengan elipsis', () => {
    const html = `<p>${'Penalaran umum menguji kemampuan memahami informasi. '.repeat(6)}</p>`;
    const excerpt = extractPlainTextExcerpt(html, 80);
    expect(excerpt.length).toBeLessThanOrEqual(80);
    expect(excerpt.endsWith('…')).toBe(true);
    expect(excerpt).not.toContain('<');
    expect('Penalaran umum menguji kemampuan memahami informasi. '.repeat(6).startsWith(
      excerpt.slice(0, -1)
    )).toBe(true);
  });
});
