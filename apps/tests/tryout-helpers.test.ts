import { describe, expect, test } from 'bun:test';
import {
  classifyTryoutError,
  formatTryoutDuration,
  orderedPublicSubtests,
  parseTryoutTab,
  tryoutAccessLabel,
  tryoutActionStatusLabel,
  tryoutCardAction,
  tryoutDetailAction,
  tryoutDetailHref,
  tryoutListHref,
  tryoutQuestionTypeLabel,
  tryoutResultHref,
  tryoutReviewHref,
  tryoutShopHref,
  tryoutTotalDuration,
  tryoutWorkHref
} from '#lib/user/tryout.ts';
import { ApiError } from '#lib/api/errors.ts';
import {
  ACTIVE_ATTEMPT_KEY_PREFIX,
  activeAttemptStorageKey,
  clearActiveAttemptId,
  readActiveAttemptId,
  writeActiveAttemptId,
  type AttemptStorage
} from '#lib/user/active-attempt.ts';
import { apiErrorMessage, isRetryableApiError } from '#lib/user/errors.ts';
import { attemptStatusLabel, attemptStatusTone } from '#lib/user/helpers.ts';
import type { AttemptSummary } from '#lib/api/types.ts';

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
    submitted_at: T0,
    ...overrides
  };
}
const T0 = '2026-12-21T10:00:00+07:00';

describe('builder URL halaman tryout', () => {
  test('parseTryoutTab: hanya "riwayat" yang dikenali, sisanya "tersedia"', () => {
    expect(parseTryoutTab('riwayat')).toBe('riwayat');
    expect(parseTryoutTab('tersedia')).toBe('tersedia');
    expect(parseTryoutTab(null)).toBe('tersedia');
    expect(parseTryoutTab('')).toBe('tersedia');
    expect(parseTryoutTab('RIWAYAT')).toBe('tersedia');
    expect(parseTryoutTab('lain')).toBe('tersedia');
  });

  test('tryoutListHref: tab default bersih, riwayat + pagination sesuai query', () => {
    expect(tryoutListHref()).toBe('/tryout');
    expect(tryoutListHref({ tab: 'tersedia' })).toBe('/tryout');
    expect(tryoutListHref({ tab: 'tersedia', page: 1 })).toBe('/tryout');
    expect(tryoutListHref({ tab: 'riwayat' })).toBe('/tryout?tab=riwayat');
    expect(tryoutListHref({ tab: 'riwayat', page: 2 })).toBe('/tryout?tab=riwayat&page=2');
    expect(tryoutListHref({ tab: 'riwayat', page: 1, perPage: 20 })).toBe('/tryout?tab=riwayat');
    expect(tryoutListHref({ tab: 'riwayat', page: 3, perPage: 50 })).toBe(
      '/tryout?tab=riwayat&page=3&per_page=50'
    );
  });

  test('URL detail, kerjakan, hasil, pembahasan, dan shop', () => {
    expect(tryoutDetailHref('tryout-snbt-1')).toBe('/tryout/tryout-snbt-1');
    expect(tryoutDetailHref('a b/c')).toBe('/tryout/a%20b%2Fc');
    expect(tryoutWorkHref('tryout-snbt-1')).toBe('/tryout/tryout-snbt-1/kerjakan');
    expect(tryoutResultHref('tryout-snbt-1', 123)).toBe('/tryout/tryout-snbt-1/hasil?attempt=123');
    expect(tryoutReviewHref('tryout-snbt-1', 123)).toBe(
      '/tryout/tryout-snbt-1/pembahasan?attempt=123'
    );
    expect(tryoutShopHref()).toBe('/shop');
    // Attempt id tidak pernah masuk URL halaman pengerjaan.
    expect(tryoutWorkHref('tryout-snbt-1')).not.toContain('attempt');
  });
});

