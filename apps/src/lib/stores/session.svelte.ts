import type { User } from '#lib/api/types.ts';
import { clearAuthMarker, setAuthMarker } from '#lib/stores/session-marker.ts';

export type SessionStatus = 'authed' | 'anon';

let user = $state<User | null>(null);
let status = $state<SessionStatus>('anon');

/**
 * State identitas session global (hanya di memori; tidak menyimpan token/cookie session).
 * Komponen membaca lewat getter reaktif `session.user` / `session.status`.
 */
export const session = {
  get user(): User | null {
    return user;
  },
  get status(): SessionStatus {
    return status;
  }
};

/**
 * `setUser(user)` menyetel status `authed`; `setUser(null)` menyetel `anon`.
 * Cookie penanda `mahasigma_authed` hanya di-set untuk user terverifikasi
 * (dan dibersihkan untuk user belum verifikasi / null).
 */
export function setUser(next: User | null): void {
  user = next;
  if (next) {
    status = 'authed';
    if (next.email_verified_at) setAuthMarker();
    else clearAuthMarker();
    return;
  }
  status = 'anon';
  clearAuthMarker();
}

/** Reset session ke anon dan hapus cookie penanda. */
export function reset(): void {
  user = null;
  status = 'anon';
  clearAuthMarker();
}
