import { ApiError } from '#lib/api/errors.ts';
import { adminErrorMessage } from '#lib/admin/helpers.ts';
import type {
  ChapterAdmin,
  ChapterInput,
  LessonCategoryAdmin,
  LessonCategoryInput,
  LessonSubtestAdmin,
  LessonSubtestInput
} from '#lib/api/types/admin-lessons.ts';

export const LESSONS_INPUT = 'min-h-11 w-full min-w-0 rounded-xl border border-border bg-background px-3 py-2.5 text-base outline-none focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-primary/20 disabled:opacity-60 aria-[invalid=true]:border-destructive';
export const LESSONS_BUTTON = 'inline-flex min-h-11 items-center justify-center gap-2 rounded-xl border border-border px-4 py-2 text-sm font-semibold transition-colors hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';
export const LESSONS_PRIMARY = 'inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-primary px-4 py-2 text-sm font-bold text-primary-foreground transition-colors hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';

export type LessonKind = 'category' | 'subtest' | 'chapter';
export type LessonDraft = {
  category_id: string;
  subtest_id: string;
  slug: string;
  name: string;
  title: string;
  description: string;
  content: string;
  order_index: string;
  is_published: boolean;
};
export type LessonErrors = Partial<Record<keyof LessonDraft, string>>;

export function lessonDraft(kind: LessonKind, item?: LessonCategoryAdmin | LessonSubtestAdmin | ChapterAdmin): LessonDraft {
  const base: LessonDraft = {
    category_id: '', subtest_id: '', slug: item?.slug ?? '', name: '', title: '', description: '', content: '',
    order_index: String(item?.order_index ?? 0), is_published: false
  };
  if (kind === 'category' && item) {
    const category = item as LessonCategoryAdmin;
    base.name = category.name;
    base.description = category.description ?? '';
  } else if (kind === 'subtest' && item) {
    const subtest = item as LessonSubtestAdmin;
    base.category_id = String(subtest.category_id);
    base.name = subtest.name;
    base.description = subtest.description ?? '';
  } else if (kind === 'chapter' && item) {
    const chapter = item as ChapterAdmin;
    base.subtest_id = String(chapter.subtest_id);
    base.title = chapter.title;
    base.content = chapter.content;
    base.is_published = chapter.is_published;
  }
  return base;
}

export function isValidContentSlug(value: string): boolean {
  return /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(value.trim());
}

export function lessonInput(kind: 'category', draft: LessonDraft): LessonCategoryInput;
export function lessonInput(kind: 'subtest', draft: LessonDraft): LessonSubtestInput;
export function lessonInput(kind: 'chapter', draft: LessonDraft): ChapterInput;
export function lessonInput(kind: LessonKind, draft: LessonDraft): LessonCategoryInput | LessonSubtestInput | ChapterInput {
  const order_index = Number(draft.order_index);
  if (kind === 'category') {
    return { slug: draft.slug.trim(), name: draft.name.trim(), description: draft.description.trim() || null, order_index };
  }
  if (kind === 'subtest') {
    return { category_id: Number(draft.category_id), slug: draft.slug.trim(), name: draft.name.trim(), description: draft.description.trim() || null, order_index };
  }
  return {
    subtest_id: Number(draft.subtest_id), slug: draft.slug.trim(), title: draft.title.trim(),
    content: draft.content, order_index, is_published: draft.is_published
  };
}

export function lessonDraftErrors(kind: LessonKind, draft: LessonDraft): LessonErrors {
  const errors: LessonErrors = {};
  if (!isValidContentSlug(draft.slug)) errors.slug = 'Gunakan huruf kecil, angka, dan tanda hubung; jangan awali atau akhiri dengan tanda hubung.';
  if (kind === 'category' || kind === 'subtest') {
    if (!draft.name.trim()) errors.name = 'Nama wajib diisi.';
  } else {
    if (!draft.title.trim()) errors.title = 'Judul chapter wajib diisi.';
    if (!draft.content.trim()) errors.content = 'Konten chapter wajib diisi.';
    if (!draft.subtest_id || !Number.isSafeInteger(Number(draft.subtest_id)) || Number(draft.subtest_id) < 1) errors.subtest_id = 'Pilih subtes yang tersedia.';
  }
  if (kind === 'subtest' && (!draft.category_id || !Number.isSafeInteger(Number(draft.category_id)) || Number(draft.category_id) < 1)) {
    errors.category_id = 'Pilih kategori yang tersedia.';
  }
  const orderIndex = Number(draft.order_index);
  if (!/^(0|[1-9]\d*)$/.test(draft.order_index.trim()) || !Number.isSafeInteger(orderIndex)) {
    errors.order_index = 'Urutan harus bilangan bulat nol atau lebih.';
  }
  return errors;
}

/** Compare normalized values, preserving explicit nulls while omitting untouched fields. */
export function lessonChanges<T extends object>(next: T, previous: T): Partial<T> {
  const before = previous as Record<string, unknown>;
  return Object.fromEntries(Object.entries(next).filter(([key, value]) => value !== before[key])) as Partial<T>;
}

export function lessonEditorError(error: unknown, kind?: LessonKind): string {
  if (error instanceof ApiError && error.status === 409) {
    if (kind === 'category') return 'Slug kategori sudah dipakai, atau kategori masih memiliki subtes. Periksa slug dan pastikan subtesnya sudah dihapus.';
    if (kind === 'subtest') return 'Slug subtes sudah dipakai dalam kategori ini, atau subtes masih memiliki chapter.';
    return 'Slug sudah dipakai. Pilih slug lain lalu simpan kembali.';
  }
  return adminErrorMessage(error);
}

export function lessonFieldErrors(error: unknown): LessonErrors {
  if (!(error instanceof ApiError)) return {};
  return Object.fromEntries(error.details.map(({ field, message }) => [field, message])) as LessonErrors;
}
