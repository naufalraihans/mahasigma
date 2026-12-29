/** Ambang badge peringatan timer (5 menit dan 1 menit sebelum deadline). */
export const TIMER_WARNING_MS = 5 * 60 * 1000;
export const TIMER_URGENT_MS = 60 * 1000;

export type TimerTone = 'normal' | 'warning' | 'urgent' | 'expired';

export type ClockState = {
  /** serverNow - clientNow dalam milidetik. */
  offsetMs: number;
  /** Deadline absolut dalam epoch ms (dari expires_at server). */
  expiresAtMs: number;
  /** Epoch ms `server_time` terakhir yang diterapkan pada scope ini; null bila belum ada. */
  lastServerTimeMs?: number | null;
  /** Identitas subtes/generation; perubahan scope mereset pembanding monotonic. */
  syncScope?: string | null;
};

export type ServerSyncInput = {
  serverTime: string | null | undefined;
  expiresAt?: string | null;
  clientNow: number;
  /** Identitas subtes/generation aktif; scope baru selalu menerima response pertamanya. */
  scope?: string | null;
};

/** Parse timestamp RFC3339 menjadi epoch ms; nilai kosong/tidak valid -> null. */
export function parseIsoMs(value: string | null | undefined): number | null {
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  if (!trimmed) return null;
  const ms = Date.parse(trimmed);
  return Number.isFinite(ms) ? ms : null;
}

/**
 * Hitung offset jam server terhadap jam klien pada saat response diterima.
 * Null bila `serverTime` tidak valid (pemanggil mempertahankan offset lama).
 */
export function computeClockOffset(
  serverTime: string | null | undefined,
  clientNow: number
): number | null {
  if (!Number.isFinite(clientNow)) return null;
  const serverMs = parseIsoMs(serverTime);
  if (serverMs === null) return null;
  return serverMs - clientNow;
}

/**
 * Terapkan sinkronisasi server secara monoton per scope (subtes/generation):
 * - Response dengan `server_time` lebih lama dari yang sudah diterapkan pada scope yang
 *   sama diabaikan seluruhnya agar offset/deadline tidak mundur karena out-of-order.
 * - Scope baru (mis. subtes berikutnya) mereset pembanding sehingga response pertamanya
 *   selalu diterapkan, termasuk deadline absolut yang berbeda.
 * - `expires_at` valid dari response yang diterima tetap menjadi otoritas deadline;
 *   bila `server_time` tidak valid, offset lama dipertahankan tetapi deadline valid tetap dipakai.
 */
export function syncServerClock(current: ClockState, input: ServerSyncInput): ClockState {
  const serverMs = parseIsoMs(input.serverTime);
  const inputScope = input.scope;
  const currentScope = current.syncScope ?? null;
  const scopeChanged = inputScope !== undefined && (inputScope ?? null) !== currentScope;
  const currentServerMs = current.lastServerTimeMs ?? null;
  const lastServerMs = scopeChanged ? null : currentServerMs;
  if (serverMs !== null && lastServerMs !== null && serverMs < lastServerMs) {
    return current;
  }
  const offset = computeClockOffset(input.serverTime, input.clientNow);
  const deadline = parseIsoMs(input.expiresAt);
  const nextOffset = offset ?? current.offsetMs;
  const nextDeadline = deadline ?? current.expiresAtMs;
  const nextServerMs = serverMs ?? lastServerMs;
  const nextScope = inputScope !== undefined ? (inputScope ?? null) : currentScope;
  if (
    nextOffset === current.offsetMs &&
    nextDeadline === current.expiresAtMs &&
    nextServerMs === currentServerMs &&
    nextScope === currentScope
  ) {
    return current;
  }
  return {
    offsetMs: nextOffset,
    expiresAtMs: nextDeadline,
    lastServerTimeMs: nextServerMs,
    syncScope: nextScope
  };
}

/** Waktu server saat ini menurut jam klien + offset hasil sinkronisasi. */
export function serverNowMs(clientNow: number, offsetMs: number): number {
  return clientNow + offsetMs;
}

/** Sisa waktu dalam ms (>= 0). Dihitung ulang dari deadline absolut, bukan akumulasi tick. */
export function remainingMs(
  expiresAtMs: number,
  clientNow: number,
  offsetMs: number
): number {
  if (!Number.isFinite(expiresAtMs) || !Number.isFinite(clientNow) || !Number.isFinite(offsetMs)) {
    return 0;
  }
  const diff = expiresAtMs - serverNowMs(clientNow, offsetMs);
  return diff > 0 ? diff : 0;
}

/** Format hitung mundur: `MM:SS` di bawah 1 jam, `HH:MM:SS` bila >= 1 jam. */
export function formatRemaining(ms: number): string {
  const safe = Number.isFinite(ms) && ms > 0 ? ms : 0;
  const totalSeconds = Math.ceil(safe / 1000);
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  const pad = (value: number) => String(value).padStart(2, '0');
  if (hours > 0) return `${pad(hours)}:${pad(minutes)}:${pad(seconds)}`;
  return `${pad(minutes)}:${pad(seconds)}`;
}

export function timerTone(remaining: number): TimerTone {
  if (!Number.isFinite(remaining) || remaining <= 0) return 'expired';
  if (remaining <= TIMER_URGENT_MS) return 'urgent';
  if (remaining <= TIMER_WARNING_MS) return 'warning';
  return 'normal';
}
