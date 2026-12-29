import { describe, expect, test } from 'bun:test';
import type { ApiClient, RequestOptions } from '#lib/api/client.ts';
import {
  finishSubtest,
  getAttempt,
  getAttemptResult,
  getAttemptReview,
  getUserTryout,
  listAttempts,
  saveAnswer,
  startAttempt,
  startNextSubtest,
  submitAttempt
} from '#lib/api/endpoints/tryout.ts';
import type { Page } from '#lib/api/client.ts';
import type { AnswerSaved, AttemptObject, AttemptResult, AttemptSummary } from '#lib/api/types.ts';

type StubCall = {
  method: string;
  path: string;
  payload: unknown;
  options?: RequestOptions;
};

function createStubClient(respond: (call: StubCall) => unknown): {
  client: ApiClient;
  calls: StubCall[];
} {
  const calls: StubCall[] = [];

  async function invoke(
    method: string,
    path: string,
    payload?: unknown,
    options?: RequestOptions
  ): Promise<unknown> {
    const call = { method, path, payload, options };
    calls.push(call);
    return respond(call);
  }

  const client = {
    get: (path: string, options?: RequestOptions) => invoke('get', path, undefined, options),
    post: (path: string, body?: unknown, options?: RequestOptions) =>
      invoke('post', path, body, options),
    patch: (path: string, body?: unknown, options?: RequestOptions) =>
      invoke('patch', path, body, options),
    put: (path: string, body?: unknown, options?: RequestOptions) =>
      invoke('put', path, body, options),
    del: (path: string, options?: RequestOptions) => invoke('del', path, undefined, options),
    upload: (path: string, form: FormData, options?: RequestOptions) =>
      invoke('upload', path, form, options)
  } as unknown as ApiClient;

  return { client, calls };
}

