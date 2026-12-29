import { ApiError } from '#lib/api/errors.ts';
import { adminErrorMessage } from '#lib/admin/helpers.ts';
import type { AdminBlogPost, AdminBlogPostInput, AdminBlogPostUpdate, BlogStatus } from '#lib/api/types/admin-blog.ts';

export const BLOG_INPUT = 'min-h-11 w-full min-w-0 rounded-xl border border-border bg-background px-3 py-2.5 text-base outline-none focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-primary/20 disabled:opacity-60 aria-[invalid=true]:border-destructive';
export const BLOG_BUTTON = 'inline-flex min-h-11 items-center justify-center gap-2 rounded-xl border border-border px-4 py-2 text-sm font-semibold transition-colors hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';
export const BLOG_PRIMARY = 'inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-primary px-4 py-2 text-sm font-bold text-primary-foreground transition-colors hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';
export const MAX_BLOG_COVER_BYTES = 5 * 1024 * 1024;
export const BLOG_COVER_MIMES = ['image/jpeg', 'image/png', 'image/webp'] as const;

export type BlogDraft = {
  slug: string;
  title: string;
  excerpt: string;
  content: string;
  cover_image_url: string;
  status: BlogStatus;
  published_at: string;
};
export type BlogErrors = Partial<Record<keyof BlogDraft, string>>;

export function localDateTimeValue(value: string | null | undefined): string {
  if (!value) return '';
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return '';
  const pad = (part: number) => String(part).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function blogDraft(item?: AdminBlogPost): BlogDraft {
  return {
    slug: item?.slug ?? '', title: item?.title ?? '', excerpt: item?.excerpt ?? '', content: item?.content ?? '',
    cover_image_url: item?.cover_image_url ?? '', status: item?.status ?? 'draft',
    published_at: localDateTimeValue(item?.published_at)
  };
}

export function isValidContentSlug(value: string): boolean {
  return /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(value.trim());
}

function publishedDate(value: string): string | null {
  if (!value.trim()) return null;
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? date.toISOString() : null;
}

export function blogDraftErrors(draft: BlogDraft): BlogErrors {
  const errors: BlogErrors = {};
  if (!isValidContentSlug(draft.slug)) errors.slug = 'Gunakan huruf kecil, angka, dan tanda hubung; jangan awali atau akhiri dengan tanda hubung.';
  if (!draft.title.trim()) errors.title = 'Judul wajib diisi.';
  if (!draft.content.trim()) errors.content = 'Konten wajib diisi.';
  if (draft.status !== 'draft' && draft.status !== 'published') errors.status = 'Pilih status draft atau terbit.';
  if (draft.published_at.trim() && !publishedDate(draft.published_at)) errors.published_at = 'Masukkan tanggal dan waktu publikasi yang valid.';
  if (draft.cover_image_url.trim()) {
    const value = draft.cover_image_url.trim();
    if (value.startsWith('/uploads/') && !/[\u0000-\u001f]/.test(value)) {
      // The upload contract deliberately returns a relative `/uploads/...` URL.
    } else {
      try {
        const url = new URL(value);
        if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) throw new Error('invalid');
      } catch {
        errors.cover_image_url = 'URL sampul harus berupa path relatif /uploads/... atau alamat HTTP(S) yang valid.';
      }
    }
  }
  return errors;
}

export function blogInput(draft: BlogDraft): AdminBlogPostInput {
  const input: AdminBlogPostInput = {
    slug: draft.slug.trim(), title: draft.title.trim(), content: draft.content,
    status: draft.status, excerpt: draft.excerpt.trim() || null, cover_image_url: draft.cover_image_url.trim() || null
  };
  // On create, omitted published_at means the backend sets its current time for published posts.
  if (draft.published_at.trim()) input.published_at = publishedDate(draft.published_at);
  return input;
}

export function blogChanges(next: BlogDraft, previous: BlogDraft): AdminBlogPostUpdate {
  const patch: AdminBlogPostUpdate = {};
  const input = blogInput(next);
  if (next.slug !== previous.slug) patch.slug = input.slug;
  if (next.title !== previous.title) patch.title = input.title;
  if (next.excerpt !== previous.excerpt) patch.excerpt = input.excerpt ?? null;
  if (next.content !== previous.content) patch.content = input.content;
  if (next.cover_image_url !== previous.cover_image_url) patch.cover_image_url = input.cover_image_url ?? null;
  if (next.status !== previous.status) patch.status = input.status;
  if (next.published_at !== previous.published_at) patch.published_at = input.published_at ?? null;
  return patch;
}

export function validateBlogCoverFile(file: Pick<File, 'size' | 'type'>): string | null {
  if (file.size <= 0) return 'Pilih file gambar yang tidak kosong.';
  if (file.size > MAX_BLOG_COVER_BYTES) return 'Ukuran gambar maksimal 5 MiB.';
  if (!(BLOG_COVER_MIMES as readonly string[]).includes(file.type.toLowerCase())) return 'Format sampul harus JPEG, PNG, atau WebP.';
  return null;
}

export function resolveBlogCoverUrl(value: string | null | undefined, apiBaseUrl: string): string | null {
  if (!value?.trim()) return null;
  try {
    const url = new URL(value, `${apiBaseUrl.replace(/\/+$/, '')}/`);
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return null;
    return url.href;
  } catch {
    return null;
  }
}

export function blogEditorError(error: unknown): string {
  if (error instanceof ApiError && error.status === 409) return 'Slug artikel sudah digunakan. Pilih slug lain lalu simpan kembali.';
  return adminErrorMessage(error);
}

export function blogFieldErrors(error: unknown): BlogErrors {
  if (!(error instanceof ApiError)) return {};
  return Object.fromEntries(error.details.map(({ field, message }) => [field, message])) as BlogErrors;
}
