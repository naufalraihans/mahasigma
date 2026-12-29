import { describe, expect, test } from 'bun:test';
import type { ApiClient, RequestOptions } from '#lib/api/client.ts';
import {
  createAdminQuestion,
  deleteAdminQuestion,
  getAdminDashboard,
  getAdminOrder,
  getAdminQuestion,
  getAdminUser,
  grantAdminEntitlement,
  listAdminEntitlements,
  listAdminOrders,
  listAdminQuestions,
  listAdminUsers,
  revokeAdminEntitlement,
  updateAdminQuestion,
  updateAdminUser
} from '#lib/api/endpoints/admin.ts';
import { ApiError } from '#lib/api/errors.ts';
import type { Page } from '#lib/api/client.ts';
import type {
  AdminDashboard,
  AdminOrderSummary,
  AdminQuestionOptionInput,
  AdminUserSummary
} from '#lib/api/types/admin.ts';
import type { Entitlement } from '#lib/api/types.ts';

type Call = { method: string; path: string; body?: unknown; options?: RequestOptions };

function createClient(
  response?: unknown,
  respond?: (call: Call) => unknown
): { client: ApiClient; calls: Call[] } {
  const calls: Call[] = [];
  const invoke = async (method: string, path: string, body?: unknown, options?: RequestOptions) => {
    const call: Call = { method, path, body, options };
    calls.push(call);
    if (response instanceof Error) throw response;
    return respond ? respond(call) : response;
  };
  return {
    calls,
    client: {
      get: (path, options) => invoke('GET', path, undefined, options),
      post: (path, body, options) => invoke('POST', path, body, options),
      patch: (path, body, options) => invoke('PATCH', path, body, options),
      put: (path, body, options) => invoke('PUT', path, body, options),
      del: (path, options) => invoke('DELETE', path, undefined, options),
      upload: (path, body, options) => invoke('POST', path, body, options),
      download: (path, options) => invoke('DOWNLOAD', path, undefined, options)
    } as ApiClient
  };
}

