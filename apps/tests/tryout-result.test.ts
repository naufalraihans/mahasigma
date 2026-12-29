import { describe, expect, test } from 'bun:test';
import { ApiError } from '#lib/api/errors.ts';
import type { AttemptSummary, ReviewItem } from '#lib/api/types.ts';
import {
  REVIEW_OUTCOME_LABELS,
  annotateReviewOptions,
  attemptProblemCopy,
  booleanReviewChoices,
  canViewAttemptReview,
  classifyAttemptViewError,
  formatCorrectCount,
  formatResultScore,
  formatReviewAnswer,
  isFinalAttemptStatus,
  parseAttemptId,
  parseAttemptQuery,
  pickLatestFinalAttempt,
  readScoreBreakdown,
  reviewItemOutcome,
  reviewOutcomeLabel,
  summarizeReviewItems
} from '#lib/user/attempt-view.ts';

const T0 = '2026-12-21T10:00:00+07:00';
const T1 = '2026-12-21T11:00:00+07:00';
const T2 = '2026-12-21T12:00:00+07:00';

function makeAttempt(overrides: Partial<AttemptSummary> = {}): AttemptSummary {
  return {
    id: 1,
    tryout_id: 10,
    tryout_slug: 'tryout-snbt-1',
    tryout_title: 'Tryout SNBT 1',
    status: 'submitted',
    score: 80,
    correct_count: 8,
    total_questions: 10,
    started_at: T0,
    submitted_at: T1,
    ...overrides
  };
}

function makeReviewItem(overrides: Partial<ReviewItem> = {}): ReviewItem {
  return {
    question_id: 101,
    subtest: 'PU',
    type: 'single_choice',
    stem: '<p>Stem</p>',
    options: [
      { id: 1, label: 'A', content: '<p>A</p>', is_correct: false },
      { id: 2, label: 'B', content: '<p>B</p>', is_correct: true }
    ],
    user_answer: ['A'],
    correct_answer: ['B'],
    is_correct: false,
    explanation: '<p>Penjelasan</p>',
    score: 0,
    ...overrides
  };
}

describe('parse attempt id dari query ?attempt=', () => {
  test('menerima bilangan bulat positif tanpa leading zero', () => {
    expect(parseAttemptId('1')).toBe(1);
    expect(parseAttemptId('123')).toBe(123);
    expect(parseAttemptId(' 42 ')).toBe(42);
    expect(parseAttemptId('9007199254740991')).toBe(Number.MAX_SAFE_INTEGER);
  });

  test('menolak nilai aneh tanpa melempar error', () => {
    expect(parseAttemptId(null)).toBeNull();
    expect(parseAttemptId(undefined)).toBeNull();
    expect(parseAttemptId('')).toBeNull();
    expect(parseAttemptId('0')).toBeNull();
    expect(parseAttemptId('-1')).toBeNull();
    expect(parseAttemptId('01')).toBeNull();
    expect(parseAttemptId('1.5')).toBeNull();
    expect(parseAttemptId('1e3')).toBeNull();
    expect(parseAttemptId('abc')).toBeNull();
    expect(parseAttemptId('12abc')).toBeNull();
    expect(parseAttemptId('999999999999999999999')).toBeNull();
  });

  test('parseAttemptQuery membedakan missing, invalid, valid, dan duplikat', () => {
    expect(parseAttemptQuery(new URLSearchParams(''))).toEqual({ kind: 'missing' });
    expect(parseAttemptQuery(new URLSearchParams('?tab=riwayat'))).toEqual({ kind: 'missing' });
    expect(parseAttemptQuery(new URLSearchParams('?attempt='))).toEqual({
      kind: 'invalid',
      raw: ''
    });
    expect(parseAttemptQuery(new URLSearchParams('?attempt=abc'))).toEqual({
      kind: 'invalid',
      raw: 'abc'
    });
    expect(parseAttemptQuery(new URLSearchParams('?attempt=-2'))).toEqual({
      kind: 'invalid',
      raw: '-2'
    });
    expect(parseAttemptQuery(new URLSearchParams('?attempt=12'))).toEqual({
      kind: 'valid',
      id: 12
    });
    expect(parseAttemptQuery(new URLSearchParams('?attempt=12&attempt=13'))).toEqual({
      kind: 'invalid',
      raw: '12&attempt=13'
    });
  });
});

