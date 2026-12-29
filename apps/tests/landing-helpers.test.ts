import { describe, expect, test } from 'bun:test';
import {
  COLLECTION_CONTENT,
  HERO_CONTENT,
  MATERIALS_CONTENT,
  PACKAGE_FALLBACK_IMAGES
} from '#lib/public/landing-content.ts';
import {
  formatAccessDuration,
  formatRupiah,
  localPackageImage,
  resolvePackageImage
} from '#lib/public/package-display.ts';

describe('package display helpers', () => {
  test('formatRupiah menampilkan rupiah atau Gratis', () => {
    expect(formatRupiah(99000).replace(/\u00a0/g, ' ')).toBe('Rp 99.000');
    expect(formatRupiah(0)).toBe('Gratis');
    expect(formatRupiah(-10)).toBe('Gratis');
  });

  test('formatAccessDuration menangani lifetime dan jumlah hari', () => {
    expect(formatAccessDuration(0)).toBe('Akses selamanya');
    expect(formatAccessDuration(1)).toBe('Akses 1 hari');
    expect(formatAccessDuration(30)).toBe('Akses 30 hari');
  });

  test('resolvePackageImage memilih cover valid atau fallback lokal', () => {
    expect(resolvePackageImage({ slug: 'paket-intensif-snbt', cover_image_url: null })).toBe(
      '/images/paket-intensif.webp'
    );
    expect(localPackageImage({ slug: 'paket-ujian-2026' })).toBe('/images/paket-ujian.webp');
    expect(resolvePackageImage({ slug: 'tanpa-kata-kunci', cover_image_url: null }, 1)).toBe(
      PACKAGE_FALLBACK_IMAGES[1]
    );
    expect(
      resolvePackageImage({
        slug: 'apa-saja',
        cover_image_url: 'https://cdn.example.com/cover.webp'
      })
    ).toBe('https://cdn.example.com/cover.webp');
    expect(
      resolvePackageImage({ slug: 'apa-saja', cover_image_url: 'javascript:alert(1)' }, 0)
    ).toBe(PACKAGE_FALLBACK_IMAGES[0]);
    expect(
      resolvePackageImage({ slug: 'apa-saja', cover_image_url: '//evil.example/a.png' }, 0)
    ).toBe(PACKAGE_FALLBACK_IMAGES[0]);
  });

  test('konten landing hanya memakai aset gambar lokal', () => {
    const sources = [
      HERO_CONTENT.image,
      ...COLLECTION_CONTENT.topics.map((topic) => topic.image),
      ...MATERIALS_CONTENT.items.map((item) => item.image)
    ];
    expect(sources.every((src) => src.startsWith('/images/'))).toBe(true);
  });

  test('topik UTBK lengkap: 7 subtes dengan jumlah soal TPS 90 dan Tes Literasi 70', () => {
    const topics = COLLECTION_CONTENT.topics;
    expect(topics.map((topic) => topic.code)).toEqual([
      'PU',
      'PPU',
      'PBM',
      'PK',
      'LBI',
      'LBE',
      'PM'
    ]);

    const sum = (group: string) =>
      topics
        .filter((topic) => topic.group === group)
        .reduce((total, topic) => total + topic.questionCount, 0);

    expect(sum('TPS')).toBe(90);
    expect(sum('Tes Literasi')).toBe(70);
    expect(topics.map((topic) => topic.name)).toEqual([
      'Penalaran Umum',
      'Pengetahuan dan Pemahaman Umum',
      'Pemahaman Bacaan dan Menulis',
      'Pengetahuan Kuantitatif',
      'Literasi Bahasa Indonesia',
      'Literasi Bahasa Inggris',
      'Penalaran Matematika'
    ]);
    expect(topics.find((topic) => topic.code === 'PU')?.questionCount).toBe(30);
    expect(topics.find((topic) => topic.code === 'PPU')?.questionCount).toBe(20);
    expect(topics.find((topic) => topic.code === 'PBM')?.questionCount).toBe(20);
    expect(topics.find((topic) => topic.code === 'PK')?.questionCount).toBe(20);
    expect(topics.find((topic) => topic.code === 'LBI')?.questionCount).toBe(30);
    expect(topics.find((topic) => topic.code === 'LBE')?.questionCount).toBe(20);
    expect(topics.find((topic) => topic.code === 'PM')?.questionCount).toBe(20);
    expect(topics.map((topic) => topic.image)).toEqual([
      '/images/topik-pu.webp',
      '/images/topik-ppu.webp',
      '/images/topik-pbm.webp',
      '/images/topik-pk.webp',
      '/images/topik-literasi.webp',
      '/images/topik-lbe.webp',
      '/images/topik-penalaran.webp'
    ]);
    expect(new Set(topics.map((topic) => topic.image)).size).toBe(topics.length);
  });
});