describe('helper aksi, format, dan status attempt/tryout', () => {
  test('aksi kartu: in_progress selalu lanjut walau akses berubah; sisanya ikut has_access', () => {
    expect(
      tryoutCardAction({ has_access: true, last_attempt: makeAttempt({ status: 'in_progress' }) })
    ).toBe('continue');
    expect(
      tryoutCardAction({ has_access: false, last_attempt: makeAttempt({ status: 'in_progress' }) })
    ).toBe('continue');
    expect(tryoutCardAction({ has_access: true, last_attempt: null })).toBe('start');
    expect(
      tryoutCardAction({ has_access: true, last_attempt: makeAttempt({ status: 'expired' }) })
    ).toBe('start');
    expect(
      tryoutCardAction({ has_access: false, last_attempt: makeAttempt({ status: 'submitted' }) })
    ).toBe('locked');
    expect(tryoutCardAction({ has_access: false, last_attempt: null })).toBe('locked');
  });

  test('aksi detail: active_attempt_id diutamakan, lalu has_access', () => {
    expect(tryoutDetailAction({ has_access: false, active_attempt_id: 9 })).toBe('continue');
    expect(tryoutDetailAction({ has_access: true, active_attempt_id: 9 })).toBe('continue');
    expect(tryoutDetailAction({ has_access: true, active_attempt_id: null })).toBe('start');
    expect(tryoutDetailAction({ has_access: false, active_attempt_id: null })).toBe('locked');
  });

  test('label akses, durasi, status aksi, dan tipe soal', () => {
    expect(tryoutAccessLabel(true)).toBe('Gratis');
    expect(tryoutAccessLabel(false)).toBe('Berbayar');
    expect(formatTryoutDuration(90)).toBe('90 menit');
    expect(formatTryoutDuration(45.4)).toBe('45 menit');
    expect(formatTryoutDuration(0)).toBe('Durasi tidak tersedia');
    expect(formatTryoutDuration(-5)).toBe('Durasi tidak tersedia');
    expect(formatTryoutDuration(Number.NaN)).toBe('Durasi tidak tersedia');
    expect(tryoutActionStatusLabel('continue')).toBe('Sedang dikerjakan');
    expect(tryoutActionStatusLabel('start')).toBe('Bisa dikerjakan');
    expect(tryoutActionStatusLabel('locked')).toBe('Perlu paket');
    expect(tryoutQuestionTypeLabel('single_choice')).toBe('Pilihan tunggal');
    expect(tryoutQuestionTypeLabel('multi_choice')).toBe('Pilihan ganda');
    expect(tryoutQuestionTypeLabel('true_false')).toBe('Benar atau salah');
    expect(tryoutQuestionTypeLabel('short_text')).toBe('Isian singkat');
  });

  test('subtes publik terurut dan total durasi dihitung dari jumlah subtes', () => {
    const subtests = [
      { name: 'Literasi', duration_minutes: 15, order_index: 1 },
      { name: 'PU', duration_minutes: 20, order_index: 0 }
    ];
    expect(orderedPublicSubtests(subtests).map((item) => item.name)).toEqual(['PU', 'Literasi']);
    expect(orderedPublicSubtests(undefined)).toEqual([]);
    expect(tryoutTotalDuration({ duration_minutes: 35, subtests })).toBe(35);
    expect(tryoutTotalDuration({ duration_minutes: 90, subtests: [] })).toBe(90);
    expect(tryoutTotalDuration({ duration_minutes: 90 })).toBe(90);
    expect(tryoutTotalDuration({
      duration_minutes: 90,
      subtests: [{ name: 'PU', duration_minutes: -5, order_index: 0 }]
    })).toBe(90);
  });

  test('label & tone status attempt konsisten untuk tampilan riwayat', () => {
    expect(attemptStatusLabel('in_progress')).toBe('Sedang dikerjakan');
    expect(attemptStatusLabel('submitted')).toBe('Selesai');
    expect(attemptStatusLabel('expired')).toBe('Waktu habis');
    expect(attemptStatusLabel('lain')).toBe('Status tidak diketahui');
    expect(attemptStatusTone('in_progress')).toBe('info');
    expect(attemptStatusTone('submitted')).toBe('success');
    expect(attemptStatusTone('expired')).toBe('warning');
    expect(attemptStatusTone('lain')).toBe('neutral');
  });
});

