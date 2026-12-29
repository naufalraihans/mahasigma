import { describe, expect, test } from 'bun:test';
import type { AnswerSaved, AttemptObject, AttemptSubtest } from '#lib/api/types.ts';
import {
  activeAttemptSubtest,
  answerMap,
  attemptDeadlineMs,
  attemptTimingPhase,
  hasPendingSubtestAfterActive,
  isSubtestAttempt,
  nextPendingSubtest,
  orderedAttemptQuestions,
  orderedAttemptSubtests,
  savedDeadline,
  subtestDurationTotal,
  subtestStatusLabel
} from '#lib/user/subtests.ts';
import { syncServerClock } from '#lib/user/timer.ts';

const T0 = '2026-12-21T10:00:00+07:00';
const T_EXP = '2026-12-21T10:20:30+07:00';

function subtest(overrides: Partial<AttemptSubtest> = {}): AttemptSubtest {
  return {
    subtest: 'PU',
    order_index: 0,
    duration_minutes: 20,
    status: 'pending',
    started_at: null,
    expires_at: null,
    ended_at: null,
    question_count: 3,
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
    total_questions: 5,
    current_subtest: null,
    subtests: [],
    questions: [],
    answers: [],
    score: null,
    correct_count: null,
    ...overrides
  };
}