describe('admin endpoint contracts', () => {
  test('reads dashboard and paginated lists without fabricating or unwrapping data', async () => {
    const dashboard: AdminDashboard = {
      users_total: 0,
      tryouts_total: 0,
      questions_total: 0,
      orders_paid_total: 0,
      revenue_total: 0,
      pending_orders: 0
    };
    const dashboardStub = createClient(dashboard);
    expect(await getAdminDashboard(dashboardStub.client)).toBe(dashboard);
    expect(dashboardStub.calls).toEqual([
      { method: 'GET', path: '/v1/admin/dashboard', body: undefined, options: undefined }
    ]);

    const userPage: Page<AdminUserSummary> = {
      data: [],
      meta: { page: 2, per_page: 10, total: 0, total_pages: 0 }
    };
    const orderPage: Page<AdminOrderSummary> = {
      data: [],
      meta: { page: 2, per_page: 10, total: 0, total_pages: 0 }
    };
    const entitlementPage: Page<Entitlement> = {
      data: [],
      meta: { page: 2, per_page: 10, total: 0, total_pages: 0 }
    };
    const { client, calls } = createClient(undefined, (call: Call) => {
      if (call.path === '/v1/admin/users') return userPage;
      if (call.path === '/v1/admin/orders') return orderPage;
      if (call.path === '/v1/admin/entitlements') return entitlementPage;
      throw new Error(`Unexpected endpoint in list fixture: ${call.path}`);
    });
    expect(await listAdminUsers({ q: 'name', role: 'user', is_active: false, page: 2, per_page: 10 }, client)).toBe(userPage);
    expect(await listAdminOrders({ status: 'paid', page: 2 }, client)).toBe(orderPage);
    expect(await listAdminEntitlements({ active_only: false, page: 2 }, client)).toBe(entitlementPage);
    expect(calls.map(({ method, path }) => [method, path])).toEqual([
      ['GET', '/v1/admin/users'],
      ['GET', '/v1/admin/orders'],
      ['GET', '/v1/admin/entitlements']
    ]);
    expect(calls[0].options?.query).toEqual({ q: 'name', role: 'user', is_active: false, page: 2, per_page: 10 });
    expect(calls[2].options?.query).toEqual({ active_only: false, page: 2 });
  });

  test('reads detail routes and limits user updates to role and active status', async () => {
    const { client, calls } = createClient();
    await getAdminUser(7, client);
    await getAdminOrder(9, client);
    const input = { role: 'admin' as const, is_active: false, name: 'must not be sent' };
    await updateAdminUser(7, input, client);
    expect(calls.map(({ method, path }) => [method, path])).toEqual([
      ['GET', '/v1/admin/users/7'],
      ['GET', '/v1/admin/orders/9'],
      ['PATCH', '/v1/admin/users/7']
    ]);
    expect(calls[2].body).toEqual({ role: 'admin', is_active: false });
  });

  test('grants with exact schema fields and treats DELETE 204 as void', async () => {
    const { client, calls } = createClient();
    const input = { user_id: 7, package_id: 2, expires_at: 'not sent', order_id: 44 };
    await grantAdminEntitlement(input, client);
    expect(await revokeAdminEntitlement(18, client)).toBeUndefined();
    expect(calls).toEqual([
      { method: 'POST', path: '/v1/admin/entitlements', body: { user_id: 7, package_id: 2 }, options: undefined },
      { method: 'DELETE', path: '/v1/admin/entitlements/18', body: undefined, options: undefined }
    ]);
  });

  test('scopes question list/create to a tryout and never sends forbidden patch fields', async () => {
    const { client, calls } = createClient({ id: 5 });
    await listAdminQuestions({ tryout_id: 12, status: 'ready', page: 1, per_page: 10 }, client);
    await createAdminQuestion({
      tryout_id: 12, subtest: 'PU', type: 'single_choice', status: 'draft', stem: '<p>Stem</p>',
      explanation: null, short_answer: null,
      options: [{ label: 'A', content: '<p>A</p>', is_correct: true, order_index: 0 }]
    }, client);
    await updateAdminQuestion(5, {
      stem: '<p>Baru</p>', status: 'ready', tryout_id: 99, order_index: 3
    } as unknown as Parameters<typeof updateAdminQuestion>[1], client);
    await getAdminQuestion(5, client);
    await deleteAdminQuestion(5, client);
    expect(calls[0]).toEqual({
      method: 'GET', path: '/v1/admin/questions', body: undefined,
      options: { query: { tryout_id: 12, status: 'ready', page: 1, per_page: 10 } }
    });
    expect(calls[1]).toEqual({
      method: 'POST', path: '/v1/admin/questions',
      body: {
        tryout_id: 12, subtest: 'PU', type: 'single_choice', status: 'draft', stem: '<p>Stem</p>',
        explanation: null, short_answer: null,
        options: [{ label: 'A', content: '<p>A</p>', is_correct: true, order_index: 0 }]
      },
      options: undefined
    });
    expect(calls[2]).toEqual({ method: 'PATCH', path: '/v1/admin/questions/5', body: { stem: '<p>Baru</p>', status: 'ready' }, options: undefined });
    expect(calls[3]).toEqual({ method: 'GET', path: '/v1/admin/questions/5', body: undefined, options: undefined });
    expect(calls[4]).toEqual({ method: 'DELETE', path: '/v1/admin/questions/5', body: undefined, options: undefined });
  });

  test('question payload builders never forward removed difficulty from legacy callers', async () => {
    const { client, calls } = createClient({ id: 5 });
    const legacyCreate = {
      tryout_id: 12, subtest: 'PU', type: 'single_choice', stem: '<p>Stem</p>', difficulty: 'easy'
    } as unknown as Parameters<typeof createAdminQuestion>[0];
    await createAdminQuestion(legacyCreate, client);
    const legacyUpdate = { stem: '<p>Baru</p>', difficulty: 'easy' } as unknown as Parameters<typeof updateAdminQuestion>[1];
    await updateAdminQuestion(5, legacyUpdate, client);
    expect(calls[0]).toEqual({
      method: 'POST', path: '/v1/admin/questions',
      body: { tryout_id: 12, subtest: 'PU', type: 'single_choice', stem: '<p>Stem</p>' },
      options: undefined
    });
    expect(calls[1]).toEqual({
      method: 'PATCH', path: '/v1/admin/questions/5', body: { stem: '<p>Baru</p>' }, options: undefined
    });
    expect(calls[0].body).not.toHaveProperty('difficulty');
    expect(calls[1].body).not.toHaveProperty('difficulty');
  });

  test('question option payloads drop option id/key and unknown fields for create and update', async () => {
    const { client, calls } = createClient({ id: 5 });
    const dirtyOptions = [
      { id: 77, key: 'existing-77', label: 'A', content: '<p>A</p>', is_correct: true, order_index: 0, extra: 'x' },
      { id: 78, key: 'existing-78', label: 'B', content: '<p>B</p>', is_correct: false, order_index: 1 }
    ] as unknown as AdminQuestionOptionInput[];
    await createAdminQuestion({
      tryout_id: 12, subtest: 'PU', type: 'single_choice', status: 'ready', stem: '<p>Stem</p>',
      options: dirtyOptions
    }, client);
    await updateAdminQuestion(5, {
      status: 'ready',
      options: dirtyOptions,
      tryout_id: 99,
      order_index: 4
    } as unknown as Parameters<typeof updateAdminQuestion>[1], client);
    const expectedOptions = [
      { label: 'A', content: '<p>A</p>', is_correct: true, order_index: 0 },
      { label: 'B', content: '<p>B</p>', is_correct: false, order_index: 1 }
    ];
    expect(calls[0]).toEqual({
      method: 'POST', path: '/v1/admin/questions',
      body: {
        tryout_id: 12, subtest: 'PU', type: 'single_choice', status: 'ready', stem: '<p>Stem</p>',
        options: expectedOptions
      },
      options: undefined
    });
    expect(calls[1]).toEqual({
      method: 'PATCH', path: '/v1/admin/questions/5',
      body: { status: 'ready', options: expectedOptions },
      options: undefined
    });
    for (const body of [calls[0].body, calls[1].body]) {
      const options = (body as { options: AdminQuestionOptionInput[] }).options;
      for (const option of options) {
        expect(Object.keys(option).sort()).toEqual(['content', 'is_correct', 'label', 'order_index']);
      }
    }
    const patchBody = calls[1].body as Record<string, unknown>;
    expect(patchBody).not.toHaveProperty('tryout_id');
    expect(patchBody).not.toHaveProperty('order_index');
    expect(JSON.stringify(patchBody)).not.toContain('"id"');
    expect(JSON.stringify(patchBody)).not.toContain('"key"');
  });

  test('keeps access, missing-data and mutation-conflict errors intact', async () => {
    for (const [status, code] of [[403, 'FORBIDDEN'], [404, 'NOT_FOUND'], [409, 'CONFLICT']] as const) {
      const error = new ApiError(status, code);
      const { client } = createClient(error);
      await expect(grantAdminEntitlement({ user_id: 7, package_id: 2 }, client)).rejects.toBe(error);
    }
  });
});
