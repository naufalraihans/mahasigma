import type { ApiClient } from '#lib/api/client.ts';
import type {
  ChangePasswordInput,
  TryoutAccess,
  UpdateProfileInput,
  User,
  UserDashboard
} from '#lib/api/types.ts';

export type {
  AttemptStatus,
  AttemptSummary,
  ChangePasswordInput,
  Entitlement,
  SubtestScore,
  TryoutAccess,
  TryoutUserDetail,
  UpdateProfileInput,
  UserDashboard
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

/** GET /v1/user/dashboard - ringkasan progres user. */
export async function getDashboard(client?: ApiClient): Promise<UserDashboard> {
  const api = await resolveClient(client);
  return api.get<UserDashboard>('/v1/user/dashboard');
}

/** GET /v1/user/profile - profil user yang login. */
export async function getProfile(client?: ApiClient): Promise<User> {
  const api = await resolveClient(client);
  return api.get<User>('/v1/user/profile');
}

/** PATCH /v1/user/profile - ubah nama (email tidak dapat diubah lewat API). */
export async function updateProfile(
  input: UpdateProfileInput,
  client?: ApiClient
): Promise<User> {
  const api = await resolveClient(client);
  const body: UpdateProfileInput = { name: input.name };
  return api.patch<User>('/v1/user/profile', body);
}

/** POST /v1/user/profile/password - 204; backend menghapus session saat ini. */
export async function changePassword(
  input: ChangePasswordInput,
  client?: ApiClient
): Promise<void> {
  const api = await resolveClient(client);
  const body: ChangePasswordInput = {
    current_password: input.current_password,
    new_password: input.new_password
  };
  return api.post<void>('/v1/user/profile/password', body);
}

/** GET /v1/user/tryouts - list kecil `{ data }` tryout published + `has_access`. */
export async function listUserTryouts(
  client?: ApiClient
): Promise<{ data: TryoutAccess[] }> {
  const api = await resolveClient(client);
  return api.get<{ data: TryoutAccess[] }>('/v1/user/tryouts');
}