describe('pemilihan attempt final terbaru', () => {
  test('menggabungkan submitted + expired dan mengambil waktu selesai terbaru', () => {
    const submittedOld = makeAttempt({ id: 1, status: 'submitted', submitted_at: T1 });
    const expiredNew = makeAttempt({ id: 2, status: 'expired', submitted_at: T2 });
    const submittedMiddle = makeAttempt({ id: 3, status: 'submitted', submitted_at: '2026-12-21T11:30:00+07:00' });
    expect(pickLatestFinalAttempt([submittedOld, expiredNew, submittedMiddle])?.id).toBe(2);
  });

  test('mengabaikan in_progress dan memilih attempt final walau in_progress lebih baru', () => {
    const active = makeAttempt({ id: 9, status: 'in_progress', submitted_at: null, started_at: T2 });
    const final = makeAttempt({ id: 4, status: 'expired', submitted_at: T1 });
    expect(pickLatestFinalAttempt([active, final])?.id).toBe(4);
    expect(pickLatestFinalAttempt([active])).toBeNull();
    expect(pickLatestFinalAttempt([])).toBeNull();
  });

  test('fallback ke started_at bila submitted_at null/tidak valid, lalu id terbesar saat seri', () => {
    const noSubmitted = makeAttempt({ id: 5, status: 'expired', submitted_at: null, started_at: T2 });
    const oldSubmitted = makeAttempt({ id: 6, status: 'submitted', submitted_at: T0, started_at: T0 });
    expect(pickLatestFinalAttempt([oldSubmitted, noSubmitted])?.id).toBe(5);

    const tieA = makeAttempt({ id: 7, status: 'submitted', submitted_at: T1 });
    const tieB = makeAttempt({ id: 8, status: 'expired', submitted_at: T1 });
    expect(pickLatestFinalAttempt([tieA, tieB])?.id).toBe(8);
  });

  test('status final & izin review hanya submitted/expired', () => {
    expect(isFinalAttemptStatus('submitted')).toBe(true);
    expect(isFinalAttemptStatus('expired')).toBe(true);
    expect(isFinalAttemptStatus('in_progress')).toBe(false);
    expect(isFinalAttemptStatus('lain')).toBe(false);
    expect(canViewAttemptReview('submitted')).toBe(true);
    expect(canViewAttemptReview('expired')).toBe(true);
    expect(canViewAttemptReview('in_progress')).toBe(false);
  });
});

