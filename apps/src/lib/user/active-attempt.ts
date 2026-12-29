/**
 * Penanda attempt aktif di sessionStorage (bukan kredensial) supaya reload
 * `/tryout/[slug]/kerjakan` bisa langsung GET attempt. Server tetap jadi sumber
 * kebenaran; fallback `active_attempt_id` dari detail tryout dipakai bila kosong.
 */
export const ACTIVE_ATTEMPT_KEY_PREFIX = 'mahasigma:active-attempt:';

export type AttemptStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;

function defaultStorage(): AttemptStorage | null {
  try {
    if (typeof sessionStorage === 'undefined') return null;
    return sessionStorage;
  } catch {
    return null;
  }
}

export function activeAttemptStorageKey(slug: string): string {
  return `${ACTIVE_ATTEMPT_KEY_PREFIX}${slug}`;
}

function parseAttemptId(raw: string | null): number | null {
  if (raw === null) return null;
  const trimmed = raw.trim();
  if (!/^[1-9]\d*$/.test(trimmed)) return null;
  const id = Number(trimmed);
  return Number.isSafeInteger(id) ? id : null;
}

export function readActiveAttemptId(
  slug: string,
  storage: AttemptStorage | null = defaultStorage()
): number | null {
  if (!storage) return null;
  try {
    return parseAttemptId(storage.getItem(activeAttemptStorageKey(slug)));
  } catch {
    return null;
  }
}

export function writeActiveAttemptId(
  slug: string,
  attemptId: number,
  storage: AttemptStorage | null = defaultStorage()
): void {
  if (!storage || !Number.isSafeInteger(attemptId) || attemptId <= 0) return;
  try {
    storage.setItem(activeAttemptStorageKey(slug), String(attemptId));
  } catch {
    // Storage penuh/diblokir: halaman tetap bisa resume lewat active_attempt_id dari API.
  }
}

export function clearActiveAttemptId(
  slug: string,
  storage: AttemptStorage | null = defaultStorage()
): void {
  if (!storage) return;
  try {
    storage.removeItem(activeAttemptStorageKey(slug));
  } catch {
    // Abaikan kegagalan storage; tidak memengaruhi alur utama.
  }
}
