import { error, redirect } from '@sveltejs/kit';
import { getAttempt, getUserTryout, startAttempt } from '#lib/api/endpoints/tryout.ts';
import { ApiError } from '#lib/api/errors.ts';
import type { AttemptObject, TryoutUserDetail } from '#lib/api/types.ts';
import { loginHref } from '#lib/shared/validation/auth.ts';
import { reset } from '#lib/stores/session.svelte.ts';
import {
  clearActiveAttemptId,
  readActiveAttemptId,
  writeActiveAttemptId
} from '#lib/user/active-attempt.ts';
import { tryoutDetailHref, tryoutResultHref } from '#lib/user/tryout.ts';
import type { PageLoad } from './$types';

/**
 * Resolusi attempt aktif untuk `/tryout/[slug]/kerjakan` tanpa menaruh attempt id di URL:
 * 1. sessionStorage (reload cepat) -> GET attempt.
 * 2. detail tryout -> active_attempt_id -> GET attempt.
 * 3. POST attempts (200 resume / 201 baru) bila punya akses.
 * Attempt final langsung diarahkan ke halaman hasil; tanpa akses kembali ke detail (CTA paket).
 */
export const load: PageLoad = async ({ params, url }) => {
  const slug = params.slug;

  function toLogin(): never {
    reset();
    redirect(307, loginHref({ next: `${url.pathname}${url.search}` }));
  }

  async function loadDetail(): Promise<TryoutUserDetail> {
    try {
      return await getUserTryout(slug);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) toLogin();
      if (err instanceof ApiError && err.status === 404) error(404, 'Tryout tidak ditemukan');
      throw err;
    }
  }

  async function startNew(): Promise<AttemptObject> {
    try {
      return await startAttempt(slug);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) toLogin();
      if (err instanceof ApiError && err.status === 403) redirect(303, tryoutDetailHref(slug));
      if (err instanceof ApiError && err.status === 404) {
        error(404, err.message.trim() || 'Tryout tidak ditemukan');
      }
      throw err;
    }
  }

  async function fromAttemptId(
    attemptId: number,
    fromCache: boolean
  ): Promise<AttemptObject | null> {
    let attempt: AttemptObject;
    try {
      attempt = await getAttempt(attemptId);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) toLogin();
      if (err instanceof ApiError && err.status === 404) {
        clearActiveAttemptId(slug);
        return null;
      }
      throw err;
    }
    if (attempt.tryout.slug !== slug) {
      clearActiveAttemptId(slug);
      if (fromCache) return null;
      error(404, 'Attempt tidak ditemukan');
    }
    if (attempt.status !== 'in_progress') {
      clearActiveAttemptId(slug);
      redirect(303, tryoutResultHref(slug, attempt.id));
    }
    writeActiveAttemptId(slug, attempt.id);
    return attempt;
  }

  const cachedId = readActiveAttemptId(slug);
  if (cachedId !== null) {
    const cached = await fromAttemptId(cachedId, true);
    if (cached) return { attempt: cached, slug };
  }

  const detail = await loadDetail();
  if (detail.active_attempt_id !== null) {
    const active = await fromAttemptId(detail.active_attempt_id, false);
    if (active) return { attempt: active, slug };
  }
  if (!detail.has_access) {
    redirect(303, tryoutDetailHref(slug));
  }

  const started = await startNew();
  if (started.status !== 'in_progress') {
    clearActiveAttemptId(slug);
    redirect(303, tryoutResultHref(slug, started.id));
  }
  if (started.tryout.slug !== slug) error(404, 'Tryout tidak ditemukan');
  writeActiveAttemptId(slug, started.id);
  return { attempt: started, slug };
};