describe('pemetaan error result/review (409/403/404)', () => {
  test('409 ATTEMPT_BELUM_SELESAI / ATTEMPT_INCOMPLETE -> not_finished, action kerja', () => {
    const info = classifyAttemptViewError(
      new ApiError(409, 'ATTEMPT_BELUM_SELESAI', 'Attempt belum selesai')
    );
    expect(info).toEqual({
      kind: 'not_finished',
      status: 409,
      code: 'ATTEMPT_BELUM_SELESAI',
      message: 'Attempt belum selesai',
      action: 'work'
    });
    const incomplete = classifyAttemptViewError(
      new ApiError(409, 'ATTEMPT_INCOMPLETE', 'Masih ada subtes yang belum selesai')
    );
    expect(incomplete).toMatchObject({
      kind: 'not_finished',
      status: 409,
      code: 'ATTEMPT_INCOMPLETE',
      action: 'work'
    });
  });

  test('403 -> forbidden + detail; 404 -> not_found + detail', () => {
    const forbidden = classifyAttemptViewError(new ApiError(403, 'FORBIDDEN', 'Akses ditolak'));
    expect(forbidden.kind).toBe('forbidden');
    expect(forbidden.action).toBe('detail');
    expect(forbidden.message).toBe('Akses ditolak');

    const notFound = classifyAttemptViewError(new ApiError(404, 'NOT_FOUND', ''));
    expect(notFound.kind).toBe('not_found');
    expect(notFound.action).toBe('detail');
    expect(notFound.message).toBe('Datanya nggak ada atau sudah dihapus.');
  });

  test('401, jaringan, 5xx, dan error tak dikenal', () => {
    expect(classifyAttemptViewError(new ApiError(401, 'UNAUTHORIZED')).action).toBe('login');
    expect(classifyAttemptViewError(new ApiError(0, 'NETWORK_ERROR')).kind).toBe('network');
    expect(classifyAttemptViewError(new ApiError(0, 'NETWORK_ERROR')).action).toBe('retry');
    expect(classifyAttemptViewError(new ApiError(500, 'INTERNAL_ERROR')).kind).toBe('server');
    expect(classifyAttemptViewError(new ApiError(503, 'INTERNAL_ERROR')).action).toBe('retry');

    const unknown = classifyAttemptViewError(new Error('boom'), 'Fallback');
    expect(unknown).toEqual({
      kind: 'unknown',
      status: null,
      code: '',
      message: 'Fallback',
      action: 'none'
    });
  });

  test('copy state masalah membedakan hasil vs pembahasan dan memakai detail API', () => {
    expect(attemptProblemCopy('not_finished', 'result').title).toBe('Hasil belum tersedia');
    expect(attemptProblemCopy('not_finished', 'review').title).toBe('Pembahasan belum tersedia');
    expect(attemptProblemCopy('empty', 'result').title).toBe('Belum ada hasil tryout');
    expect(attemptProblemCopy('invalid', 'result').title).toBe('Tautan hasil tidak valid');
    expect(attemptProblemCopy('invalid', 'review').title).toBe('Tautan pembahasan tidak valid');
    expect(attemptProblemCopy('forbidden', 'result', 'Akses ditolak').description).toBe(
      'Akses ditolak'
    );
    expect(attemptProblemCopy('not_found', 'review', '').description).toContain(
      'tidak ditemukan'
    );
  });
});

describe('parsing score_breakdown & format skor', () => {
  test('membaca baris subtest valid, mengurutkan nama, dan mengambil _total', () => {
    const summary = readScoreBreakdown({
      PPU: { score: 75, correct: 3, total: 4, weight: 2 },
      PU: { score: 100.5, correct: 2, total: 2, weight: 1.5 },
      _total: 82.25
    });
    expect(summary.total).toBe(82.25);
    expect(summary.rows).toEqual([
      { subtest: 'PPU', score: 75, correct: 3, total: 4, weight: 2 },
      { subtest: 'PU', score: 100.5, correct: 2, total: 2, weight: 1.5 }
    ]);
  });

  test('bentuk tidak valid diabaikan, tidak pernah cast buta', () => {
    expect(readScoreBreakdown(null)).toEqual({ rows: [], total: null });
    expect(readScoreBreakdown('x')).toEqual({ rows: [], total: null });
    expect(readScoreBreakdown([])).toEqual({ rows: [], total: null });
    expect(readScoreBreakdown({ _total: '80', PU: { score: 80 } })).toEqual({
      rows: [],
      total: null
    });
    const mixed = readScoreBreakdown({
      _total: 50,
      BAD: { score: '100', correct: 1, total: 1, weight: 1 },
      MISSING_WEIGHT: { score: 50, correct: 1, total: 2 },
      NULL_ROW: null,
      OK: { score: 50, correct: 1, total: 2, weight: 1 }
    });
    expect(mixed.total).toBe(50);
    expect(mixed.rows).toHaveLength(1);
    expect(mixed.rows[0]?.subtest).toBe('OK');
  });

  test('format skor gaya Indonesia dan fallback aman', () => {
    expect(formatResultScore(83.333)).toBe('83,33');
    expect(formatResultScore(100)).toBe('100');
    expect(formatResultScore(0)).toBe('0');
    expect(formatResultScore(null)).toBe('-');
    expect(formatResultScore(Number.NaN)).toBe('-');
    expect(formatCorrectCount(3, 4)).toBe('Benar 3 dari 4 soal');
    expect(formatCorrectCount(0, 0)).toBe('Benar 0 dari 0 soal');
    expect(formatCorrectCount(null, 4)).toBe('Jumlah jawaban benar belum tersedia');
    expect(formatCorrectCount(3, undefined)).toBe('Jumlah jawaban benar belum tersedia');
  });
});

