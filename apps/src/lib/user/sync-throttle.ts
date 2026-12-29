export const SYNC_COOLDOWN_MS = 60_000;
export const SYNC_COOLDOWN_SECONDS = 60;
export const SYNC_POLL_INTERVAL_MS = SYNC_COOLDOWN_MS;
export const MAX_SYNC_POLL_REQUESTS = 5;

export type SyncPollSession = {
  orderId: number;
  requestCount: number;
  active: boolean;
};

/** Poll dimulai setelah satu sync manual, jadi jumlah itu ikut batas maksimum. */
export function createSyncPollSession(orderId: number, initialRequestCount = 1): SyncPollSession {
  return {
    orderId,
    requestCount: Math.max(0, Math.min(MAX_SYNC_POLL_REQUESTS, initialRequestCount)),
    active: true
  };
}

export function canContinueSyncPolling(
  session: SyncPollSession,
  status: string | null | undefined
): boolean {
  return (
    session.active &&
    session.requestCount < MAX_SYNC_POLL_REQUESTS &&
    (status === 'pending' || status === 'expired')
  );
}

/** Reserves the next automatic request only when its per-order cooldown has elapsed. */
export function recordSyncPollRequest(
  session: SyncPollSession,
  throttle: SyncThrottle,
  at: number
): boolean {
  if (
    !session.active ||
    session.requestCount >= MAX_SYNC_POLL_REQUESTS ||
    !throttle.canSync(session.orderId, at)
  ) {
    return false;
  }
  throttle.record(session.orderId, at);
  session.requestCount += 1;
  return true;
}

export function stopSyncPollSession(session: SyncPollSession): void {
  session.active = false;
}

/** Sisa waktu cooldown sync (ms) sejak request terakhir; 0 bila sudah boleh sync lagi. */
export function syncRemainingMs(lastSyncAt: number | null | undefined, now: number): number {
  if (lastSyncAt === null || lastSyncAt === undefined) return 0;
  if (!Number.isFinite(lastSyncAt) || !Number.isFinite(now)) return 0;
  return Math.max(0, lastSyncAt + SYNC_COOLDOWN_MS - now);
}

/** Sisa waktu cooldown dalam detik (dibulatkan ke atas) untuk ditampilkan di tombol. */
export function syncRemainingSeconds(lastSyncAt: number | null | undefined, now: number): number {
  return Math.ceil(syncRemainingMs(lastSyncAt, now) / 1000);
}

/** Sync hanya boleh dikirim bila cooldown >= 60 detik sudah terpenuhi. */
export function canSyncNow(lastSyncAt: number | null | undefined, now: number): boolean {
  return syncRemainingMs(lastSyncAt, now) === 0;
}

export type SyncThrottle = {
  lastSyncAt(orderId: number): number | null;
  remainingMs(orderId: number, at?: number): number;
  remainingSeconds(orderId: number, at?: number): number;
  canSync(orderId: number, at?: number): boolean;
  /** Catat waktu tepat SEBELUM request sync dikirim. */
  record(orderId: number, at?: number): number;
  reset(): void;
};

/** Throttle sync per order di memori (bukan storage); cooldown dihitung dari request terakhir. */
export function createSyncThrottle(now: () => number = Date.now): SyncThrottle {
  const last = new Map<number, number>();

  const read = (orderId: number, at?: number): number =>
    at !== undefined ? at : now();

  return {
    lastSyncAt(orderId: number): number | null {
      return last.get(orderId) ?? null;
    },
    remainingMs(orderId: number, at?: number): number {
      return syncRemainingMs(last.get(orderId), read(orderId, at));
    },
    remainingSeconds(orderId: number, at?: number): number {
      return syncRemainingSeconds(last.get(orderId), read(orderId, at));
    },
    canSync(orderId: number, at?: number): boolean {
      return canSyncNow(last.get(orderId), read(orderId, at));
    },
    record(orderId: number, at?: number): number {
      const timestamp = read(orderId, at);
      last.set(orderId, timestamp);
      return timestamp;
    },
    reset(): void {
      last.clear();
    }
  };
}

/** Instance modul untuk halaman transaksi: bertahan selama sesi tab hidup, tanpa storage. */
export const orderSyncThrottle = createSyncThrottle();
