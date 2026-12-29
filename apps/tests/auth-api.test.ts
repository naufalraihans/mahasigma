import { describe, expect, test } from 'bun:test';
import type { ApiClient, RequestOptions } from '#lib/api/client.ts';
import {
  forgotPassword,
  getMe,
  login,
  logout,
  register,
  resendVerification,
  resetPassword,
  verifyEmail
} from '#lib/api/endpoints/auth.ts';
import { ApiError } from '#lib/api/errors.ts';
import type { User } from '#lib/api/types.ts';

type StubCall = {
  method: string;
  path: string;
  payload: unknown;
  options?: RequestOptions;
};

type StubResponder = (call: StubCall) => unknown | Promise<unknown>;

function createStubClient(respond: StubResponder): { client: ApiClient; calls: StubCall[] } {
  const calls: StubCall[] = [];

  async function invoke(
    method: string,
    path: string,
    payload?: unknown,
    options?: RequestOptions
  ): Promise<unknown> {
    const call: StubCall = { method, path, payload, options };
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

function makeUser(overrides: Partial<User> = {}): User {
  return {
    id: 7,
    email: 'budi@example.com',
    name: 'Budi',
    role: 'user',
    is_active: true,
    email_verified_at: '2026-12-20T10:00:00+07:00',
    created_at: '2026-12-19T10:00:00+07:00',
    updated_at: '2026-12-20T10:00:00+07:00',
    ...overrides
  };
}

describe('endpoint auth: method, path, body, dan respons', () => {
  test('register: POST /v1/auth/register body {email,password,name} -> 201 User', async () => {
    const user = makeUser({ email_verified_at: null });
    const { client, calls } = createStubClient(() => user);

    const result = await register(
      { email: 'budi@example.com', password: 'rahasia123', name: 'Budi' },
      client
    );

    expect(result).toEqual(user);
    expect(result.email_verified_at).toBeNull();
    expect(calls).toHaveLength(1);
    expect(calls[0]).toEqual({
      method: 'post',
      path: '/v1/auth/register',
      payload: { email: 'budi@example.com', password: 'rahasia123', name: 'Budi' },
      options: undefined
    });
  });

  test('login: POST /v1/auth/login body {email,password} -> 200 User (verified & unverified)', async () => {
    const verified = makeUser();
    const unverified = makeUser({ email_verified_at: null });
    const responses = [verified, unverified];
    const { client, calls } = createStubClient(() => responses.shift());

    const first = await login({ email: 'budi@example.com', password: 'rahasia123' }, client);
    const second = await login({ email: 'baru@example.com', password: 'rahasia456' }, client);

    expect(first).toEqual(verified);
    expect(second.email_verified_at).toBeNull();
    expect(calls.map((call) => [call.method, call.path])).toEqual([
      ['post', '/v1/auth/login'],
      ['post', '/v1/auth/login']
    ]);
    expect(calls[0].payload).toEqual({ email: 'budi@example.com', password: 'rahasia123' });
    expect(calls[1].payload).toEqual({ email: 'baru@example.com', password: 'rahasia456' });
  });

  test('logout: POST /v1/auth/logout tanpa body -> 204 undefined', async () => {
    const { client, calls } = createStubClient(() => undefined);

    const result = await logout(client);

    expect(result).toBeUndefined();
    expect(calls).toHaveLength(1);
    expect(calls[0].method).toBe('post');
    expect(calls[0].path).toBe('/v1/auth/logout');
    expect(calls[0].payload).toBeUndefined();
  });

  test('getMe: GET /v1/auth/me -> User', async () => {
    const user = makeUser();
    const { client, calls } = createStubClient(() => user);

    const result = await getMe(client);

    expect(result).toEqual(user);
    expect(calls).toHaveLength(1);
    expect(calls[0]).toEqual({
      method: 'get',
      path: '/v1/auth/me',
      payload: undefined,
      options: undefined
    });
  });

  test('verifyEmail: POST /v1/auth/verify-email body {token mentah} -> 200 {verified:true}', async () => {
    const rawToken = 'usr_abc+/= token';
    const { client, calls } = createStubClient(() => ({ verified: true }));

    const result = await verifyEmail(rawToken, client);

    expect(result).toEqual({ verified: true });
    expect(calls).toHaveLength(1);
    expect(calls[0].method).toBe('post');
    expect(calls[0].path).toBe('/v1/auth/verify-email');
    expect(calls[0].payload).toEqual({ token: rawToken });
  });

  test('resendVerification: POST /v1/auth/resend-verification body {email} -> 202 {sent:true}', async () => {
    const { client, calls } = createStubClient(() => ({ sent: true }));

    const result = await resendVerification('budi@example.com', client);

    expect(result).toEqual({ sent: true });
    expect(calls).toHaveLength(1);
    expect(calls[0]).toEqual({
      method: 'post',
      path: '/v1/auth/resend-verification',
      payload: { email: 'budi@example.com' },
      options: undefined
    });
  });

  test('forgotPassword: POST /v1/auth/forgot-password body {email} -> 202 {sent:true}', async () => {
    const { client, calls } = createStubClient(() => ({ sent: true }));

    const result = await forgotPassword('tidak-terdaftar@example.com', client);

    expect(result).toEqual({ sent: true });
    expect(calls).toHaveLength(1);
    expect(calls[0]).toEqual({
      method: 'post',
      path: '/v1/auth/forgot-password',
      payload: { email: 'tidak-terdaftar@example.com' },
      options: undefined
    });
  });

  test('resetPassword: POST /v1/auth/reset-password body {token,password} -> 200 {reset:true}', async () => {
    const rawToken = 'rst_xyz+/= token';
    const { client, calls } = createStubClient(() => ({ reset: true }));

    const result = await resetPassword({ token: rawToken, password: 'passwordBaru1' }, client);

    expect(result).toEqual({ reset: true });
    expect(calls).toHaveLength(1);
    expect(calls[0]).toEqual({
      method: 'post',
      path: '/v1/auth/reset-password',
      payload: { token: rawToken, password: 'passwordBaru1' },
      options: undefined
    });
  });
});

describe('endpoint auth: mapping error ApiError', () => {
  test('login 401 UNAUTHORIZED meneruskan ApiError apa adanya', async () => {
    const apiError = new ApiError(401, 'UNAUTHORIZED', 'Email atau password salah');
    const { client, calls } = createStubClient(() => {
      throw apiError;
    });

    let caught: unknown;
    try {
      await login({ email: 'budi@example.com', password: 'salah' }, client);
    } catch (error) {
      caught = error;
    }

    expect(caught).toBe(apiError);
    expect(caught).toBeInstanceOf(ApiError);
    expect((caught as ApiError).status).toBe(401);
    expect((caught as ApiError).code).toBe('UNAUTHORIZED');
    expect((caught as ApiError).message).toBe('Email atau password salah');
    expect(calls).toHaveLength(1);
  });

  test('register 409 CONFLICT, 429 TOO_MANY_REQUESTS, dan 500 INTERNAL_ERROR diteruskan', async () => {
    const errors = [
      new ApiError(409, 'CONFLICT', 'Email sudah terdaftar'),
      new ApiError(429, 'TOO_MANY_REQUESTS', 'Terlalu banyak permintaan. Coba lagi nanti'),
      new ApiError(500, 'INTERNAL_ERROR', 'Terjadi kesalahan internal')
    ];

    for (const apiError of errors) {
      const { client } = createStubClient(() => {
        throw apiError;
      });
      await expect(
        register({ email: 'budi@example.com', password: 'rahasia123', name: 'Budi' }, client)
      ).rejects.toBe(apiError);
    }
  });

  test('422 VALIDATION_ERROR mempertahankan details[] {field,message}', async () => {
    const details = [
      { field: 'email', message: 'Format email tidak valid' },
      { field: 'password', message: 'Password harus 8-72 byte dan minimal 8 karakter' }
    ];
    const apiError = new ApiError(422, 'VALIDATION_ERROR', 'Request tidak valid', details);
    const { client } = createStubClient(() => {
      throw apiError;
    });

    try {
      await register({ email: 'x', password: 'y', name: 'Budi' }, client);
      throw new Error('register seharusnya gagal');
    } catch (error) {
      expect(error).toBeInstanceOf(ApiError);
      const api = error as ApiError;
      expect(api.status).toBe(422);
      expect(api.code).toBe('VALIDATION_ERROR');
      expect(api.details).toEqual(details);
    }
  });

  test('verify-email & reset-password 400 BAD_REQUEST token invalid diteruskan', async () => {
    const verifyError = new ApiError(400, 'BAD_REQUEST', 'Token tidak valid atau kedaluwarsa');
    const resetError = new ApiError(400, 'BAD_REQUEST', 'Token tidak valid atau kedaluwarsa');

    const verifyStub = createStubClient(() => {
      throw verifyError;
    });
    await expect(verifyEmail('token-lama', verifyStub.client)).rejects.toBe(verifyError);

    const resetStub = createStubClient(() => {
      throw resetError;
    });
    await expect(
      resetPassword({ token: 'token-lama', password: 'passwordBaru1' }, resetStub.client)
    ).rejects.toBe(resetError);
  });

  test('getMe 401 berarti anon (ApiError UNAUTHORIZED)', async () => {
    const apiError = new ApiError(401, 'UNAUTHORIZED', 'Silakan login terlebih dahulu');
    const { client } = createStubClient(() => {
      throw apiError;
    });

    await expect(getMe(client)).rejects.toMatchObject({
      status: 401,
      code: 'UNAUTHORIZED',
      details: []
    });
  });
});
