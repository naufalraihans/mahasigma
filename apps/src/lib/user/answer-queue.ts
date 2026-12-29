import type { AnswerSaved, QuestionType } from '#lib/api/types.ts';
import { ApiError } from '#lib/api/errors.ts';
import { answersEqual, canSendBlankAnswer, isBlankAnswer, normalizeAnswer } from '#lib/user/answers.ts';
import { apiErrorMessage, isRetryableApiError } from '#lib/user/errors.ts';
import { classifyTryoutError } from '#lib/user/tryout.ts';

/** Debounce autosave per soal: cukup lama untuk coalesce, cukup cepat agar work tidak hilang. */
export const AUTOSAVE_DEBOUNCE_MS = 700;
/** Batas total request autosave in-flight lintas soal. */
export const AUTOSAVE_MAX_IN_FLIGHT = 2;

export type SaveStatus = 'idle' | 'pending' | 'saving' | 'saved' | 'error';

export type AutosaveState = {
  status: SaveStatus;
  error: string | null;
  retryable: boolean;
};

export type AutosaveSaveFn = (questionId: number, answer: string[]) => Promise<AnswerSaved>;

export type AutosaveTimers = {
  setTimeout: (handler: () => void, timeout: number) => unknown;
  clearTimeout: (handle: unknown) => void;
};

export type AutosaveConflictCode =
  | 'ATTEMPT_EXPIRED'
  | 'ATTEMPT_FINAL'
  | 'SUBTEST_EXPIRED'
  | 'NO_ACTIVE_SUBTEST'
  | 'QUESTION_NOT_IN_ACTIVE_SUBTEST'
  | 'SUBTEST_NOT_SUPPORTED';

export type AutosaveQueueOptions = {
  save: AutosaveSaveFn;
  debounceMs?: number;
  maxInFlight?: number;
  onState?: (questionId: number, state: AutosaveState) => void;
  onSaved?: (questionId: number, saved: AnswerSaved) => void;
  onConflict?: (code: AutosaveConflictCode, message: string) => void;
  onNotFound?: (message: string) => void;
  onUnauthorized?: (message: string) => void;
  timers?: AutosaveTimers;
};

export interface AutosaveQueue {
  seed(questionId: number, type: QuestionType, savedAnswer: readonly string[] | null): void;
  setAnswer(questionId: number, rawAnswer: readonly string[]): void;
  retry(questionId: number): void;
  retryAll(): void;
  hasUnsaved(): boolean;
  hasInFlight(): boolean;
  hasErrors(): boolean;
  getState(questionId: number): AutosaveState;
  /** Batalkan semua debounce + simpanan tertunda; hanya menunggu request in-flight selesai. */
  freeze(): void;
  /** Kunci input lalu kirim segera semua simpanan tertunda (dipakai sebelum submit manual). */
  closeForSubmit(): void;
  /**
   * Kembalikan mode flushing ke open setelah finish manual dibatalkan karena flush gagal.
   * Simpanan yang gagal tetap tersimpan untuk retry eksplisit; tidak ada loop kirim otomatis.
   */
  resume(): void;
  /**
   * Tunggu antrean selesai dan semua jawaban terkonfirmasi tersimpan maksimal `timeoutMs`.
   * Mengembalikan false bila timeout, masih ada in-flight, atau ada jawaban gagal/belum tersimpan.
   */
  waitForIdle(timeoutMs: number): Promise<boolean>;
  destroy(): void;
}

type Mode = 'open' | 'flushing' | 'frozen';

type Entry = {
  id: number;
  type: QuestionType;
  /** Payload terakhir yang dikonfirmasi server; null = belum ada jawaban tersimpan. */
  saved: string[] | null;
  /** Nilai terbaru dari UI (setelah normalisasi). */
  desired: string[];
  pending: string[] | null;
  inflight: string[] | null;
  timer: unknown | null;
  ready: boolean;
  status: SaveStatus;
  error: string | null;
  retryable: boolean;
};

const DEFAULT_TIMERS: AutosaveTimers = {
  setTimeout: (handler, timeout) => setTimeout(handler, timeout),
  clearTimeout: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>)
};

