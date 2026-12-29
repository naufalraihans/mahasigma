/**
 * Keputusan alur penyelesaian attempt/subtes yang dipakai KerjakanEngine.
 * Dipisah sebagai fungsi murni agar perilaku flush gagal / deadline hilang dapat diuji.
 */

export type FinishConfirmAvailabilityInput = {
  subtestMode: boolean;
  hasActiveSubtest: boolean;
  frozen: boolean;
  submitting: boolean;
  terminal: boolean;
  /** True bila `expires_at` subtes aktif valid dan timer tersedia. */
  deadlineAvailable: boolean;
  remainingMs: number;
};

/**
 * Dialog konfirmasi "Selesai subtes" boleh dibuka selama subtes aktif masih ada dan
 * tidak terkunci. Bila deadline tidak tersedia (null/invalid), jangan kunci pengguna:
 * timer otomatis tetap nonaktif, tetapi subtes dapat diselesaikan manual dan di-resync.
 */
export function canOpenFinishConfirm(input: FinishConfirmAvailabilityInput): boolean {
  if (!input.subtestMode || !input.hasActiveSubtest) return false;
  if (input.frozen || input.submitting || input.terminal) return false;
  if (input.deadlineAvailable && input.remainingMs <= 0) return false;
  return true;
}

export type FlushReason = 'manual' | 'timeout';

export type FlushOutcome = {
  /** Hasil `waitForIdle`: true hanya bila antrean selesai tanpa error/unsaved. */
  idle: boolean;
  hasUnsaved: boolean;
  hasErrors: boolean;
  /** Ada konflik 409 yang tertunda selama transisi. */
  conflict: boolean;
};

export type FlushDecision =
  | { action: 'continue' }
  | { action: 'abort'; message: string }
  | { action: 'resync'; message: string };

export const FLUSH_UNSAVED_MESSAGE =
  'Jawaban terakhir belum tersimpan. Periksa koneksi lalu coba simpan atau selesaikan subtes lagi.';
export const FLUSH_CONFLICT_MESSAGE =
  'Status pengerjaan berubah. Menyinkronkan ulang dengan server.';

/** True hanya bila tidak ada pekerjaan tertunda, jawaban belum tersimpan, maupun error. */
export function isFlushConfirmed(outcome: FlushOutcome): boolean {
  return outcome.idle && !outcome.hasUnsaved && !outcome.hasErrors;
}

/**
 * - Manual: bila flush belum mengonfirmasi semua jawaban, jangan panggil finish/submit.
 *   Konflik 409 direkonsiliasi lewat resync; kegagalan biasa di-abort agar pengguna retry.
 * - Timeout (waktu benar-benar habis): server tetap otoritas, boleh lanjut finish/submit
 *   lalu state hasil server dipakai untuk rekonsiliasi.
 */
export function decideAfterFlush(reason: FlushReason, outcome: FlushOutcome): FlushDecision {
  if (isFlushConfirmed(outcome)) return { action: 'continue' };
  if (reason === 'timeout') return { action: 'continue' };
  if (outcome.conflict) return { action: 'resync', message: FLUSH_CONFLICT_MESSAGE };
  return { action: 'abort', message: FLUSH_UNSAVED_MESSAGE };
}