describe('pemetaan error 403/409 tryout', () => {
  test('403 PAKET_DIPERLUKAN -> upsell shop; 403 lain -> forbidden tanpa aksi', () => {
    const required = classifyTryoutError(
      new ApiError(403, 'PAKET_DIPERLUKAN', 'Paket aktif diperlukan untuk memulai tryout ini')
    );
    expect(required).toEqual({
      kind: 'package_required',
      status: 403,
      code: 'PAKET_DIPERLUKAN',
      message: 'Paket aktif diperlukan untuk memulai tryout ini',
      action: 'shop'
    });

    const forbidden = classifyTryoutError(new ApiError(403, 'FORBIDDEN', 'Akses ditolak'));
    expect(forbidden.kind).toBe('forbidden');
    expect(forbidden.action).toBe('none');
  });

  test('409 ATTEMPT_EXPIRED / ATTEMPT_FINAL -> halaman hasil', () => {
    const expired = classifyTryoutError(new ApiError(409, 'ATTEMPT_EXPIRED', 'Waktu attempt sudah habis'));
    expect(expired.kind).toBe('attempt_expired');
    expect(expired.action).toBe('result');
    expect(expired.status).toBe(409);

    const final = classifyTryoutError(new ApiError(409, 'ATTEMPT_FINAL', 'Attempt sudah selesai'));
    expect(final.kind).toBe('attempt_final');
    expect(final.action).toBe('result');
  });

  test('409 ATTEMPT_BELUM_SELESAI -> kembali ke pengerjaan; 409 lain -> hasil', () => {
    const unfinished = classifyTryoutError(
      new ApiError(409, 'ATTEMPT_BELUM_SELESAI', 'Attempt belum selesai')
    );
    expect(unfinished.kind).toBe('attempt_not_finished');
    expect(unfinished.action).toBe('work');

    const generic = classifyTryoutError(new ApiError(409, 'CONFLICT', 'Bentrok'));
    expect(generic.kind).toBe('conflict');
    expect(generic.action).toBe('result');
  });

  test('409 mode subtest dipetakan ke kind khusus dengan aksi resync', () => {
    const expired = classifyTryoutError(new ApiError(409, 'SUBTEST_EXPIRED', 'Waktu subtes aktif sudah habis'));
    expect(expired).toMatchObject({ kind: 'subtest_expired', action: 'resync', code: 'SUBTEST_EXPIRED' });
    const noActive = classifyTryoutError(new ApiError(409, 'NO_ACTIVE_SUBTEST', 'Tidak ada subtes aktif'));
    expect(noActive).toMatchObject({ kind: 'no_active_subtest', action: 'resync' });
    const wrongQuestion = classifyTryoutError(new ApiError(409, 'QUESTION_NOT_IN_ACTIVE_SUBTEST', 'Soal subtes lain'));
    expect(wrongQuestion).toMatchObject({ kind: 'question_not_in_active_subtest', action: 'resync' });
    const notSupported = classifyTryoutError(new ApiError(409, 'SUBTEST_NOT_SUPPORTED', 'Attempt legacy'));
    expect(notSupported).toMatchObject({ kind: 'subtest_not_supported', action: 'resync' });
    const incomplete = classifyTryoutError(new ApiError(409, 'ATTEMPT_INCOMPLETE', 'Masih ada subtes'));
    expect(incomplete).toMatchObject({ kind: 'attempt_incomplete', action: 'work' });
  });

  test('error lain: 401 login, 404 detail, 422 validasi, jaringan/5xx retry', () => {
    expect(classifyTryoutError(new ApiError(401, 'UNAUTHORIZED')).action).toBe('login');
    expect(classifyTryoutError(new ApiError(404, 'NOT_FOUND')).action).toBe('detail');
    expect(classifyTryoutError(new ApiError(404, 'NOT_FOUND')).kind).toBe('not_found');
    expect(classifyTryoutError(new ApiError(422, 'VALIDATION_ERROR')).kind).toBe('validation');
    expect(classifyTryoutError(new ApiError(0, 'NETWORK_ERROR')).kind).toBe('network');
    expect(classifyTryoutError(new ApiError(0, 'NETWORK_ERROR')).action).toBe('retry');
    expect(classifyTryoutError(new ApiError(500, 'INTERNAL_ERROR')).kind).toBe('server');
    expect(classifyTryoutError(new ApiError(503, 'INTERNAL_ERROR')).action).toBe('retry');
    expect(classifyTryoutError(new ApiError(429, 'TOO_MANY_REQUESTS')).kind).toBe('rate_limited');

    const unknown = classifyTryoutError(new Error('boom'), 'Fallback pesan');
    expect(unknown).toEqual({
      kind: 'unknown',
      status: null,
      code: '',
      message: 'Fallback pesan',
      action: 'none'
    });
  });

  test('isRetryableApiError hanya jaringan/408/429/5xx', () => {
    expect(isRetryableApiError(new ApiError(0, 'NETWORK_ERROR'))).toBe(true);
    expect(isRetryableApiError(new ApiError(408, 'BAD_REQUEST'))).toBe(true);
    expect(isRetryableApiError(new ApiError(429, 'TOO_MANY_REQUESTS'))).toBe(true);
    expect(isRetryableApiError(new ApiError(500, 'INTERNAL_ERROR'))).toBe(true);
    expect(isRetryableApiError(new ApiError(503, 'INTERNAL_ERROR'))).toBe(true);
    expect(isRetryableApiError(new ApiError(409, 'ATTEMPT_EXPIRED'))).toBe(false);
    expect(isRetryableApiError(new ApiError(403, 'PAKET_DIPERLUKAN'))).toBe(false);
    expect(isRetryableApiError(new ApiError(422, 'VALIDATION_ERROR'))).toBe(false);
    expect(isRetryableApiError(new ApiError(401, 'UNAUTHORIZED'))).toBe(false);
    expect(isRetryableApiError(new Error('lain'))).toBe(false);
    expect(apiErrorMessage(new ApiError(0, 'NETWORK_ERROR'))).toContain('Koneksi bermasalah');
  });
});

