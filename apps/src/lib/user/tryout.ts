import { ApiError } from '#lib/api/errors.ts';
import type {
  QuestionType,
  TryoutAccess,
  TryoutSubtestPublic,
  TryoutUserDetail
} from '#lib/api/types.ts';
import { DEFAULT_PER_PAGE, buildListHref } from '#lib/shared/pagination.ts';

export type TryoutTab = 'tersedia' | 'riwayat';

export const DEFAULT_TRYOUT_TAB: TryoutTab = 'tersedia';

/** Tab `/tryout` dari query `?tab=`; nilai tak dikenal jatuh ke "tersedia". */
export function parseTryoutTab(raw: string | null | undefined): TryoutTab {
  return raw === 'riwayat' ? 'riwayat' : DEFAULT_TRYOUT_TAB;
}

/** URL halaman daftar tryout; tab default "tersedia" tidak ditulis ke query. */
export function tryoutListHref(
  options: { tab?: TryoutTab; page?: number; perPage?: number } = {}
): string {
  const tab = options.tab ?? DEFAULT_TRYOUT_TAB;
  return buildListHref('/tryout', {
    filters: tab === 'riwayat' ? { tab: 'riwayat' } : {},
    page: options.page ?? 1,
    perPage: options.perPage ?? DEFAULT_PER_PAGE,
    defaultPerPage: DEFAULT_PER_PAGE
  });
}

export function tryoutDetailHref(slug: string): string {
  return `/tryout/${encodeURIComponent(slug)}`;
}

/** URL halaman pengerjaan; attempt id sengaja tidak pernah masuk URL. */
export function tryoutWorkHref(slug: string): string {
  return `${tryoutDetailHref(slug)}/kerjakan`;
}

export function tryoutResultHref(slug: string, attemptId: number): string {
  return `${tryoutDetailHref(slug)}/hasil?attempt=${encodeURIComponent(String(attemptId))}`;
}

export function tryoutReviewHref(slug: string, attemptId: number): string {
  return `${tryoutDetailHref(slug)}/pembahasan?attempt=${encodeURIComponent(String(attemptId))}`;
}

/** Katalog paket publik tempat CTA upsell diarahkan (API tidak memetakan tryout -> paket). */
export function tryoutShopHref(): string {
  return '/shop';
}

export type TryoutAction = 'continue' | 'start' | 'locked';

/** Aksi kartu `/tryout`: attempt in_progress selalu bisa dilanjutkan walau akses berubah. */
export function tryoutCardAction(
  tryout: Pick<TryoutAccess, 'has_access' | 'last_attempt'>
): TryoutAction {
  if (tryout.last_attempt?.status === 'in_progress') return 'continue';
  return tryout.has_access ? 'start' : 'locked';
}

/** Aksi halaman detail: utamakan attempt aktif, lalu akses, selain itu upsell paket. */
export function tryoutDetailAction(
  tryout: Pick<TryoutUserDetail, 'has_access' | 'active_attempt_id'>
): TryoutAction {
  if (tryout.active_attempt_id !== null) return 'continue';
  return tryout.has_access ? 'start' : 'locked';
}

export function tryoutAccessLabel(isFree: boolean): 'Gratis' | 'Berbayar' {
  return isFree ? 'Gratis' : 'Berbayar';
}

export function formatTryoutDuration(minutes: number): string {
  if (!Number.isFinite(minutes) || minutes <= 0) return 'Durasi tidak tersedia';
  return `${Math.round(minutes)} menit`;
}

/** Subtes publik terurut sesuai order_index; aman untuk respons lama tanpa subtests. */
export function orderedPublicSubtests(
  subtests: readonly TryoutSubtestPublic[] | null | undefined
): TryoutSubtestPublic[] {
  return [...(subtests ?? [])].sort(
    (left, right) =>
      left.order_index - right.order_index || left.name.localeCompare(right.name, 'id')
  );
}

/** Total durasi tryout = jumlah durasi subtes bila ada; fallback duration_minutes. */
export function tryoutTotalDuration(tryout: {
  duration_minutes: number;
  subtests?: readonly TryoutSubtestPublic[] | null;
}): number {
  const subtests = tryout.subtests ?? [];
  if (subtests.length > 0) {
    const total = subtests.reduce(
      (sum, subtest) =>
        sum + (Number.isFinite(subtest.duration_minutes) && subtest.duration_minutes > 0
          ? subtest.duration_minutes
          : 0),
      0
    );
    if (total > 0) return total;
  }
  return tryout.duration_minutes;
}