export function createAutosaveQueue(options: AutosaveQueueOptions): AutosaveQueue {
  const debounceMs = Math.max(0, options.debounceMs ?? AUTOSAVE_DEBOUNCE_MS);
  const maxInFlight = Math.max(1, Math.floor(options.maxInFlight ?? AUTOSAVE_MAX_IN_FLIGHT));
  const timers = options.timers ?? DEFAULT_TIMERS;
  const entries = new Map<number, Entry>();
  const idleWaiters = new Set<() => void>();
  let mode: Mode = 'open';
  let active = 0;
  let notFoundNotified = false;
  let unauthorizedNotified = false;

  function clearTimer(entry: Entry): void {
    if (entry.timer !== null) {
      timers.clearTimeout(entry.timer);
      entry.timer = null;
    }
  }

  function emit(entry: Entry): void {
    options.onState?.(entry.id, {
      status: entry.status,
      error: entry.error,
      retryable: entry.retryable
    });
  }

  function setState(
    entry: Entry,
    status: SaveStatus,
    error: string | null,
    retryable: boolean
  ): void {
    if (entry.status === status && entry.error === error && entry.retryable === retryable) return;
    entry.status = status;
    entry.error = error;
    entry.retryable = retryable;
    emit(entry);
  }

  function sameAsSaved(entry: Entry, payload: readonly string[]): boolean {
    if (entry.saved !== null) return answersEqual(entry.type, entry.saved, payload);
    return isBlankAnswer(entry.type, payload);
  }

  function settleState(entry: Entry): void {
    if (entry.inflight !== null) return;
    setState(entry, entry.saved !== null ? 'saved' : 'idle', null, false);
  }

  function isBusy(): boolean {
    if (active > 0) return true;
    for (const entry of entries.values()) {
      if (entry.inflight !== null) return true;
      if (
        mode !== 'frozen' &&
        entry.pending !== null &&
        entry.timer === null &&
        entry.ready
      ) {
        return true;
      }
    }
    return false;
  }

  function isComplete(): boolean {
    return !isBusy() && !hasUnsaved() && !hasErrors();
  }

  function notifyIdle(): void {
    if (isBusy()) return;
    for (const waiter of [...idleWaiters]) {
      idleWaiters.delete(waiter);
      waiter();
    }
  }

  function schedule(entry: Entry): void {
    clearTimer(entry);
    entry.timer = timers.setTimeout(() => {
      entry.timer = null;
      if (mode === 'frozen' || entry.pending === null) return;
      entry.ready = true;
      pump();
    }, debounceMs);
  }

  function freezeAll(code: AutosaveConflictCode, message: string): void {
    if (mode === 'frozen') return;
    mode = 'frozen';
    for (const entry of entries.values()) {
      clearTimer(entry);
      entry.pending = null;
      entry.ready = false;
    }
    options.onConflict?.(code, message);
    notifyIdle();
  }

  function startSend(entry: Entry): void {
    const payload = entry.pending;
    if (payload === null) return;
    entry.pending = null;
    entry.inflight = payload;
    entry.ready = false;
    clearTimer(entry);
    active += 1;
    setState(entry, 'saving', null, false);

    let promise: Promise<AnswerSaved>;
    try {
      promise = Promise.resolve(options.save(entry.id, [...payload]));
    } catch (error) {
      promise = Promise.reject(error);
    }

    promise.then(
      (saved) => {
        active -= 1;
        entry.inflight = null;
        entry.saved = payload;
        entry.error = null;
        entry.retryable = false;

        if (mode === 'frozen') {
          setState(entry, 'saved', null, false);
          options.onSaved?.(entry.id, saved);
          notifyIdle();
          return;
        }

        if (entry.pending !== null && answersEqual(entry.type, entry.pending, entry.saved)) {
          entry.pending = null;
        }
        if (entry.pending === null) {
          if (answersEqual(entry.type, entry.desired, entry.saved)) {
            setState(entry, 'saved', null, false);
          } else if (sameAsSaved(entry, entry.desired)) {
            setState(entry, entry.saved !== null ? 'saved' : 'idle', null, false);
          } else {
            // Nilai terbaru belum terkirim (mis. berubah saat in-flight): kirim setelah debounce.
            entry.pending = entry.desired;
            if (mode === 'flushing') {
              entry.ready = true;
            } else {
              setState(entry, 'pending', null, false);
              schedule(entry);
            }
          }
        } else {
          setState(entry, 'pending', null, false);
        }
        options.onSaved?.(entry.id, saved);
        pump();
        notifyIdle();
      },
      (error) => {
        active -= 1;
        entry.inflight = null;
        if (mode === 'frozen') {
          notifyIdle();
          return;
        }

        if (entry.pending === null) entry.pending = payload;
        const info = classifyTryoutError(error, 'Gagal menyimpan jawaban.');
        const conflictCode: AutosaveConflictCode | null =
          info.kind === 'attempt_expired'
            ? 'ATTEMPT_EXPIRED'
            : info.kind === 'attempt_final'
              ? 'ATTEMPT_FINAL'
              : info.kind === 'subtest_expired'
                ? 'SUBTEST_EXPIRED'
                : info.kind === 'no_active_subtest'
                  ? 'NO_ACTIVE_SUBTEST'
                  : info.kind === 'question_not_in_active_subtest'
                    ? 'QUESTION_NOT_IN_ACTIVE_SUBTEST'
                    : info.kind === 'subtest_not_supported'
                      ? 'SUBTEST_NOT_SUPPORTED'
                      : null;
        if (conflictCode) {
          setState(entry, 'error', info.message, false);
          freezeAll(conflictCode, info.message);
          return;
        }
        if (info.kind === 'unauthorized') {
          entry.ready = false;
          clearTimer(entry);
          setState(entry, 'error', info.message, false);
          if (!unauthorizedNotified) {
            unauthorizedNotified = true;
            options.onUnauthorized?.(info.message);
          }
          notifyIdle();
          return;
        }
        if (info.kind === 'not_found') {
          entry.ready = false;
          clearTimer(entry);
          setState(entry, 'error', info.message, false);
          if (!notFoundNotified) {
            notFoundNotified = true;
            options.onNotFound?.(info.message);
          }
          notifyIdle();
          return;
        }

        entry.ready = false;
        clearTimer(entry);
        if (entry.pending !== null && sameAsSaved(entry, entry.pending)) {
          entry.pending = null;
          settleState(entry);
        } else {
          const retryable = isRetryableApiError(error);
          const message =
            error instanceof ApiError ? apiErrorMessage(error, info.message) : info.message;
          setState(entry, 'error', message, retryable);
        }
        pump();
        notifyIdle();
      }
    );
  }

  function pump(): void {
    if (mode === 'frozen') return;
    for (const entry of entries.values()) {
      if (entry.pending !== null && entry.inflight === null && sameAsSaved(entry, entry.pending)) {
        entry.pending = null;
        entry.ready = false;
        settleState(entry);
      }
    }
    while (active < maxInFlight) {
      let chosen: Entry | null = null;
      for (const entry of entries.values()) {
        if (entry.inflight !== null || entry.pending === null) continue;
        if (entry.status === 'error') {
          // Gagal tidak boleh dikirim ulang otomatis; hanya retry eksplisit / closeForSubmit.
          if (!entry.retryable || !entry.ready) continue;
        } else if (!entry.ready && mode !== 'flushing') {
          continue;
        }
        chosen = entry;
        break;
      }
      if (!chosen) break;
      startSend(chosen);
    }
    notifyIdle();
  }

  function seed(
    questionId: number,
    type: QuestionType,
    savedAnswer: readonly string[] | null
  ): void {
    const existing = entries.get(questionId);
    if (existing) clearTimer(existing);
    const saved = savedAnswer === null ? null : normalizeAnswer(type, savedAnswer);
    entries.set(questionId, {
      id: questionId,
      type,
      saved,
      desired: saved ?? normalizeAnswer(type, []),
      pending: null,
      inflight: null,
      timer: null,
      ready: false,
      status: saved !== null ? 'saved' : 'idle',
      error: null,
      retryable: false
    });
  }

  function setAnswer(questionId: number, rawAnswer: readonly string[]): void {
    if (mode !== 'open') return;
    const entry = entries.get(questionId);
    if (!entry) return;
    const normalized = normalizeAnswer(entry.type, rawAnswer);
    if (answersEqual(entry.type, entry.desired, normalized)) return;
    entry.desired = normalized;
    clearTimer(entry);
    entry.ready = false;

    // Kembali ke nilai yang sedang in-flight: tidak perlu kirim ulang setelahnya.
    if (entry.inflight !== null && answersEqual(entry.type, entry.inflight, normalized)) {
      entry.pending = null;
      if (entry.error !== null || entry.status !== 'saving') {
        setState(entry, 'saving', null, false);
      }
      return;
    }

    const blank = isBlankAnswer(entry.type, normalized);
    if (blank && !canSendBlankAnswer(entry.type)) {
      // Radio/true_false tidak punya aksi mengosongkan; pertahankan nilai sebelumnya.
      entry.desired = entry.inflight ?? entry.saved ?? normalizeAnswer(entry.type, []);
      if (entry.inflight === null) {
        entry.pending = null;
        setState(entry, entry.saved !== null ? 'saved' : 'idle', null, false);
      }
      return;
    }

    if (blank && entry.saved === null && entry.inflight === null) {
      entry.pending = null;
      setState(entry, 'idle', null, false);
      return;
    }

    if (
      !blank &&
      entry.saved !== null &&
      entry.inflight === null &&
      answersEqual(entry.type, entry.saved, normalized)
    ) {
      entry.pending = null;
      setState(entry, 'saved', null, false);
      return;
    }

    entry.pending = normalized;
    setState(entry, 'pending', null, false);
    schedule(entry);
  }

  function retry(questionId: number): void {
    if (mode === 'frozen') return;
    const entry = entries.get(questionId);
    if (!entry || entry.status !== 'error' || !entry.retryable || entry.pending === null) return;
    clearTimer(entry);
    entry.ready = true;
    setState(entry, 'pending', null, false);
    pump();
  }

  function retryAll(): void {
    if (mode === 'frozen') return;
    let any = false;
    for (const entry of entries.values()) {
      if (entry.status !== 'error' || !entry.retryable || entry.pending === null) continue;
      clearTimer(entry);
      entry.ready = true;
      setState(entry, 'pending', null, false);
      any = true;
    }
    if (any) pump();
  }

  function hasUnsaved(): boolean {
    for (const entry of entries.values()) {
      if (entry.inflight !== null) return true;
      if (entry.pending !== null && !sameAsSaved(entry, entry.pending)) return true;
    }
    return false;
  }

  function hasInFlight(): boolean {
    if (active > 0) return true;
    for (const entry of entries.values()) {
      if (entry.inflight !== null) return true;
    }
    return false;
  }

  function hasErrors(): boolean {
    for (const entry of entries.values()) {
      if (entry.status === 'error') return true;
    }
    return false;
  }

  function getState(questionId: number): AutosaveState {
    const entry = entries.get(questionId);
    if (!entry) return { status: 'idle', error: null, retryable: false };
    return { status: entry.status, error: entry.error, retryable: entry.retryable };
  }

  function freeze(): void {
    mode = 'frozen';
    for (const entry of entries.values()) {
      clearTimer(entry);
      entry.pending = null;
      entry.ready = false;
    }
    notifyIdle();
  }

  function closeForSubmit(): void {
    if (mode === 'frozen') return;
    mode = 'flushing';
    for (const entry of entries.values()) {
      clearTimer(entry);
      entry.timer = null;
      entry.ready = false;
      if (entry.pending === null) continue;
      if (sameAsSaved(entry, entry.pending)) {
        entry.pending = null;
        settleState(entry);
        continue;
      }
      if (entry.status === 'error' && !entry.retryable) continue;
      entry.ready = true;
    }
    pump();
  }

  function resume(): void {
    if (mode !== 'flushing') return;
    mode = 'open';
    for (const entry of entries.values()) {
      if (entry.inflight !== null || entry.pending === null) continue;
      // Error menunggu retry eksplisit/pengguna atau closeForSubmit berikutnya.
      if (entry.status === 'error') continue;
      if (entry.timer === null && !entry.ready) schedule(entry);
    }
    pump();
  }

  function waitForIdle(timeoutMs: number): Promise<boolean> {
    if (isComplete()) return Promise.resolve(true);
    if (!isBusy()) return Promise.resolve(false);
    return new Promise((resolve) => {
      let settled = false;
      let timeoutHandle: unknown = null;
      const finish = (ok: boolean): void => {
        if (settled) return;
        settled = true;
        if (timeoutHandle !== null) timers.clearTimeout(timeoutHandle);
        idleWaiters.delete(onIdle);
        resolve(ok);
      };
      const onIdle = (): void => finish(isComplete());
      idleWaiters.add(onIdle);
      const wait = Math.max(0, timeoutMs);
      if (wait === 0) {
        finish(isComplete());
        return;
      }
      timeoutHandle = timers.setTimeout(() => finish(isComplete()), wait);
    });
  }

  function destroy(): void {
    mode = 'frozen';
    for (const entry of entries.values()) {
      clearTimer(entry);
      entry.pending = null;
      entry.ready = false;
    }
    for (const waiter of [...idleWaiters]) {
      idleWaiters.delete(waiter);
      waiter();
    }
  }

  return {
    seed,
    setAnswer,
    retry,
    retryAll,
    hasUnsaved,
    hasInFlight,
    hasErrors,
    getState,
    freeze,
    closeForSubmit,
    resume,
    waitForIdle,
    destroy
  };
}