describe('label benar/salah/kosong & format jawaban review', () => {
  test('outcome per item: benar, salah, kosong (termasuk short_text spasi)', () => {
    expect(reviewItemOutcome({ is_correct: true, user_answer: ['B'] })).toBe('correct');
    expect(reviewItemOutcome({ is_correct: false, user_answer: ['A'] })).toBe('wrong');
    expect(reviewItemOutcome({ is_correct: false, user_answer: [] })).toBe('empty');
    expect(reviewItemOutcome({ is_correct: false, user_answer: [''] })).toBe('empty');
    expect(reviewItemOutcome({ is_correct: false, user_answer: ['   '] })).toBe('empty');

    expect(REVIEW_OUTCOME_LABELS).toEqual({ correct: 'Benar', wrong: 'Salah', empty: 'Kosong' });
    expect(reviewOutcomeLabel('correct')).toBe('Benar');
    expect(reviewOutcomeLabel('wrong')).toBe('Salah');
    expect(reviewOutcomeLabel('empty')).toBe('Kosong');
  });

  test('summary menghitung total, benar, salah, kosong', () => {
    const items = [
      makeReviewItem({ question_id: 1, is_correct: true, user_answer: ['B'] }),
      makeReviewItem({ question_id: 2, is_correct: false, user_answer: ['A'] }),
      makeReviewItem({ question_id: 3, is_correct: false, user_answer: [] }),
      makeReviewItem({ question_id: 4, is_correct: false, user_answer: [''] })
    ];
    expect(summarizeReviewItems(items)).toEqual({ total: 4, correct: 1, wrong: 1, empty: 2 });
    expect(summarizeReviewItems([])).toEqual({ total: 0, correct: 0, wrong: 0, empty: 0 });
  });

  test('formatReviewAnswer: pilihan, multi, true/false, short text, kosong', () => {
    expect(formatReviewAnswer('single_choice', ['B'])).toBe('B');
    expect(formatReviewAnswer('multi_choice', ['C', 'A'])).toBe('C, A');
    expect(formatReviewAnswer('true_false', ['true'])).toBe('Benar');
    expect(formatReviewAnswer('true_false', ['false'])).toBe('Salah');
    expect(formatReviewAnswer('short_text', ['  Jakarta '])).toBe('Jakarta');
    expect(formatReviewAnswer('multi_choice', [])).toBe('Kosong');
    expect(formatReviewAnswer('short_text', ['  '])).toBe('Kosong');
    expect(formatReviewAnswer('single_choice', null)).toBe('Kosong');
  });

  test('annotateReviewOptions menandai kunci & pilihan user', () => {
    const marks = annotateReviewOptions(makeReviewItem({ user_answer: ['A', 'B'] }));
    expect(marks.map((entry) => [entry.option.label, entry.isCorrect, entry.isChosen])).toEqual([
      ['A', false, true],
      ['B', true, true]
    ]);
  });

  test('booleanReviewChoices menandai kunci & pilihan true/false', () => {
    expect(booleanReviewChoices({ correct_answer: ['true'], user_answer: ['false'] })).toEqual([
      { value: 'true', label: 'Benar', isCorrect: true, isChosen: false },
      { value: 'false', label: 'Salah', isCorrect: false, isChosen: true }
    ]);
    expect(booleanReviewChoices({ correct_answer: ['false'], user_answer: [] })).toEqual([
      { value: 'true', label: 'Benar', isCorrect: false, isChosen: false },
      { value: 'false', label: 'Salah', isCorrect: true, isChosen: false }
    ]);
  });
});
