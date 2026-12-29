import { redirect } from '@sveltejs/kit';
import {
  getAttemptResult,
  getAttemptReview,
  getUserTryout,
  listAttempts
} from '#lib/api/endpoints/tryout.ts';
import { ApiError } from '#lib/api/errors.ts';
import type { AttemptResult, AttemptReview } from '#lib/api/types.ts';
import { loginHref } from '#lib/shared/validation/auth.ts';
import { reset } from '#lib/stores/session.svelte.ts';
import {
  canViewAttemptReview,
  classifyAttemptViewError,
  parseAttemptQuery,
  pickLatestFinalAttempt,
  readScoreBreakdown,
  type AttemptViewProblem,
  type ScoreBreakdownSummary
} from '#lib/user/attempt-view.ts';

export type AttemptProblemData = {
  state: 'problem';
  slug: string;
  problem: AttemptViewProblem;
  detail: string;
};

export type HasilPageData =
  | {
      state: 'ready';
      slug: string;
      result: AttemptResult;
      breakdown: ScoreBreakdownSummary;
      canReview: boolean;
    }
  | AttemptProblemData;

export type PembahasanPageData =
  | { state: 'ready'; slug: string; review: AttemptReview }
  | AttemptProblemData;

type ProblemResult = { problem: AttemptViewProblem; detail: string };

function failLoad(error: unknown, url: URL, fallback: string): ProblemResult {
  if (error instanceof ApiError && error.status === 401) {
    reset();
    redirect(307, loginHref({ next: `${url.pathname}${url.search}` }));
  }
  const info = classifyAttemptViewError(error, fallback);
  return { problem: info.kind, detail: info.message };
}

/**
 * Resolusi attempt untuk halaman hasil/pembahasan:
 * - `?attempt=<id>` valid -> pakai id itu (kepemilikan & slug dicek lewat endpoint detail).
 * - `?attempt` ada tapi aneh -> state `invalid` tanpa request.
 * - query kosong -> cari attempt final terbaru tryout ini dari riwayat `submitted` + `expired`
 *   (dua request karena filter status hanya menerima satu nilai) lalu pilih yang terbaru.
 */
async function resolveAttemptId(
  slug: string,
  url: URL
): Promise<{ ok: true; id: number } | ({ ok: false } & ProblemResult)> {
  const query = parseAttemptQuery(url.searchParams);
  if (query.kind === 'invalid') return { ok: false, problem: 'invalid', detail: '' };
  if (query.kind === 'valid') return { ok: true, id: query.id };

  let tryoutId: number;
  try {
    const detail = await getUserTryout(slug);
    tryoutId = detail.id;
  } catch (err) {
    return { ok: false, ...failLoad(err, url, 'Gagal memuat data tryout.') };
  }

  try {
    const [submitted, expired] = await Promise.all([
      listAttempts({ tryout_id: tryoutId, status: 'submitted', page: 1, per_page: 100 }),
      listAttempts({ tryout_id: tryoutId, status: 'expired', page: 1, per_page: 100 })
    ]);
    const candidates = [
      ...(Array.isArray(submitted.data) ? submitted.data : []),
      ...(Array.isArray(expired.data) ? expired.data : [])
    ];
    const latest = pickLatestFinalAttempt(candidates);
    if (!latest) return { ok: false, problem: 'empty', detail: '' };
    return { ok: true, id: latest.id };
  } catch (err) {
    return { ok: false, ...failLoad(err, url, 'Gagal memuat riwayat attempt.') };
  }
}

export async function loadHasilData(slug: string, url: URL): Promise<HasilPageData> {
  const target = await resolveAttemptId(slug, url);
  if (!target.ok) {
    return { state: 'problem', slug, problem: target.problem, detail: target.detail };
  }
  try {
    const result = await getAttemptResult(target.id);
    if (!result || result.tryout?.slug !== slug) {
      return {
        state: 'problem',
        slug,
        problem: 'not_found',
        detail: 'Attempt ini bukan milik tryout yang sedang dibuka.'
      };
    }
    return {
      state: 'ready',
      slug,
      result,
      breakdown: readScoreBreakdown(result.score_breakdown),
      canReview: canViewAttemptReview(result.status)
    };
  } catch (err) {
    return { state: 'problem', slug, ...failLoad(err, url, 'Gagal memuat hasil tryout.') };
  }
}

export async function loadPembahasanData(slug: string, url: URL): Promise<PembahasanPageData> {
  const target = await resolveAttemptId(slug, url);
  if (!target.ok) {
    return { state: 'problem', slug, problem: target.problem, detail: target.detail };
  }
  try {
    const review = await getAttemptReview(target.id);
    if (!review || review.tryout?.slug !== slug) {
      return {
        state: 'problem',
        slug,
        problem: 'not_found',
        detail: 'Attempt ini bukan milik tryout yang sedang dibuka.'
      };
    }
    if (!canViewAttemptReview(review.status)) {
      return {
        state: 'problem',
        slug,
        problem: 'not_finished',
        detail: 'Pembahasan baru tersedia setelah seluruh attempt selesai.'
      };
    }
    return { state: 'ready', slug, review };
  } catch (err) {
    return {
      state: 'problem',
      slug,
      ...failLoad(err, url, 'Gagal memuat pembahasan tryout.')
    };
  }
}