describe('penyimpanan attempt aktif di sessionStorage', () => {
  function memoryStorage(): AttemptStorage & { data: Map<string, string> } {
    const data = new Map<string, string>();
    return {
      data,
      getItem: (key) => data.get(key) ?? null,
      setItem: (key, value) => {
        data.set(key, value);
      },
      removeItem: (key) => {
        data.delete(key);
      }
    };
  }

  test('write/read/clear memakai key per slug dan memvalidasi id positif', () => {
    const storage = memoryStorage();
    expect(activeAttemptStorageKey('tryout-1')).toBe(`${ACTIVE_ATTEMPT_KEY_PREFIX}tryout-1`);
    expect(readActiveAttemptId('tryout-1', storage)).toBeNull();

    writeActiveAttemptId('tryout-1', 42, storage);
    expect(storage.data.get(`${ACTIVE_ATTEMPT_KEY_PREFIX}tryout-1`)).toBe('42');
    expect(readActiveAttemptId('tryout-1', storage)).toBe(42);
    expect(readActiveAttemptId('tryout-2', storage)).toBeNull();

    writeActiveAttemptId('tryout-1', 0, storage);
    writeActiveAttemptId('tryout-1', -3, storage);
    writeActiveAttemptId('tryout-1', 1.5, storage);
    expect(readActiveAttemptId('tryout-1', storage)).toBe(42);

    clearActiveAttemptId('tryout-1', storage);
    expect(readActiveAttemptId('tryout-1', storage)).toBeNull();
  });

  test('nilai tersimpan tidak valid diabaikan; storage null/melempar tidak bikin error', () => {
    const storage = memoryStorage();
    storage.setItem(`${ACTIVE_ATTEMPT_KEY_PREFIX}a`, '01');
    storage.setItem(`${ACTIVE_ATTEMPT_KEY_PREFIX}b`, 'abc');
    storage.setItem(`${ACTIVE_ATTEMPT_KEY_PREFIX}c`, '999999999999999999999');
    expect(readActiveAttemptId('a', storage)).toBeNull();
    expect(readActiveAttemptId('b', storage)).toBeNull();
    expect(readActiveAttemptId('c', storage)).toBeNull();

    expect(readActiveAttemptId('x', null)).toBeNull();
    writeActiveAttemptId('x', 1, null);
    clearActiveAttemptId('x', null);

    const throwing: AttemptStorage = {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('blocked');
      },
      removeItem: () => {
        throw new Error('blocked');
      }
    };
    expect(readActiveAttemptId('x', throwing)).toBeNull();
    expect(() => writeActiveAttemptId('x', 1, throwing)).not.toThrow();
    expect(() => clearActiveAttemptId('x', throwing)).not.toThrow();
  });
});
