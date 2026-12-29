import type { Package } from '#lib/api/types.ts';
import { PACKAGE_FALLBACK_IMAGES, PLACEHOLDER_IMAGE } from '#lib/public/landing-content.ts';

export function isUsableImageUrl(value: string | null | undefined): value is string {
  if (!value) return false;
  const trimmed = value.trim();
  if (!trimmed) return false;
  if (trimmed.startsWith('/')) return !trimmed.startsWith('//');
  try {
    const url = new URL(trimmed);
    return url.protocol === 'https:' || url.protocol === 'http:';
  } catch {
    return false;
  }
}

/** Gambar lokal cadangan berdasarkan slug, lalu urutan kartu. */
export function localPackageImage(product: Pick<Package, 'slug'>, index = 0): string {
  const slug = product.slug.toLowerCase();
  if (slug.includes('intensif')) return '/images/paket-intensif.webp';
  if (slug.includes('ujian')) return '/images/paket-ujian.webp';
  if (slug.includes('belajar')) return '/images/paket-belajar.webp';
  return PACKAGE_FALLBACK_IMAGES[index % PACKAGE_FALLBACK_IMAGES.length];
}

/** Pakai cover_image_url hanya bila valid; selain itu fallback lokal. */
export function resolvePackageImage(
  product: Pick<Package, 'slug' | 'cover_image_url'>,
  index = 0
): string {
  return isUsableImageUrl(product.cover_image_url)
    ? product.cover_image_url.trim()
    : localPackageImage(product, index);
}

export { PLACEHOLDER_IMAGE };
export { formatRupiah } from '#lib/shared/format/currency.ts';

export function formatAccessDuration(days: number): string {
  if (!Number.isFinite(days) || days <= 0) return 'Akses selamanya';
  if (days === 1) return 'Akses 1 hari';
  return `Akses ${days} hari`;
}
