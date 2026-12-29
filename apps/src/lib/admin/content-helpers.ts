import { ApiError } from '#lib/api/errors.ts';
import { adminErrorMessage } from '#lib/admin/helpers.ts';
import type {
  Degree,
  MajorAdmin,
  MajorInput,
  ReviewAdmin,
  ReviewInput,
  UniversityAdmin,
  UniversityInput
} from '#lib/api/types/admin-content.ts';

export const CONTENT_INPUT = 'min-h-11 w-full min-w-0 rounded-xl border border-border bg-background px-3 py-2.5 text-base outline-none focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-primary/20 disabled:opacity-60 aria-[invalid=true]:border-destructive';
export const CONTENT_BUTTON = 'inline-flex min-h-11 items-center justify-center gap-2 rounded-xl border border-border px-4 py-2 text-sm font-semibold transition-colors hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';
export const CONTENT_PRIMARY = 'inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-primary px-4 py-2 text-sm font-bold text-primary-foreground transition-colors hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';

export type ContentErrors = Record<string, string>;
export type UniversityDraft = Record<'slug' | 'name' | 'short_name' | 'city' | 'province' | 'logo_url' | 'website_url' | 'description', string>;
export type MajorDraft = { name: string; degree: Degree; description: string; passing_grade: string };
export type ReviewDraft = { user_id: string; author_name: string; author_school: string; rating: string; content: string; is_published: boolean };

export function universityDraft(item?: UniversityAdmin): UniversityDraft {
  return {
    slug: item?.slug ?? '', name: item?.name ?? '', short_name: item?.short_name ?? '',
    city: item?.city ?? '', province: item?.province ?? '', logo_url: item?.logo_url ?? '',
    website_url: item?.website_url ?? '', description: item?.description ?? ''
  };
}

const nullableText = (value: string): string | null => value.trim() || null;

export function universityInput(draft: UniversityDraft): UniversityInput {
  return {
    slug: draft.slug.trim(), name: draft.name.trim(), short_name: nullableText(draft.short_name),
    city: nullableText(draft.city), province: nullableText(draft.province), logo_url: nullableText(draft.logo_url),
    website_url: nullableText(draft.website_url), description: nullableText(draft.description)
  };
}

export function universityErrors(draft: UniversityDraft): ContentErrors {
  const errors: ContentErrors = {};
  if (!draft.slug.trim()) errors.slug = 'Slug kampus wajib diisi.';
  if (!draft.name.trim()) errors.name = 'Nama kampus wajib diisi.';
  return errors;
}

export function majorDraft(item?: MajorAdmin): MajorDraft {
  return { name: item?.name ?? '', degree: item?.degree ?? 'S1', description: item?.description ?? '', passing_grade: item?.passing_grade?.toString() ?? '' };
}

export function majorInput(draft: MajorDraft): MajorInput {
  return { name: draft.name.trim(), degree: draft.degree, description: nullableText(draft.description), passing_grade: draft.passing_grade.trim() ? Number(draft.passing_grade) : null };
}

export function majorErrors(draft: MajorDraft): ContentErrors {
  const errors: ContentErrors = {};
  if (!draft.name.trim()) errors.name = 'Nama program studi wajib diisi.';
  if (!['S1', 'D3', 'D4'].includes(draft.degree)) errors.degree = 'Pilih S1, D3, atau D4.';
  if (draft.passing_grade.trim() && !Number.isFinite(Number(draft.passing_grade))) errors.passing_grade = 'Passing grade harus berupa angka.';
  return errors;
}

export function reviewDraft(item?: ReviewAdmin): ReviewDraft {
  return { user_id: item?.user_id?.toString() ?? '', author_name: item?.author_name ?? '', author_school: item?.author_school ?? '', rating: item?.rating.toString() ?? '5', content: item?.content ?? '', is_published: item?.is_published ?? false };
}

export function reviewInput(draft: ReviewDraft): ReviewInput {
  return { user_id: draft.user_id.trim() ? Number(draft.user_id) : null, author_name: draft.author_name.trim(), author_school: nullableText(draft.author_school), rating: Number(draft.rating), content: draft.content.trim(), is_published: draft.is_published };
}

export function reviewErrors(draft: ReviewDraft): ContentErrors {
  const errors: ContentErrors = {};
  if (!draft.author_name.trim()) errors.author_name = 'Nama penulis wajib diisi.';
  if (!draft.content.trim()) errors.content = 'Isi testimoni wajib diisi.';
  const rating = Number(draft.rating);
  if (!draft.rating.trim() || !Number.isInteger(rating) || rating < 1 || rating > 5) errors.rating = 'Rating harus bilangan bulat 1 sampai 5.';
  const userId = Number(draft.user_id);
  if (draft.user_id.trim() && (!/^[1-9]\d*$/.test(draft.user_id.trim()) || !Number.isSafeInteger(userId))) errors.user_id = 'ID pengguna harus bilangan bulat positif atau kosong.';
  return errors;
}

/** Omit untouched fields, send null to clear, retain strings/numbers to replace. */
export function contentChanges<T extends object>(input: T, draft: object, baseline: object): Partial<T> {
  const current = draft as Record<string, unknown>;
  const previous = baseline as Record<string, unknown>;
  return Object.fromEntries(Object.entries(input).filter(([key]) => current[key] !== previous[key])) as Partial<T>;
}

export function publishedFilter(search: URLSearchParams): boolean | undefined {
  const value = search.get('is_published');
  return value === 'true' ? true : value === 'false' ? false : undefined;
}

export function contentApiErrors(error: unknown): ContentErrors {
  if (!(error instanceof ApiError)) return {};
  return Object.fromEntries(error.details.map((detail) => [detail.field, detail.message]));
}

export function contentError(error: unknown, slugConflict = false): string {
  if (error instanceof ApiError && error.status === 409 && slugConflict) return 'Slug kampus sudah digunakan. Pilih slug lain lalu simpan kembali.';
  return adminErrorMessage(error);
}

/** Native dialog handles focus trapping; restore the original trigger on destroy. */
export function contentModal(node: HTMLDialogElement): { destroy(): void } {
  const previousFocus = document.activeElement;
  node.showModal();
  queueMicrotask(() => node.querySelector<HTMLElement>('[data-dialog-heading]')?.focus());
  return {
    destroy() {
      node.close();
      if (previousFocus instanceof HTMLElement && previousFocus.isConnected) previousFocus.focus();
    }
  };
}

export function focusContentError(form: HTMLFormElement | undefined): void {
  queueMicrotask(() => {
    const target = form?.querySelector<HTMLElement>('[aria-invalid="true"], [role="alert"]')
      ?? form?.closest('dialog')?.querySelector<HTMLElement>('[role="alert"]');
    target?.focus();
  });
}
