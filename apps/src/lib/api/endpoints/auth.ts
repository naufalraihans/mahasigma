import type { ApiClient } from '#lib/api/client.ts';
import { normalizeApiBaseUrl } from '#lib/api/base-url.ts';
import type {
  ForgotPasswordInput,
  LoginInput,
  RegisterInput,
  ResetPasswordInput,
  ResetPasswordResponse,
  ResendVerificationInput,
  SentResponse,
  User,
  VerifyEmailInput,
  VerifyEmailResponse
} from '#lib/api/types.ts';
import { DEFAULT_NEXT, safeNext } from '#lib/shared/validation/auth.ts';

export const GOOGLE_START_PATH = '/v1/auth/google/start';

export type {
  ForgotPasswordInput,
  LoginInput,
  RegisterInput,
  ResetPasswordInput,
  ResetPasswordResponse,
  ResendVerificationInput,
  SentResponse,
  User,
  UserRole,
  VerifyEmailInput,
  VerifyEmailResponse
} from '#lib/api/types.ts';

/**
 * Client default di-import dinamis supaya modul endpoint ini tetap bisa dimuat
 * di `bun test` dengan stub ApiClient tanpa modul virtual SvelteKit `$app/env/public`.
 * Di browser, import dinamis memakai modul client.ts yang sama (credentials: 'include').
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

/**
 * POST /v1/auth/register - 201 User tanpa session; email verifikasi dikirim terpisah.
 * Error: 409 CONFLICT, 422 VALIDATION_ERROR (details[]), 429, 500 (email gagal terkirim).
 */
export async function register(input: RegisterInput, client?: ApiClient): Promise<User> {
  const api = await resolveClient(client);
  const body: RegisterInput = {
    email: input.email,
    password: input.password,
    name: input.name
  };
  return api.post<User>('/v1/auth/register', body);
}

/**
 * POST /v1/auth/login - 200 User + Set-Cookie session (HttpOnly).
 * User belum verifikasi tetap 200 dengan email_verified_at null + session terbatas.
 */
export async function login(input: LoginInput, client?: ApiClient): Promise<User> {
  const api = await resolveClient(client);
  const body: LoginInput = { email: input.email, password: input.password };
  return api.post<User>('/v1/auth/login', body);
}

/** POST /v1/auth/logout - 204 tanpa body (client mengembalikan undefined). */
export async function logout(client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.post<void>('/v1/auth/logout');
}

/** GET /v1/auth/me - user yang sedang login (browser, cookie session); 401 berarti anon. */
export async function getMe(client?: ApiClient): Promise<User> {
  const api = await resolveClient(client);
  return api.get<User>('/v1/auth/me');
}

/** POST /v1/auth/verify-email - token dikirim mentah; 200 { verified: true }, 400 token invalid. */
export async function verifyEmail(token: string, client?: ApiClient): Promise<VerifyEmailResponse> {
  const api = await resolveClient(client);
  const body: VerifyEmailInput = { token };
  return api.post<VerifyEmailResponse>('/v1/auth/verify-email', body);
}

/** POST /v1/auth/resend-verification - tanpa auth; 202 { sent: true } selalu untuk email valid. */
export async function resendVerification(
  email: string,
  client?: ApiClient
): Promise<SentResponse> {
  const api = await resolveClient(client);
  const body: ResendVerificationInput = { email };
  return api.post<SentResponse>('/v1/auth/resend-verification', body);
}

/** POST /v1/auth/forgot-password - 202 { sent: true } selalu (anti-enumeration). */
export async function forgotPassword(email: string, client?: ApiClient): Promise<SentResponse> {
  const api = await resolveClient(client);
  const body: ForgotPasswordInput = { email };
  return api.post<SentResponse>('/v1/auth/forgot-password', body);
}

/** POST /v1/auth/reset-password - 200 { reset: true }; 400 token invalid; tidak membuat session. */
export async function resetPassword(
  input: ResetPasswordInput,
  client?: ApiClient
): Promise<ResetPasswordResponse> {
  const api = await resolveClient(client);
  const body: ResetPasswordInput = { token: input.token, password: input.password };
  return api.post<ResetPasswordResponse>('/v1/auth/reset-password', body);
}

/**
 * URL absolut mulai Google OAuth (top-level navigation via `<a href>`, bukan fetch).
 * `next` hanya path internal yang aman; nilai kosong/tidak aman fallback ke `/dashboard`.
 */
export function buildGoogleStartUrl(
  baseUrl: string | null | undefined,
  next?: string | null
): string {
  const base = normalizeApiBaseUrl(baseUrl);
  const url = new URL(`${base}${GOOGLE_START_PATH}`);
  url.searchParams.set('next', safeNext(next, DEFAULT_NEXT));
  return url.toString();
}
