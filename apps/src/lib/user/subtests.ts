import type {
  AnswerSaved,
  AttemptAnswer,
  AttemptObject,
  AttemptQuestion,
  AttemptSubtest,
  AttemptSubtestStatus
} from '#lib/api/types.ts';
import { parseIsoMs } from '#lib/user/timer.ts';

/** Attempt mode subtest memiliki minimal satu snapshot subtes. Legacy = array kosong. */
export function isSubtestAttempt(
  attempt: Pick<AttemptObject, 'subtests'> | null | undefined
): boolean {
  return Array.isArray(attempt?.subtests) && attempt.subtests.length > 0;
}

export function orderedAttemptSubtests(
  subtests: readonly AttemptSubtest[] | null | undefined
): AttemptSubtest[] {
  return [...(subtests ?? [])].sort(
    (left, right) =>
      left.order_index - right.order_index || left.subtest.localeCompare(right.subtest, 'id')
  );
}

export function orderedAttemptQuestions(
  questions: readonly AttemptQuestion[] | null | undefined
): AttemptQuestion[] {
  return [...(questions ?? [])].sort(
    (left, right) => left.order_index - right.order_index || left.id - right.id
  );
}

export function answerMap(
  answers: readonly AttemptAnswer[] | null | undefined
): Map<number, string[]> {
  const map = new Map<number, string[]>();
  for (const item of answers ?? []) map.set(item.question_id, [...item.answer]);
  return map;
}

/**
 * Subtes aktif hanya bila attempt in_progress dan `current_subtest` menunjuk subtes
 * berstatus in_progress. Saat jeda antar-subtes `current_subtest` null sehingga hasilnya null.
 */
export function activeAttemptSubtest(
  attempt: Pick<AttemptObject, 'subtests' | 'current_subtest' | 'status'>
): AttemptSubtest | null {
  if (attempt.status !== 'in_progress') return null;
  if (typeof attempt.current_subtest !== 'string' || !attempt.current_subtest) return null;
  return (
    orderedAttemptSubtests(attempt.subtests).find(
      (subtest) => subtest.status === 'in_progress' && subtest.subtest === attempt.current_subtest
    ) ?? null
  );
}

export function nextPendingSubtest(
  attempt: Pick<AttemptObject, 'subtests' | 'status'>
): AttemptSubtest | null {
  if (attempt.status !== 'in_progress') return null;
  return orderedAttemptSubtests(attempt.subtests).find((subtest) => subtest.status === 'pending') ?? null;
}

export type AttemptTimingPhase = 'legacy' | 'active' | 'paused' | 'final';

export function attemptTimingPhase(
  attempt: Pick<AttemptObject, 'subtests' | 'current_subtest' | 'status'>
): AttemptTimingPhase {
  if (!isSubtestAttempt(attempt)) return 'legacy';
  if (attempt.status !== 'in_progress') return 'final';
  return activeAttemptSubtest(attempt) ? 'active' : 'paused';
}

/**
 * Deadline aktif untuk timer: deadline subtes aktif pada mode subtest, atau deadline
 * global attempt pada mode legacy. Null saat jeda antar-subtes, final, atau tidak valid.
 */
export function attemptDeadlineMs(
  attempt: Pick<AttemptObject, 'subtests' | 'current_subtest' | 'status' | 'expires_at'>
): number | null {
  if (isSubtestAttempt(attempt)) {
    const active = activeAttemptSubtest(attempt);
    return active ? parseIsoMs(active.expires_at) : null;
  }
  return parseIsoMs(attempt.expires_at);
}

/** Deadline dari response autosave: subtest_expires_at diutamakan, fallback expires_at legacy. */
export function savedDeadline(
  saved: Pick<AnswerSaved, 'subtest_expires_at' | 'expires_at'>,
  subtestMode: boolean
): string | null {
  if (subtestMode) return saved.subtest_expires_at ?? null;
  return saved.expires_at ?? null;
}

/** True bila masih ada subtes pending setelah subtes aktif selesai (finish tidak langsung final). */
export function hasPendingSubtestAfterActive(
  subtests: readonly AttemptSubtest[] | null | undefined
): boolean {
  return (subtests ?? []).some((subtest) => subtest.status === 'pending');
}

export function subtestDurationTotal(
  subtests: readonly Pick<AttemptSubtest, 'duration_minutes'>[] | null | undefined
): number {
  let total = 0;
  for (const subtest of subtests ?? []) {
    if (Number.isFinite(subtest.duration_minutes) && subtest.duration_minutes > 0) {
      total += Math.round(subtest.duration_minutes);
    }
  }
  return total;
}

export function subtestStatusLabel(status: AttemptSubtestStatus | string): string {
  switch (status) {
    case 'pending':
      return 'Belum dimulai';
    case 'in_progress':
      return 'Sedang dikerjakan';
    case 'completed':
      return 'Selesai';
    case 'expired':
      return 'Waktu habis';
    default:
      return 'Status tidak diketahui';
  }
}
