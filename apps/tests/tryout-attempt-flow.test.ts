import { describe, expect, test } from 'bun:test';
import { ApiError } from '#lib/api/errors.ts';
import type { AnswerSaved, AttemptObject, AttemptSubtest } from '#lib/api/types.ts';
import { createAutosaveQueue } from '#lib/user/answer-queue.ts';
import {
  decideAfterFlush,
  canOpenFinishConfirm,
  FLUSH_CONFLICT_MESSAGE,
  FLUSH_UNSAVED_MESSAGE,
  isFlushConfirmed
} from '#lib/user/attempt-flow.ts';
import { attemptDeadlineMs } from '#lib/user/subtests.ts';

const T0 = '2026-12-21T10:00:00+07:00';

function saved(questionId: number): AnswerSaved {
  return {
    question_id: questionId,
    answered_at: '2026-12-21T10:00:01+07:00',
    updated_at: '2026-12-21T10:00:01+07:00',
    server_time: '2026-12-21T10:00:01+07:00',
    expires_at: '2026-12-21T11:30:00+07:00',
    status: 'in_progress',
    current_subtest: null,
    subtest_expires_at: null
  };
}

function subtest(overrides: Partial<AttemptSubtest> = {}): AttemptSubtest {
  return {
    subtest: 'PU',
    order_index: 0,
    duration_minutes: 20,
    status: 'pending',
    started_at: null,
    expires_at: null,
    ended_at: null,
    question_count: 2,
    ...overrides
  };
}

function attempt(overrides: Partial<AttemptObject> = {}): AttemptObject {
  return {
    id: 1,
    tryout: { id: 10, slug: 'tryout-snbt', title: 'Tryout SNBT' },
    status: 'in_progress',
    started_at: T0,
    expires_at: null,
    server_time: T0,
    duration_minutes: 35,
    total_questions: 2,
    current_subtest: null,
    subtests: [],
    questions: [],
    answers: [],
    score: null,
    correct_count: null,
    ...overrides
  };
}

describe('konfirmasi selesai subtes saat deadline tidak tersedia', () => {
  const base = {
    subtestMode: true,
    hasActiveSubtest: true,
    frozen: false,
    submitting: false,
    terminal: false,
    deadlineAvailable: false,
    remainingMs: 0
  };

  test('deadline subtes null/invalid tidak mengunci dialog finish manual', () => {
    for (const expiresAt of [null, 'bukan-tanggal']) {
      const active = subtest({ status: 'in_progress', started_at: T0, expires_at: expiresAt });
      const state = attempt({ current_subtest: 'PU', subtests: [active] });
      expect(attemptDeadlineMs(state)).toBeNull();
      expect(
        canOpenFinishConfirm({ ...base, deadlineAvailable: false, remainingMs: 0 })
      ).toBe(true);
    }
  });

  test('selesai manual tetap ditolak saat deadline tersedia sudah habis atau state terkunci', () => {
    expect(canOpenFinishConfirm({ ...base, deadlineAvailable: true, remainingMs: 0 })).toBe(false);
    expect(canOpenFinishConfirm({ ...base, deadlineAvailable: true, remainingMs: 1000 })).toBe(true);
    expect(canOpenFinishConfirm({ ...base, hasActiveSubtest: false })).toBe(false);
    expect(canOpenFinishConfirm({ ...base, subtestMode: false })).toBe(false);
    expect(canOpenFinishConfirm({ ...base, frozen: true })).toBe(false);
    expect(canOpenFinishConfirm({ ...base, submitting: true })).toBe(false);
    expect(canOpenFinishConfirm({ ...base, terminal: true })).toBe(false);
  });
});

describe('keputusan flush sebelum finish/submit', () => {
  test('flush lengkap -> continue; gagal manual -> abort, timeout -> continue, konflik manual -> resync', () => {
    const confirmed = { idle: true, hasUnsaved: false, hasErrors: false, conflict: false };
    expect(isFlushConfirmed(confirmed)).toBe(true);
    expect(decideAfterFlush('manual', confirmed)).toEqual({ action: 'continue' });
    expect(decideAfterFlush('timeout', confirmed)).toEqual({ action: 'continue' });

    const failed = { idle: false, hasUnsaved: true, hasErrors: true, conflict: false };
    expect(isFlushConfirmed(failed)).toBe(false);
    expect(decideAfterFlush('manual', failed)).toEqual({
      action: 'abort',
      message: FLUSH_UNSAVED_MESSAGE
    });
    expect(decideAfterFlush('timeout', failed)).toEqual({ action: 'continue' });

    const idleButUnsaved = { idle: true, hasUnsaved: true, hasErrors: false, conflict: false };
    expect(isFlushConfirmed(idleButUnsaved)).toBe(false);
    expect(decideAfterFlush('manual', idleButUnsaved).action).toBe('abort');

    const idleWithError = { idle: true, hasUnsaved: false, hasErrors: true, conflict: false };
    expect(isFlushConfirmed(idleWithError)).toBe(false);
    expect(decideAfterFlush('manual', idleWithError).action).toBe('abort');

    const conflict = { idle: false, hasUnsaved: false, hasErrors: true, conflict: true };
    expect(decideAfterFlush('manual', conflict)).toEqual({
      action: 'resync',
      message: FLUSH_CONFLICT_MESSAGE
    });
    expect(decideAfterFlush('timeout', conflict)).toEqual({ action: 'continue' });
  });

  test('flush gagal saat finish manual -> abort, retry berhasil -> continue', async () => {
    let attemptCount = 0;
    const queue = createAutosaveQueue({
      debounceMs: 5000,
      save: async (qid) => {
        attemptCount += 1;
        if (attemptCount === 1) throw new ApiError(0, 'NETWORK_ERROR');
        return saved(qid);
      }
    });
    queue.seed(1, 'single_choice', null);
    queue.setAnswer(1, ['A']);
    queue.closeForSubmit();

    const firstIdle = await queue.waitForIdle(100);
    const first = decideAfterFlush('manual', {
      idle: firstIdle,
      hasUnsaved: queue.hasUnsaved(),
      hasErrors: queue.hasErrors(),
      conflict: false
    });
    expect(first).toEqual({ action: 'abort', message: FLUSH_UNSAVED_MESSAGE });
    expect(queue.hasUnsaved()).toBe(true);

    queue.resume();
    queue.retry(1);
    const secondIdle = await queue.waitForIdle(100);
    const second = decideAfterFlush('manual', {
      idle: secondIdle,
      hasUnsaved: queue.hasUnsaved(),
      hasErrors: queue.hasErrors(),
      conflict: false
    });
    expect(second).toEqual({ action: 'continue' });
    expect(attemptCount).toBe(2);
  });
});