export function tryoutActionStatusLabel(action: TryoutAction): string {
  if (action === 'continue') return 'Sedang dikerjakan';
  if (action === 'start') return 'Bisa dikerjakan';
  return 'Perlu paket';
}

export function tryoutQuestionTypeLabel(type: QuestionType): string {
  switch (type) {
    case 'single_choice':
      return 'Pilihan tunggal';
    case 'multi_choice':
      return 'Pilihan ganda';
    case 'true_false':
      return 'Benar atau salah';
    case 'short_text':
      return 'Isian singkat';
    default:
      return 'Soal';
  }
}

export type TryoutErrorKind =
  | 'unauthorized'
  | 'package_required'
  | 'forbidden'
  | 'not_found'
  | 'attempt_expired'
  | 'attempt_final'
  | 'attempt_not_finished'
  | 'attempt_incomplete'
  | 'subtest_expired'
  | 'no_active_subtest'
  | 'question_not_in_active_subtest'
  | 'subtest_not_supported'
  | 'conflict'
  | 'validation'
  | 'rate_limited'
  | 'network'
  | 'server'
  | 'unknown';

export type TryoutErrorAction =
  | 'login'
  | 'shop'
  | 'detail'
  | 'result'
  | 'work'
  | 'resync'
  | 'retry'
  | 'none';

export type TryoutErrorInfo = {
  kind: TryoutErrorKind;
  status: number | null;
  code: string;
  message: string;
  action: TryoutErrorAction;
};

/**
 * Pemetaan error API tryout/attempt ke keputusan UI:
 * 403 PAKET_DIPERLUKAN -> upsell `/shop`; 409 ATTEMPT_EXPIRED/ATTEMPT_FINAL -> halaman hasil;
 * 409 ATTEMPT_BELUM_SELESAI -> kembali ke pengerjaan; 404 -> detail; 401 -> login.
 */
export function classifyTryoutError(
  error: unknown,
  fallback = 'Terjadi kesalahan. Coba lagi ya.'
): TryoutErrorInfo {
  if (!(error instanceof ApiError)) {
    return { kind: 'unknown', status: null, code: '', message: fallback, action: 'none' };
  }
  const message = error.message.trim() || fallback;
  const base = { status: error.status, code: error.code, message };

  if (error.status === 401) return { ...base, kind: 'unauthorized', action: 'login' };
  if (error.status === 0) return { ...base, kind: 'network', action: 'retry' };
  if (error.status === 403) {
    if (error.code === 'PAKET_DIPERLUKAN') {
      return { ...base, kind: 'package_required', action: 'shop' };
    }
    return { ...base, kind: 'forbidden', action: 'none' };
  }
  if (error.status === 404) return { ...base, kind: 'not_found', action: 'detail' };
  if (error.status === 409) {
    if (error.code === 'ATTEMPT_EXPIRED') {
      return { ...base, kind: 'attempt_expired', action: 'result' };
    }
    if (error.code === 'ATTEMPT_FINAL') {
      return { ...base, kind: 'attempt_final', action: 'result' };
    }
    if (error.code === 'ATTEMPT_BELUM_SELESAI') {
      return { ...base, kind: 'attempt_not_finished', action: 'work' };
    }
    if (error.code === 'ATTEMPT_INCOMPLETE') {
      return { ...base, kind: 'attempt_incomplete', action: 'work' };
    }
    if (error.code === 'SUBTEST_EXPIRED') {
      return { ...base, kind: 'subtest_expired', action: 'resync' };
    }
    if (error.code === 'NO_ACTIVE_SUBTEST') {
      return { ...base, kind: 'no_active_subtest', action: 'resync' };
    }
    if (error.code === 'QUESTION_NOT_IN_ACTIVE_SUBTEST') {
      return { ...base, kind: 'question_not_in_active_subtest', action: 'resync' };
    }
    if (error.code === 'SUBTEST_NOT_SUPPORTED') {
      return { ...base, kind: 'subtest_not_supported', action: 'resync' };
    }
    return { ...base, kind: 'conflict', action: 'result' };
  }
  if (error.status === 422) return { ...base, kind: 'validation', action: 'none' };
  if (error.status === 429) return { ...base, kind: 'rate_limited', action: 'retry' };
  if (error.status >= 500) return { ...base, kind: 'server', action: 'retry' };
  return { ...base, kind: 'unknown', action: 'none' };
}
