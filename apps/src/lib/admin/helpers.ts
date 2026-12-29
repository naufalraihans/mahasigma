import type { UserRole } from '#lib/api/types.ts';
import type { ApiError } from '#lib/api/errors.ts';

export type AdminListQuery = {
  page: number;
  perPage: number;
  q?: string;
  role?: UserRole;
  isActive?: boolean;
  status?: 'pending' | 'paid' | 'expired' | 'failed' | 'canceled';
  activeOnly?: boolean;
};

function positiveInteger(value: string | null, fallback: number, maximum: number): number {
  const parsed = Number(value);
  return Number.isSafeInteger(parsed) && parsed > 0 ? Math.min(parsed, maximum) : fallback;
}

export function adminListQueryFromSearch(search: URLSearchParams): AdminListQuery {
  const roleParam = search.get('role');
  const activeParam = search.get('is_active');
  const statusParam = search.get('status');
  const activeOnlyParam = search.get('active_only');
  const query: AdminListQuery = {
    page: positiveInteger(search.get('page'), 1, 1_000_000),
    perPage: positiveInteger(search.get('per_page'), 10, 100)
  };
  const q = search.get('q')?.trim();
  if (q) query.q = q;
  if (roleParam === 'user' || roleParam === 'admin') query.role = roleParam;
  if (activeParam === 'true') query.isActive = true;
  if (activeParam === 'false') query.isActive = false;
  if (['pending', 'paid', 'expired', 'failed', 'canceled'].includes(statusParam ?? '')) {
    query.status = statusParam as AdminListQuery['status'];
  }
  if (activeOnlyParam === 'true') query.activeOnly = true;
  if (activeOnlyParam === 'false') query.activeOnly = false;
  return query;
}

export function adminQueryString(query: Record<string, string | number | boolean | undefined>): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== '') params.set(key, String(value));
  }
  return params.toString();
}

/** Tautan pembayaran hanya boleh memakai HTTPS, tanpa kredensial di URL. */
export function adminPaymentHref(value: string | null): string | null {
  if (!value) return null;
  try {
    const url = new URL(value);
    if (url.protocol !== 'https:' || url.username || url.password) return null;
    return url.href;
  } catch {
    return null;
  }
}

export type AdminEntitlementFormValues = {
  user_id: string;
  package_id: string;
};

export type AdminEntitlementValidation =
  | { valid: true; value: { user_id: number; package_id: number } }
  | { valid: false; errors: Partial<Record<keyof AdminEntitlementFormValues, string>> };

export function validateAdminEntitlementForm(
  values: AdminEntitlementFormValues
): AdminEntitlementValidation {
  const errors: Partial<Record<keyof AdminEntitlementFormValues, string>> = {};
  const userId = Number(values.user_id);
  const packageId = Number(values.package_id);

  if (!values.user_id.trim() || !Number.isSafeInteger(userId) || userId < 1) {
    errors.user_id = 'Masukkan ID pengguna berupa bilangan bulat positif.';
  }
  if (!values.package_id.trim() || !Number.isSafeInteger(packageId) || packageId < 1) {
    errors.package_id = 'Masukkan ID paket berupa bilangan bulat positif.';
  }

  if (Object.keys(errors).length) return { valid: false, errors };
  return { valid: true, value: { user_id: userId, package_id: packageId } };
}

export function roleLabel(role: UserRole): string {
  return role === 'admin' ? 'Admin' : 'Pengguna';
}

export function userStatusLabel(isActive: boolean): string {
  return isActive ? 'Aktif' : 'Nonaktif';
}

export function orderStatusLabel(status: string): string {
  const labels: Record<string, string> = {
    pending: 'Menunggu pembayaran',
    paid: 'Dibayar',
    expired: 'Kedaluwarsa',
    failed: 'Gagal',
    canceled: 'Dibatalkan'
  };
  return labels[status] ?? 'Status tidak dikenal';
}

export function entitlementStatusLabel(
  entitlement: { expires_at: string | null; revoked_at: string | null },
  now = Date.now()
): string {
  if (entitlement.revoked_at) return 'Dicabut';
  if (entitlement.expires_at && Date.parse(entitlement.expires_at) <= now) return 'Kedaluwarsa';
  return 'Aktif';
}

export function adminErrorMessage(error: unknown): string {
  if (!(error instanceof Error)) return 'Terjadi kesalahan. Silakan coba lagi.';
  const status = (error as ApiError).status;
  if (status === 401) return 'Sesi admin berakhir. Masuk kembali untuk melanjutkan.';
  if (status === 403) return 'Akun ini tidak memiliki akses untuk tindakan tersebut.';
  if (status === 404) return 'Data tidak ditemukan atau sudah dihapus.';
  if (status === 409) return 'Perubahan bertentangan dengan data yang sudah ada.';
  if (status === 422) return 'Data yang dikirim belum valid. Periksa kembali isian.';
  if (status === 0) return 'Koneksi bermasalah. Periksa jaringan lalu coba lagi.';
  if (status >= 500) return 'Layanan sedang bermasalah. Silakan coba lagi beberapa saat.';
  if (error.message.trim()) return error.message;
  return 'Terjadi kesalahan. Silakan coba lagi.';
}

export function adminLoadError(error: unknown): string {
  if (error instanceof Error && (error as ApiError).status === 404) {
    return 'Data tidak ditemukan atau sudah dihapus.';
  }
  return adminErrorMessage(error);
}
