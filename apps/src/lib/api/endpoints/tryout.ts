import type { ApiClient } from '#lib/api/client.ts';
import type { Page } from '#lib/api/client.ts';
import type {
  AnswerSaved,
  AttemptListParams,
  AttemptObject,
  AttemptResult,
  AttemptReview,
  AttemptSummary,
  TryoutUserDetail
} from '#lib/api/types.ts';

export type {
  AnswerSaved,
  AttemptAnswer,
  AttemptListParams,
  AttemptObject,
  AttemptOption,
  AttemptQuestion,
  AttemptResult,
  AttemptReview,
  AttemptSubtest,
  AttemptSubtestStatus,
  AttemptSummary,
  QuestionType,
  ReviewItem,
  ReviewOption,
  TryoutRef,
  TryoutSubtestPublic,
  TryoutUserDetail
} from '#lib/api/types.ts';

/**
 * Resolve client default secara dinamis supaya modul endpoint bisa diuji di `bun test`
 * dengan stub ApiClient tanpa modul virtual SvelteKit. Di browser memakai client.ts
 * yang sama (`credentials: 'include'`).
 */
async function resolveClient(client?: ApiClient): Promise<ApiClient> {
  if (client) return client;
  const mod = await import('#lib/api/client.ts');
  return {
    get: mod.get,
    post: mod.post,
    patch: mod.patch,
    put: mod.put,
    del: mod.del,
    upload: mod.upload,
    download: mod.download
  };
}

function segment(value: string | number): string {
  return encodeURIComponent(String(value));
}

/** GET /v1/user/tryouts/{slug} - detail tryout + attempt aktif/riwayat user. */
export async function getUserTryout(
  slug: string,
  client?: ApiClient
): Promise<TryoutUserDetail> {
  const api = await resolveClient(client);
  return api.get<TryoutUserDetail>(`/v1/user/tryouts/${segment(slug)}`);
}

/** POST /v1/user/tryouts/{slug}/attempts - mulai baru (201) atau lanjutkan in_progress (200). */
export async function startAttempt(slug: string, client?: ApiClient): Promise<AttemptObject> {
  const api = await resolveClient(client);
  return api.post<AttemptObject>(`/v1/user/tryouts/${segment(slug)}/attempts`);
}

/** GET /v1/user/attempts - riwayat attempt user (paginasi + filter opsional). */
export async function listAttempts(
  params: AttemptListParams = {},
  client?: ApiClient
): Promise<Page<AttemptSummary>> {
  const api = await resolveClient(client);
  const query: Record<string, string | number> = {};
  if (params.page !== undefined) query.page = params.page;
  if (params.per_page !== undefined) query.per_page = params.per_page;
  if (params.tryout_id !== undefined) query.tryout_id = params.tryout_id;
  if (params.status !== undefined) query.status = params.status;
  return api.get<Page<AttemptSummary>>('/v1/user/attempts', { query });
}

/** GET /v1/user/attempts/{attempt_id} - state attempt untuk resume (tanpa kunci jawaban). */
export async function getAttempt(attemptId: number, client?: ApiClient): Promise<AttemptObject> {
  const api = await resolveClient(client);
  return api.get<AttemptObject>(`/v1/user/attempts/${segment(attemptId)}`);
}

/** PATCH /v1/user/attempts/{attempt_id}/answers/{question_id} - upsert autosave jawaban. */
export async function saveAnswer(
  attemptId: number,
  questionId: number,
  answer: string[],
  client?: ApiClient
): Promise<AnswerSaved> {
  const api = await resolveClient(client);
  return api.patch<AnswerSaved>(
    `/v1/user/attempts/${segment(attemptId)}/answers/${segment(questionId)}`,
    { answer }
  );
}

/** POST /v1/user/attempts/{attempt_id}/submit - finalisasi attempt (idempotent). */
export async function submitAttempt(
  attemptId: number,
  client?: ApiClient
): Promise<AttemptResult> {
  const api = await resolveClient(client);
  return api.post<AttemptResult>(`/v1/user/attempts/${segment(attemptId)}/submit`);
}

/** POST /v1/user/attempts/{attempt_id}/subtests/finish - selesaikan subtes aktif lebih awal. */
export async function finishSubtest(
  attemptId: number,
  client?: ApiClient
): Promise<AttemptObject> {
  const api = await resolveClient(client);
  return api.post<AttemptObject>(`/v1/user/attempts/${segment(attemptId)}/subtests/finish`);
}

/** POST /v1/user/attempts/{attempt_id}/subtests/start - mulai subtes pending berikutnya. */
export async function startNextSubtest(
  attemptId: number,
  client?: ApiClient
): Promise<AttemptObject> {
  const api = await resolveClient(client);
  return api.post<AttemptObject>(`/v1/user/attempts/${segment(attemptId)}/subtests/start`);
}

/** GET /v1/user/attempts/{attempt_id}/result - skor final tanpa kunci jawaban. */
export async function getAttemptResult(
  attemptId: number,
  client?: ApiClient
): Promise<AttemptResult> {
  const api = await resolveClient(client);
  return api.get<AttemptResult>(`/v1/user/attempts/${segment(attemptId)}/result`);
}

/** GET /v1/user/attempts/{attempt_id}/review - pembahasan setelah attempt final. */
export async function getAttemptReview(
  attemptId: number,
  client?: ApiClient
): Promise<AttemptReview> {
  const api = await resolveClient(client);
  return api.get<AttemptReview>(`/v1/user/attempts/${segment(attemptId)}/review`);
}