describe('endpoint tryout wave 2a: method, path, body, query', () => {
  test('getUserTryout: GET /v1/user/tryouts/{slug} dengan slug ter-encode', async () => {
    const detail = { id: 1, slug: 'tryout-snbt-1', title: 'Tryout SNBT 1' };
    const { client, calls } = createStubClient(() => detail);
    expect(await getUserTryout('tryout-snbt-1', client)).toEqual(detail as never);
    expect(await getUserTryout('a b/c', client)).toEqual(detail as never);
    expect(calls[0]).toEqual({
      method: 'get',
      path: '/v1/user/tryouts/tryout-snbt-1',
      payload: undefined,
      options: undefined
    });
    expect(calls[1]).toEqual({
      method: 'get',
      path: '/v1/user/tryouts/a%20b%2Fc',
      payload: undefined,
      options: undefined
    });
  });

  test('startAttempt: POST /v1/user/tryouts/{slug}/attempts tanpa body', async () => {
    const attempt = { id: 12 } as AttemptObject;
    const { client, calls } = createStubClient(() => attempt);
    expect(await startAttempt('tryout-snbt-1', client)).toEqual(attempt);
    expect(calls).toEqual([
      {
        method: 'post',
        path: '/v1/user/tryouts/tryout-snbt-1/attempts',
        payload: undefined,
        options: undefined
      }
    ]);
  });

  test('listAttempts: GET /v1/user/attempts dengan query hanya yang terisi', async () => {
    const page: Page<AttemptSummary> = {
      data: [],
      meta: { page: 2, per_page: 20, total: 0, total_pages: 0 }
    };
    const { client, calls } = createStubClient(() => page);
    expect(await listAttempts({ page: 2, per_page: 20 }, client)).toEqual(page);
    expect(await listAttempts({}, client)).toEqual(page);
    expect(
      await listAttempts(
        { page: 3, per_page: 50, tryout_id: 7, status: 'submitted' },
        client
      )
    ).toEqual(page);

    expect(calls[0]).toEqual({
      method: 'get',
      path: '/v1/user/attempts',
      payload: undefined,
      options: { query: { page: 2, per_page: 20 } }
    });
    expect(calls[1]).toEqual({
      method: 'get',
      path: '/v1/user/attempts',
      payload: undefined,
      options: { query: {} }
    });
    expect(calls[2]).toEqual({
      method: 'get',
      path: '/v1/user/attempts',
      payload: undefined,
      options: { query: { page: 3, per_page: 50, tryout_id: 7, status: 'submitted' } }
    });
  });

  test('getAttempt: GET /v1/user/attempts/{attempt_id}', async () => {
    const attempt = { id: 42 } as AttemptObject;
    const { client, calls } = createStubClient(() => attempt);
    expect(await getAttempt(42, client)).toEqual(attempt);
    expect(calls[0]).toEqual({
      method: 'get',
      path: '/v1/user/attempts/42',
      payload: undefined,
      options: undefined
    });
  });

  test('saveAnswer: PATCH /v1/user/attempts/{id}/answers/{qid} body {answer}', async () => {
    const saved = { question_id: 9 } as AnswerSaved;
    const { client, calls } = createStubClient(() => saved);
    expect(await saveAnswer(42, 9, ['A', 'C'], client)).toEqual(saved);
    expect(calls[0]).toEqual({
      method: 'patch',
      path: '/v1/user/attempts/42/answers/9',
      payload: { answer: ['A', 'C'] },
      options: undefined
    });
  });

  test('submitAttempt: POST /v1/user/attempts/{id}/submit tanpa body', async () => {
    const result = { attempt_id: 42, status: 'submitted' } as AttemptResult;
    const { client, calls } = createStubClient(() => result);
    expect(await submitAttempt(42, client)).toEqual(result);
    expect(calls[0]).toEqual({
      method: 'post',
      path: '/v1/user/attempts/42/submit',
      payload: undefined,
      options: undefined
    });
  });

  test('finishSubtest & startNextSubtest: POST /subtests/finish dan /subtests/start tanpa body', async () => {
    const attempt = {
      id: 42,
      status: 'in_progress',
      expires_at: null,
      current_subtest: 'PU',
      subtests: [
        {
          subtest: 'PU',
          order_index: 0,
          duration_minutes: 20,
          status: 'in_progress',
          started_at: '2026-12-21T10:00:00+07:00',
          expires_at: '2026-12-21T10:20:30+07:00',
          ended_at: null,
          question_count: 3
        }
      ]
    } as AttemptObject;
    const { client, calls } = createStubClient(() => attempt);
    expect(await finishSubtest(42, client)).toEqual(attempt);
    expect(await startNextSubtest(42, client)).toEqual(attempt);
    expect(calls).toEqual([
      {
        method: 'post',
        path: '/v1/user/attempts/42/subtests/finish',
        payload: undefined,
        options: undefined
      },
      {
        method: 'post',
        path: '/v1/user/attempts/42/subtests/start',
        payload: undefined,
        options: undefined
      }
    ]);
  });

  test('AnswerSaved dan AttemptObject menerima field mode subtest yang nullable', () => {
    const saved: AnswerSaved = {
      question_id: 9,
      answered_at: '2026-12-21T10:00:01+07:00',
      updated_at: '2026-12-21T10:00:01+07:00',
      server_time: '2026-12-21T10:00:01+07:00',
      expires_at: null,
      status: 'in_progress',
      current_subtest: 'PU',
      subtest_expires_at: '2026-12-21T10:20:30+07:00'
    };
    const legacySaved: AnswerSaved = { ...saved, current_subtest: null, subtest_expires_at: null };
    expect(saved.expires_at).toBeNull();
    expect(saved.subtest_expires_at).toContain('10:20:30');
    expect(legacySaved.current_subtest).toBeNull();
  });

  test('getAttemptResult & getAttemptReview: GET result/review', async () => {
    const result = { attempt_id: 42 } as AttemptResult;
    const review = { attempt_id: 42, items: [] } as never;
    const { client, calls } = createStubClient((call) =>
      call.path.endsWith('/review') ? review : result
    );
    expect(await getAttemptResult(42, client)).toEqual(result);
    expect(await getAttemptReview(42, client)).toEqual(review);
    expect(calls.map((call) => call.path)).toEqual([
      '/v1/user/attempts/42/result',
      '/v1/user/attempts/42/review'
    ]);
    expect(calls.every((call) => call.method === 'get')).toBe(true);
  });
});
