import type { Page } from '#lib/api/client.ts';
import type { ApiClient } from '#lib/api/client.ts';
import type {
  AdminDashboard,
  AdminEntitlementGrant,
  AdminEntitlementListParams,
  AdminOrderDetail,
  AdminOrderListParams,
  AdminOrderSummary,
  AdminQuestion,
  AdminQuestionCreateInput,
  AdminQuestionInput,
  AdminQuestionListItem,
  AdminQuestionListParams,
  AdminQuestionOptionInput,
  AdminQuestionUpdate,
  AdminUploadResponse,
  AdminUserListParams,
  AdminUserSummary,
  AdminUserUpdate
} from '#lib/api/types/admin.ts';
import type { Entitlement, User } from '#lib/api/types.ts';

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

export async function getAdminDashboard(client?: ApiClient): Promise<AdminDashboard> {
  const api = await resolveClient(client);
  return api.get<AdminDashboard>('/v1/admin/dashboard');
}

export async function listAdminUsers(
  params: AdminUserListParams = {},
  client?: ApiClient
): Promise<Page<AdminUserSummary>> {
  const api = await resolveClient(client);
  return api.get<Page<AdminUserSummary>>('/v1/admin/users', { query: params });
}

export async function getAdminUser(id: number, client?: ApiClient): Promise<User> {
  const api = await resolveClient(client);
  return api.get<User>(`/v1/admin/users/${id}`);
}

export async function updateAdminUser(
  id: number,
  input: AdminUserUpdate,
  client?: ApiClient
): Promise<User> {
  const api = await resolveClient(client);
  const body: AdminUserUpdate = {};
  if (input.role !== undefined) body.role = input.role;
  if (input.is_active !== undefined) body.is_active = input.is_active;
  return api.patch<User>(`/v1/admin/users/${id}`, body);
}

export async function listAdminOrders(
  params: AdminOrderListParams = {},
  client?: ApiClient
): Promise<Page<AdminOrderSummary>> {
  const api = await resolveClient(client);
  return api.get<Page<AdminOrderSummary>>('/v1/admin/orders', { query: params });
}

export async function getAdminOrder(id: number, client?: ApiClient): Promise<AdminOrderDetail> {
  const api = await resolveClient(client);
  return api.get<AdminOrderDetail>(`/v1/admin/orders/${id}`);
}

export async function listAdminEntitlements(
  params: AdminEntitlementListParams = {},
  client?: ApiClient
): Promise<Page<Entitlement>> {
  const api = await resolveClient(client);
  return api.get<Page<Entitlement>>('/v1/admin/entitlements', { query: params });
}

export async function grantAdminEntitlement(
  input: AdminEntitlementGrant,
  client?: ApiClient
): Promise<Entitlement> {
  const api = await resolveClient(client);
  return api.post<Entitlement>('/v1/admin/entitlements', {
    user_id: input.user_id,
    package_id: input.package_id
  });
}

export async function revokeAdminEntitlement(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/entitlements/${id}`);
}

export async function listAdminQuestions(
  params: AdminQuestionListParams,
  client?: ApiClient
): Promise<Page<AdminQuestionListItem>> {
  const api = await resolveClient(client);
  return api.get<Page<AdminQuestionListItem>>('/v1/admin/questions', { query: params });
}

export async function getAdminQuestion(id: number, client?: ApiClient): Promise<AdminQuestion> {
  const api = await resolveClient(client);
  return api.get<AdminQuestion>(`/v1/admin/questions/${id}`);
}

/** Backend menolak field tambahan pada opsi (mis. id dari GET detail); kirim tepat empat field. */
function questionOptionsPayload(options: readonly AdminQuestionOptionInput[]): AdminQuestionOptionInput[] {
  return options.map((option) => ({
    label: option.label,
    content: option.content,
    is_correct: option.is_correct,
    order_index: option.order_index
  }));
}

export async function createAdminQuestion(
  input: AdminQuestionCreateInput,
  client?: ApiClient
): Promise<AdminQuestion> {
  const api = await resolveClient(client);
  const body: AdminQuestionCreateInput = {
    tryout_id: input.tryout_id,
    subtest: input.subtest,
    type: input.type,
    stem: input.stem
  };
  if (input.status !== undefined) body.status = input.status;
  if (input.explanation !== undefined) body.explanation = input.explanation;
  if (input.short_answer !== undefined) body.short_answer = input.short_answer;
  if (input.options !== undefined) body.options = questionOptionsPayload(input.options);
  return api.post<AdminQuestion>('/v1/admin/questions', body);
}

export async function updateAdminQuestion(
  id: number,
  input: AdminQuestionUpdate,
  client?: ApiClient
): Promise<AdminQuestion> {
  const api = await resolveClient(client);
  const body: AdminQuestionUpdate = {};
  if (input.subtest !== undefined) body.subtest = input.subtest;
  if (input.type !== undefined) body.type = input.type;
  if (input.status !== undefined) body.status = input.status;
  if (input.stem !== undefined) body.stem = input.stem;
  if (input.explanation !== undefined) body.explanation = input.explanation;
  if (input.short_answer !== undefined) body.short_answer = input.short_answer;
  if (input.options !== undefined) body.options = questionOptionsPayload(input.options);
  return api.patch<AdminQuestion>(`/v1/admin/questions/${id}`, body);
}

export async function deleteAdminQuestion(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`/v1/admin/questions/${id}`);
}

export async function uploadAdminFile(
  form: FormData,
  client?: ApiClient
): Promise<AdminUploadResponse> {
  const api = await resolveClient(client);
  return api.upload<AdminUploadResponse>('/v1/admin/uploads', form);
}

export type {
  AdminDashboard,
  AdminEntitlementGrant,
  AdminEntitlementListParams,
  AdminOrderDetail,
  AdminOrderListParams,
  AdminOrderSummary,
  AdminQuestion,
  AdminQuestionCreateInput,
  AdminQuestionInput,
  AdminQuestionListItem,
  AdminQuestionListParams,
  AdminQuestionUpdate,
  AdminUploadResponse,
  AdminUserListParams,
  AdminUserSummary,
  AdminUserUpdate
} from '#lib/api/types/admin.ts';
