import type { AttemptStatus, OrderStatus } from '#lib/api/types.ts';

export const ORDER_STATUS_LABELS: Record<OrderStatus, string> = {
  pending: 'Menunggu pembayaran',
  paid: 'Lunas',
  expired: 'Kedaluwarsa',
  failed: 'Gagal',
  canceled: 'Dibatalkan'
};

export const ORDER_STATUS_TONES: Record<OrderStatus, 'warning' | 'success' | 'neutral' | 'danger'> = {
  pending: 'warning',
  paid: 'success',
  expired: 'neutral',
  failed: 'danger',
  canceled: 'neutral'
};

export const ATTEMPT_STATUS_LABELS: Record<AttemptStatus, string> = {
  in_progress: 'Sedang dikerjakan',
  submitted: 'Selesai',
  expired: 'Waktu habis'
};

/** Label status order Bahasa Indonesia; status asing tidak pernah ditampilkan mentah. */
export function orderStatusLabel(status: string | null | undefined): string {
  if (status && status in ORDER_STATUS_LABELS) {
    return ORDER_STATUS_LABELS[status as OrderStatus];
  }
  return 'Status tidak diketahui';
}

export function orderStatusTone(
  status: string | null | undefined
): 'warning' | 'success' | 'neutral' | 'danger' {
  if (status && status in ORDER_STATUS_TONES) {
    return ORDER_STATUS_TONES[status as OrderStatus];
  }
  return 'neutral';
}

/** Label status attempt Bahasa Indonesia. */
export function attemptStatusLabel(status: string | null | undefined): string {
  if (status && status in ATTEMPT_STATUS_LABELS) {
    return ATTEMPT_STATUS_LABELS[status as AttemptStatus];
  }
  return 'Status tidak diketahui';
}

export function attemptStatusTone(
  status: string | null | undefined
): 'info' | 'success' | 'warning' | 'neutral' {
  if (status === 'submitted') return 'success';
  if (status === 'expired') return 'warning';
  if (status === 'in_progress') return 'info';
  return 'neutral';
}

/** Pending dan expired dapat diperiksa lagi ke DOKU lewat endpoint sync. */
export function isSyncableOrder(status: string | null | undefined): boolean {
  return status === 'pending' || status === 'expired';
}

/** Hanya pending yang dapat menampilkan tautan checkout. */
export function isPendingOrder(status: string | null | undefined): boolean {
  return status === 'pending';
}

export function isFinalOrderStatus(status: string | null | undefined): boolean {
  return status === 'paid' || status === 'failed' || status === 'canceled';
}

/** ID order dari query `?order=` harus bilangan bulat positif tanpa leading zero. */
export function parseOrderId(raw: string | null | undefined): number | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (!/^[1-9]\d*$/.test(trimmed)) return null;
  const id = Number(trimmed);
  return Number.isSafeInteger(id) ? id : null;
}

/** URL pembayaran DOKU hanya boleh http(s) absolut; selain itu null (tidak dirender). */
export function safePaymentUrl(value: string | null | undefined): string | null {
  if (!value) return null;
  const trimmed = value.trim();
  if (!trimmed) return null;
  try {
    const url = new URL(trimmed);
    return url.protocol === 'https:' || url.protocol === 'http:' ? trimmed : null;
  } catch {
    return null;
  }
}

/** Inisial avatar dari nama user (maks 2 huruf). */
export function userInitials(name: string | null | undefined): string {
  const words = (name ?? '').trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return 'M';
  if (words.length === 1) return words[0]!.slice(0, 2).toUpperCase();
  return `${words[0]![0] ?? ''}${words[1]![0] ?? ''}`.toUpperCase();
}
