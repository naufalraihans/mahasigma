import { describe, expect, test } from 'bun:test';
import {
  adminListQueryFromSearch,
  adminPaymentHref,
  adminQueryString,
  entitlementStatusLabel,
  orderStatusLabel,
  roleLabel,
  userStatusLabel,
  validateAdminEntitlementForm
} from '#lib/admin/helpers.ts';
import {
  adminHostAction,
  adminHostRedirectUrl,
  adminLoginRedirectUrl,
  adminRoleAction
} from '#lib/admin/access.ts';

describe('admin list query helpers', () => {
  test('normalizes pagination and only accepts API-supported filters', () => {
    const query = adminListQueryFromSearch(new URLSearchParams(
      'page=-2&per_page=999&q=%20naufal%20&role=admin&is_active=false&status=paid&active_only=true&unused=x'
    ));

    expect(query).toEqual({
      page: 1,
      perPage: 100,
      q: 'naufal',
      role: 'admin',
      isActive: false,
      status: 'paid',
      activeOnly: true
    });
  });

  test('uses stable defaults for invalid pagination and omits unknown filters', () => {
    expect(adminListQueryFromSearch(new URLSearchParams('page=1.5&per_page=0&role=owner&status=nope')))
      .toEqual({ page: 1, perPage: 10 });
  });

  test('serializes valid query values without adding empty values', () => {
    expect(adminQueryString({ page: 2, q: '', active_only: false, omitted: undefined }))
      .toBe('page=2&active_only=false');
  });

  test('does not render executable, credentialed or non-HTTPS payment URLs', () => {
    expect(adminPaymentHref('https://pay.example/checkout?id=1')).toBe('https://pay.example/checkout?id=1');
    expect(adminPaymentHref('javascript:alert(1)')).toBeNull();
    expect(adminPaymentHref('http://pay.example/checkout')).toBeNull();
    expect(adminPaymentHref('https://user:pass@pay.example/checkout')).toBeNull();
    expect(adminPaymentHref(null)).toBeNull();
  });
});

describe('admin host and role guards', () => {
  test('allows the admin host and dev localhost only', () => {
    expect(adminHostAction('admin.mahasigma.cloud', false)).toBe('allow');
    expect(adminHostAction('localhost', true)).toBe('allow');
    expect(adminHostAction('127.0.0.1', true)).toBe('allow');
    expect(adminHostAction('localhost', false)).toBe('reject');
    expect(adminHostAction('example.com', true)).toBe('reject');
  });

  test('redirects the root host to admin while preserving a safe path and query', () => {
    expect(adminHostAction('mahasigma.cloud', false)).toBe('redirect');
    expect(adminHostRedirectUrl('/admin/users', '?q=somebody&page=2'))
      .toBe('https://admin.mahasigma.cloud/admin/users?q=somebody&page=2');
    expect(adminHostRedirectUrl('//evil.example', '?next=https://evil.example'))
      .toBe('https://admin.mahasigma.cloud/admin?next=https://evil.example');
  });

  test('sends anonymous production users to the public login and blocks user role', () => {
    expect(adminLoginRedirectUrl('admin.mahasigma.cloud', '/admin/orders', '?page=2'))
      .toBe('https://mahasigma.cloud/login?next=%2Fadmin%2Forders%3Fpage%3D2');
    expect(adminLoginRedirectUrl('localhost', '/admin/users', ''))
      .toBe('/login?next=%2Fadmin%2Fusers');
    expect(adminRoleAction('admin')).toBe('allow');
    expect(adminRoleAction('user')).toBe('forbidden');
    expect(adminRoleAction(null)).toBe('login');
  });
});

describe('admin labels and entitlement validation', () => {
  test('validates exact positive integer grant input', () => {
    expect(validateAdminEntitlementForm({ user_id: '12', package_id: '4' })).toEqual({
      valid: true,
      value: { user_id: 12, package_id: 4 }
    });
    expect(validateAdminEntitlementForm({ user_id: '0', package_id: '1.5' })).toEqual({
      valid: false,
      errors: {
        user_id: 'Masukkan ID pengguna berupa bilangan bulat positif.',
        package_id: 'Masukkan ID paket berupa bilangan bulat positif.'
      }
    });
  });

  test('labels roles, account status, order status and entitlement lifecycle', () => {
    expect(roleLabel('admin')).toBe('Admin');
    expect(roleLabel('user')).toBe('Pengguna');
    expect(userStatusLabel(true)).toBe('Aktif');
    expect(userStatusLabel(false)).toBe('Nonaktif');
    expect(orderStatusLabel('pending')).toBe('Menunggu pembayaran');
    expect(entitlementStatusLabel({ expires_at: null, revoked_at: null }, 1000)).toBe('Aktif');
    expect(entitlementStatusLabel({ expires_at: '1970-01-01T00:00:00.500Z', revoked_at: null }, 1000)).toBe('Kedaluwarsa');
    expect(entitlementStatusLabel({ expires_at: null, revoked_at: '2026-12-21T00:00:00Z' }, 1000)).toBe('Dicabut');
  });
});
