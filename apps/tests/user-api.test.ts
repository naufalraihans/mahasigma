import { describe, expect, test } from 'bun:test';
import type { ApiClient, RequestOptions } from '#lib/api/client.ts';
import {
  changePassword,
  getDashboard,
  getProfile,
  listUserTryouts,
  updateProfile
} from '#lib/api/endpoints/user.ts';
import type { User, UserDashboard } from '#lib/api/types.ts';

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

const USER: User = {
  id: 1,
  email: 'admin@mahasigma.cloud',
  name: 'Admin',
  role: 'admin',
  is_active: true,
  email_verified_at: '2026-12-20T10:00:00+07:00',
  created_at: '2026-12-19T10:00:00+07:00',
  updated_at: '2026-12-20T10:00:00+07:00'
};

const DASHBOARD: UserDashboard = {
  attempts_total: 0,
  best_score: null,
  attempts: [],
  active_entitlements: [],
  subtest_scores: []
};

describe('endpoint user wave 1: method, path, body', () => {
  test('getDashboard: GET /v1/user/dashboard', async () => {
    const { client, calls } = createStubClient(() => DASHBOARD);
    expect(await getDashboard(client)).toEqual(DASHBOARD);
    expect(calls).toEqual([
      { method: 'get', path: '/v1/user/dashboard', payload: undefined, options: undefined }
    ]);
  });

  test('getProfile: GET /v1/user/profile', async () => {
    const { client, calls } = createStubClient(() => USER);
    expect(await getProfile(client)).toEqual(USER);
    expect(calls[0]).toEqual({
      method: 'get',
      path: '/v1/user/profile',
      payload: undefined,
      options: undefined
    });
  });

  test('updateProfile: PATCH /v1/user/profile hanya body {name}', async () => {
    const updated = { ...USER, name: 'Nama Baru' };
    const { client, calls } = createStubClient(() => updated);
    expect(await updateProfile({ name: 'Nama Baru' }, client)).toEqual(updated);
    expect(calls).toHaveLength(1);
    expect(calls[0]).toEqual({
      method: 'patch',
      path: '/v1/user/profile',
      payload: { name: 'Nama Baru' },
      options: undefined
    });
  });

  test('changePassword: POST /v1/user/profile/password body snake_case -> 204 undefined', async () => {
    const { client, calls } = createStubClient(() => undefined);
    const result = await changePassword(
      { current_password: 'lama12345', new_password: 'baru12345' },
      client
    );
    expect(result).toBeUndefined();
    expect(calls[0]).toEqual({
      method: 'post',
      path: '/v1/user/profile/password',
      payload: { current_password: 'lama12345', new_password: 'baru12345' },
      options: undefined
    });
  });

  test('listUserTryouts: GET /v1/user/tryouts mengembalikan {data}', async () => {
    const response = {
      data: [
        {
          id: 3,
          slug: 'tryout-snbt-1',
          title: 'Tryout SNBT 1',
          description: null,
          duration_minutes: 90,
          is_free: true,
          has_access: true,
          last_attempt: null
        }
      ]
    };
    const { client, calls } = createStubClient(() => response);
    expect(await listUserTryouts(client)).toEqual(response);
    expect(calls[0]).toEqual({
      method: 'get',
      path: '/v1/user/tryouts',
      payload: undefined,
      options: undefined
    });
  });
});