describe('helper mode subtest attempt', () => {
  test('isSubtestAttempt membedakan legacy dan mode subtest', () => {
    expect(isSubtestAttempt(attempt())).toBe(false);
    expect(isSubtestAttempt(null)).toBe(false);
    expect(isSubtestAttempt(undefined)).toBe(false);
    expect(isSubtestAttempt(attempt({ subtests: [subtest()] }))).toBe(true);
  });

  test('orderedAttemptSubtests mengurutkan berdasarkan order_index', () => {
    const unordered = [
      subtest({ subtest: 'Literasi', order_index: 1 }),
      subtest({ subtest: 'PU', order_index: 0 })
    ];
    expect(orderedAttemptSubtests(unordered).map((item) => item.subtest)).toEqual(['PU', 'Literasi']);
    expect(orderedAttemptSubtests(unordered)[0]).toBe(unordered[1]!);
    expect(unordered[0]!.subtest).toBe('Literasi');
    expect(orderedAttemptSubtests(null)).toEqual([]);
  });

  test('activeAttemptSubtest hanya untuk current_subtest in_progress pada attempt in_progress', () => {
    const active = subtest({ status: 'in_progress', started_at: T0, expires_at: T_EXP });
    const pending = subtest({ subtest: 'Literasi', order_index: 1 });
    expect(
      activeAttemptSubtest(attempt({ current_subtest: 'PU', subtests: [active, pending] }))
    ).toEqual(active);
    expect(
      activeAttemptSubtest(attempt({ current_subtest: null, subtests: [active, pending] }))
    ).toBeNull();
    expect(
      activeAttemptSubtest(attempt({ current_subtest: 'Literasi', subtests: [active, pending] }))
    ).toBeNull();
    expect(
      activeAttemptSubtest(
        attempt({ status: 'submitted', current_subtest: 'PU', subtests: [active, pending] })
      )
    ).toBeNull();
    expect(
      activeAttemptSubtest(
        attempt({
          current_subtest: 'PU',
          subtests: [subtest({ ...active, status: 'expired', ended_at: T_EXP }), pending]
        })
      )
    ).toBeNull();
  });

  test('nextPendingSubtest mengambil pending order terkecil dan null saat final', () => {
    const done = subtest({ status: 'completed', ended_at: T_EXP });
    const next = subtest({ subtest: 'Literasi', order_index: 1 });
    const later = subtest({ subtest: 'Bahasa', order_index: 2 });
    expect(nextPendingSubtest(attempt({ subtests: [later, next, done] }))).toEqual(next);
    expect(nextPendingSubtest(attempt({ subtests: [done] }))).toBeNull();
    expect(nextPendingSubtest(attempt({ status: 'expired', subtests: [next] }))).toBeNull();
    expect(nextPendingSubtest(attempt({ subtests: [] }))).toBeNull();
  });

  test('attemptTimingPhase: legacy, active, paused, final', () => {
    expect(attemptTimingPhase(attempt())).toBe('legacy');
    const active = subtest({ status: 'in_progress', started_at: T0, expires_at: T_EXP });
    expect(
      attemptTimingPhase(attempt({ current_subtest: 'PU', subtests: [active] }))
    ).toBe('active');
    expect(attemptTimingPhase(attempt({ current_subtest: null, subtests: [active] }))).toBe('paused');
    expect(
      attemptTimingPhase(attempt({ status: 'submitted', current_subtest: null, subtests: [active] }))
    ).toBe('final');
  });

  test('attemptDeadlineMs memakai expires_at subtes aktif atau global legacy', () => {
    const active = subtest({ status: 'in_progress', started_at: T0, expires_at: T_EXP });
    const pending = subtest({ subtest: 'Literasi', order_index: 1 });
    expect(
      attemptDeadlineMs(attempt({ current_subtest: 'PU', subtests: [active, pending] }))
    ).toBe(Date.parse(T_EXP));
    expect(
      attemptDeadlineMs(attempt({ current_subtest: null, subtests: [active, pending] }))
    ).toBeNull();
    expect(
      attemptDeadlineMs(attempt({ status: 'expired', expires_at: '2026-12-21T11:00:00+07:00' }))
    ).toBe(Date.parse('2026-12-21T11:00:00+07:00'));
    expect(attemptDeadlineMs(attempt({ expires_at: null }))).toBeNull();
  });

  test('savedDeadline: subtest_expires_at diutamakan pada mode subtest, expires_at pada legacy', () => {
    const legacy: AnswerSaved = {
      question_id: 1,
      answered_at: T0,
      updated_at: T0,
      server_time: T0,
      expires_at: '2026-12-21T11:30:00+07:00',
      status: 'in_progress',
      current_subtest: null,
      subtest_expires_at: null
    };
    const subtestSaved: AnswerSaved = {
      ...legacy,
      expires_at: null,
      current_subtest: 'PU',
      subtest_expires_at: T_EXP
    };
    expect(savedDeadline(legacy, false)).toBe('2026-12-21T11:30:00+07:00');
    expect(savedDeadline(subtestSaved, true)).toBe(T_EXP);
    expect(savedDeadline({ expires_at: null, subtest_expires_at: null }, true)).toBeNull();
    expect(savedDeadline({ expires_at: 'x', subtest_expires_at: T_EXP }, false)).toBe('x');
  });

  test('timer sync untuk deadline subtest menerima expires_at global null', () => {
    const clientAt = Date.parse('2026-12-21T02:00:00Z');
    const synced = syncServerClock(
      { offsetMs: 0, expiresAtMs: 0 },
      { serverTime: T0, expiresAt: T_EXP, clientNow: clientAt }
    );
    expect(synced.expiresAtMs).toBe(Date.parse(T_EXP));
    const saved: AnswerSaved = {
      question_id: 1,
      answered_at: T0,
      updated_at: T0,
      server_time: '2026-12-21T10:00:10+07:00',
      expires_at: null,
      status: 'in_progress',
      current_subtest: 'PU',
      subtest_expires_at: '2026-12-21T10:20:40+07:00'
    };
    const updated = syncServerClock(synced, {
      serverTime: saved.server_time,
      expiresAt: savedDeadline(saved, true),
      clientNow: clientAt + 10_000
    });
    expect(updated.expiresAtMs).toBe(Date.parse('2026-12-21T10:20:40+07:00'));
    expect(updated.offsetMs).toBe(synced.offsetMs);
  });

  test('helper pendukung: pending setelah aktif, total durasi, label status, urutan soal, answerMap', () => {
    expect(hasPendingSubtestAfterActive([subtest({ status: 'in_progress' }), subtest({ status: 'pending' })])).toBe(true);
    expect(hasPendingSubtestAfterActive([subtest({ status: 'in_progress' })])).toBe(false);
    expect(subtestDurationTotal([{ duration_minutes: 20 }, { duration_minutes: 15 }])).toBe(35);
    expect(subtestDurationTotal([])).toBe(0);
    expect(subtestStatusLabel('pending')).toBe('Belum dimulai');
    expect(subtestStatusLabel('in_progress')).toBe('Sedang dikerjakan');
    expect(subtestStatusLabel('completed')).toBe('Selesai');
    expect(subtestStatusLabel('expired')).toBe('Waktu habis');
    expect(subtestStatusLabel('lain')).toBe('Status tidak diketahui');

    const questions = [
      { id: 5, subtest: 'PU', type: 'short_text' as const, order_index: 1, stem: '', options: null },
      { id: 2, subtest: 'PU', type: 'short_text' as const, order_index: 0, stem: '', options: null }
    ];
    expect(orderedAttemptQuestions(questions).map((item) => item.id)).toEqual([2, 5]);
    const map = answerMap([{ question_id: 2, answer: ['A'] }]);
    expect(map.get(2)).toEqual(['A']);
    expect(map.get(5)).toBeUndefined();
  });
});
