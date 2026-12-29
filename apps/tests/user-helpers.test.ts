import { describe, expect, test } from 'bun:test';
import { ApiError } from '#lib/api/errors.ts';
import { formatRupiah } from '#lib/shared/format/currency.ts';
import { formatDate, formatDateTimeWIB } from '#lib/shared/format/date.ts';
import { formatScore } from '#lib/shared/format/number.ts';
import { validateChangePassword, validateProfile } from '#lib/shared/validation/profile.ts';
import { apiErrorMessage, fieldErrorMessage } from '#lib/user/errors.ts';
import {
  attemptStatusLabel,
  attemptStatusTone,
  isFinalOrderStatus,
  isPendingOrder,
  isSyncableOrder,
  orderStatusLabel,
  orderStatusTone,
  parseOrderId,
  safePaymentUrl,
  userInitials
} from '#lib/user/helpers.ts';
import { USER_NAV_ITEMS, userNavKey } from '#lib/user/nav.ts';
import {
  SYNC_COOLDOWN_MS,
  SYNC_COOLDOWN_SECONDS,
  MAX_SYNC_POLL_REQUESTS,
  canContinueSyncPolling,
  canSyncNow,
  createSyncPollSession,
  createSyncThrottle,
  recordSyncPollRequest,
  stopSyncPollSession,
  syncRemainingMs,
  syncRemainingSeconds
} from '#lib/user/sync-throttle.ts';

describe('format Rupiah', () => {
  const normalize = (value: string) => value.replace(/\u00a0/g, ' ');

  test('nominal positif diformat gaya Indonesia tanpa desimal', () => {
    expect(normalize(formatRupiah(99000))).toBe('Rp 99.000');
    expect(normalize(formatRupiah(1250000))).toBe('Rp 1.250.000');
    expect(normalize(formatRupiah(1500))).toBe('Rp 1.500');
  });

  test('nol, negatif, dan nilai tidak valid menjadi Gratis', () => {
    expect(formatRupiah(0)).toBe('Gratis');
    expect(formatRupiah(-10)).toBe('Gratis');
    expect(formatRupiah(Number.NaN)).toBe('Gratis');
    expect(formatRupiah(Number.POSITIVE_INFINITY)).toBe('Gratis');
  });
});

describe('format tanggal dan jam WIB', () => {
  test('tanggal tetap format Indonesia', () => {
    expect(formatDate('2026-12-19T01:21:12+07:00')).toBe('19 Desember 2026');
    expect(formatDate('2026-12-19T18:30:00Z')).toBe('20 Desember 2026');
  });

  test('tanggal + jam dikonversi ke Asia/Jakarta dan diberi akhiran WIB', () => {
    expect(formatDateTimeWIB('2026-12-19T18:30:00Z')).toBe('20 Desember 2026, 01.30 WIB');
    expect(formatDateTimeWIB('2026-12-21T07:05:00Z')).toBe('21 Desember 2026, 14.05 WIB');
    expect(formatDateTimeWIB('2026-01-01T00:00:00+07:00')).toBe('1 Januari 2026, 00.00 WIB');
  });

  test('nilai kosong/tidak valid mengembalikan fallback', () => {
    expect(formatDateTimeWIB(null)).toBe('Tanggal belum tersedia');
    expect(formatDateTimeWIB(undefined)).toBe('Tanggal belum tersedia');
    expect(formatDateTimeWIB('')).toBe('Tanggal belum tersedia');
    expect(formatDateTimeWIB('bukan-tanggal', '-')).toBe('-');
    expect(formatDateTimeWIB(new Date('invalid'))).toBe('Tanggal belum tersedia');
  });
});

describe('format skor', () => {
  test('angka diformat dengan koma desimal, maksimal 2 digit', () => {
    expect(formatScore(100)).toBe('100');
    expect(formatScore(72.5)).toBe('72,5');
    expect(formatScore(72.555)).toBe('72,56');
    expect(formatScore(0)).toBe('0');
  });

  test('null/undefined/NaN memakai fallback', () => {
    expect(formatScore(null)).toBe('Belum ada');
    expect(formatScore(undefined)).toBe('Belum ada');
    expect(formatScore(Number.NaN)).toBe('Belum ada');
    expect(formatScore(null, '-')).toBe('-');
  });
});

describe('label status order dan attempt', () => {
  test('semua status order punya label Bahasa Indonesia', () => {
    expect(orderStatusLabel('pending')).toBe('Menunggu pembayaran');
    expect(orderStatusLabel('paid')).toBe('Lunas');
    expect(orderStatusLabel('expired')).toBe('Kedaluwarsa');
    expect(orderStatusLabel('failed')).toBe('Gagal');
    expect(orderStatusLabel('canceled')).toBe('Dibatalkan');
    expect(orderStatusLabel('aneh')).toBe('Status tidak diketahui');
    expect(orderStatusLabel(null)).toBe('Status tidak diketahui');
  });

  test('tone status order membedakan pending, paid, gagal, netral', () => {
    expect(orderStatusTone('pending')).toBe('warning');
    expect(orderStatusTone('paid')).toBe('success');
    expect(orderStatusTone('failed')).toBe('danger');
    expect(orderStatusTone('expired')).toBe('neutral');
    expect(orderStatusTone('canceled')).toBe('neutral');
    expect(orderStatusTone('aneh')).toBe('neutral');
  });

  test('semua status attempt punya label dan tone', () => {
    expect(attemptStatusLabel('in_progress')).toBe('Sedang dikerjakan');
    expect(attemptStatusLabel('submitted')).toBe('Selesai');
    expect(attemptStatusLabel('expired')).toBe('Waktu habis');
    expect(attemptStatusLabel('x')).toBe('Status tidak diketahui');
    expect(attemptStatusTone('in_progress')).toBe('info');
    expect(attemptStatusTone('submitted')).toBe('success');
    expect(attemptStatusTone('expired')).toBe('warning');
    expect(attemptStatusTone('x')).toBe('neutral');
  });

  test('hanya pending yang bisa dibayar; pending dan expired bisa disinkronkan', () => {
    expect(isPendingOrder('pending')).toBe(true);
    expect(isPendingOrder('paid')).toBe(false);
    expect(isSyncableOrder('pending')).toBe(true);
    expect(isSyncableOrder('expired')).toBe(true);
    expect(isSyncableOrder('paid')).toBe(false);
    expect(isSyncableOrder('failed')).toBe(false);
    expect(isSyncableOrder('canceled')).toBe(false);
    expect(isFinalOrderStatus('paid')).toBe(true);
    expect(isFinalOrderStatus('expired')).toBe(false);
    expect(isFinalOrderStatus('failed')).toBe(true);
    expect(isFinalOrderStatus('canceled')).toBe(true);
    expect(isFinalOrderStatus('pending')).toBe(false);
  });
});

describe('poll sync transaksi yang dibatasi', () => {
  test('poll menghitung sync awal dan berhenti pada maksimal lima request', () => {
    const session = createSyncPollSession(31);
    const throttle = createSyncThrottle(() => 0);
    throttle.record(31, 0);

    expect(MAX_SYNC_POLL_REQUESTS).toBe(5);
    expect(session.requestCount).toBe(1);
    expect(canContinueSyncPolling(session, 'pending')).toBe(true);
    expect(canContinueSyncPolling(session, 'expired')).toBe(true);
    expect(canContinueSyncPolling(session, 'paid')).toBe(false);
    expect(recordSyncPollRequest(session, throttle, 59_999)).toBe(false);
    expect(session.requestCount).toBe(1);

    for (let count = 2; count <= MAX_SYNC_POLL_REQUESTS; count += 1) {
      const at = (count - 1) * SYNC_COOLDOWN_MS;
      expect(recordSyncPollRequest(session, throttle, at)).toBe(true);
      expect(session.requestCount).toBe(count);
    }

    expect(canContinueSyncPolling(session, 'pending')).toBe(false);
    expect(recordSyncPollRequest(session, throttle, MAX_SYNC_POLL_REQUESTS * SYNC_COOLDOWN_MS)).toBe(
      false
    );
  });

  test('poll berhenti untuk status selain pending/expired dan setelah dibatalkan', () => {
    const session = createSyncPollSession(32);

    expect(canContinueSyncPolling(session, 'failed')).toBe(false);
    expect(canContinueSyncPolling(session, 'canceled')).toBe(false);
    stopSyncPollSession(session);
    expect(canContinueSyncPolling(session, 'pending')).toBe(false);
  });

  test('setiap request otomatis tetap mencatat throttle per order 60 detik', () => {
    const session = createSyncPollSession(33);
    const throttle = createSyncThrottle(() => 0);
    throttle.record(33, 1_000);

    expect(recordSyncPollRequest(session, throttle, 60_999)).toBe(false);
    expect(recordSyncPollRequest(session, throttle, 61_000)).toBe(true);
    expect(throttle.lastSyncAt(33)).toBe(61_000);
    expect(throttle.remainingMs(33, 61_001)).toBe(59_999);
  });
});

describe('logika throttle sync 60 detik', () => {
  test('konstanta cooldown 60 detik', () => {
    expect(SYNC_COOLDOWN_MS).toBe(60_000);
    expect(SYNC_COOLDOWN_SECONDS).toBe(60);
  });

  test('belum pernah sync berarti boleh sync', () => {
    expect(syncRemainingMs(null, 1_000)).toBe(0);
    expect(syncRemainingMs(undefined, 1_000)).toBe(0);
    expect(syncRemainingSeconds(null, 1_000)).toBe(0);
    expect(canSyncNow(null, 1_000)).toBe(true);
  });

  test('batas tepat 60 detik: 59.999 ms belum boleh, 60.000 ms boleh', () => {
    const last = 10_000;
    expect(syncRemainingMs(last, last + 59_999)).toBe(1);
    expect(syncRemainingSeconds(last, last + 59_999)).toBe(1);
    expect(canSyncNow(last, last + 59_999)).toBe(false);
    expect(syncRemainingMs(last, last + 60_000)).toBe(0);
    expect(syncRemainingSeconds(last, last + 60_000)).toBe(0);
    expect(canSyncNow(last, last + 60_000)).toBe(true);
    expect(syncRemainingMs(last, last + 120_000)).toBe(0);
  });

  test('throttle per order mencatat waktu sebelum request dan tidak bocor antar order', () => {
    let now = 5_000;
    const throttle = createSyncThrottle(() => now);

    expect(throttle.canSync(1)).toBe(true);
    expect(throttle.record(1)).toBe(5_000);
    expect(throttle.lastSyncAt(1)).toBe(5_000);
    expect(throttle.remainingMs(1)).toBe(60_000);
    expect(throttle.remainingSeconds(1)).toBe(60);
    expect(throttle.canSync(1)).toBe(false);

    expect(throttle.canSync(2)).toBe(true);
    expect(throttle.lastSyncAt(2)).toBeNull();

    now = 5_000 + 59_000;
    expect(throttle.remainingSeconds(1)).toBe(1);
    expect(throttle.canSync(1)).toBe(false);

    now = 5_000 + 60_000;
    expect(throttle.remainingMs(1)).toBe(0);
    expect(throttle.canSync(1)).toBe(true);

    // Record ulang menggeser cooldown dari request terakhir.
    throttle.record(1);
    now += 10_000;
    expect(throttle.canSync(1)).toBe(false);
    expect(throttle.remainingSeconds(1)).toBe(50);

    throttle.reset();
    expect(throttle.lastSyncAt(1)).toBeNull();
  });
});

describe('helper order dan navigasi user', () => {
  test('parseOrderId hanya menerima integer positif tanpa leading zero', () => {
    expect(parseOrderId('123')).toBe(123);
    expect(parseOrderId(' 45 ')).toBe(45);
    expect(parseOrderId('0')).toBeNull();
    expect(parseOrderId('01')).toBeNull();
    expect(parseOrderId('-3')).toBeNull();
    expect(parseOrderId('abc')).toBeNull();
    expect(parseOrderId('1.5')).toBeNull();
    expect(parseOrderId('')).toBeNull();
    expect(parseOrderId(null)).toBeNull();
  });

  test('safePaymentUrl hanya mengizinkan http(s) absolut', () => {
    expect(safePaymentUrl('https://checkout.doku.com/pay/abc')).toBe(
      'https://checkout.doku.com/pay/abc'
    );
    expect(safePaymentUrl(' http://localhost:9000/pay ')).toBe('http://localhost:9000/pay');
    expect(safePaymentUrl('javascript:alert(1)')).toBeNull();
    expect(safePaymentUrl('/relative')).toBeNull();
    expect(safePaymentUrl('')).toBeNull();
    expect(safePaymentUrl(null)).toBeNull();
  });

  test('inisial user maksimal 2 huruf', () => {
    expect(userInitials('Budi Santoso')).toBe('BS');
    expect(userInitials('  Admin  ')).toBe('AD');
    expect(userInitials('A')).toBe('A');
    expect(userInitials('')).toBe('M');
  });

  test('userNavKey memetakan pathname ke item nav', () => {
    expect(USER_NAV_ITEMS.map((item) => item.href)).toEqual([
      '/dashboard',
      '/tryout',
      '/transaksi',
      '/profil'
    ]);
    expect(USER_NAV_ITEMS.find((item) => item.key === 'tryout')).toEqual({
      key: 'tryout',
      label: 'Tryout',
      href: '/tryout'
    });
    expect(userNavKey('/dashboard')).toBe('dashboard');
    expect(userNavKey('/tryout')).toBe('tryout');
    expect(userNavKey('/tryout/tryout-snbt-1')).toBe('tryout');
    expect(userNavKey('/tryout/tryout-snbt-1/kerjakan')).toBe('tryout');
    expect(userNavKey('/transaksi')).toBe('transaksi');
    expect(userNavKey('/profil')).toBe('profil');
    expect(userNavKey('/dashboard/lainnya')).toBe('dashboard');
    expect(userNavKey('/')).toBeNull();
    expect(userNavKey('/profilx')).toBeNull();
    expect(userNavKey('/tryoutx')).toBeNull();
  });
});

describe('validasi profil dan ganti password', () => {
  test('nama profil wajib non-kosong setelah trim', () => {
    expect(validateProfile({ name: '   ' })).toEqual({ name: 'Nama wajib diisi.' });
    expect(validateProfile({ name: 'Budi' })).toEqual({});
  });

  test('ganti password: current wajib, baru 8–72 byte, konfirmasi cocok', () => {
    const empty = validateChangePassword({
      currentPassword: '',
      newPassword: '',
      confirmPassword: ''
    });
    expect(empty.currentPassword).toContain('wajib diisi');
    expect(empty.newPassword).toContain('wajib diisi');
    expect(empty.confirmPassword).toContain('wajib diisi');

    const tooShort = validateChangePassword({
      currentPassword: 'lama12345',
      newPassword: 'pendek',
      confirmPassword: 'pendek'
    });
    expect(tooShort.newPassword).toContain('minimal 8 karakter');
    expect(tooShort.confirmPassword).toBeUndefined();

    const tooManyBytes = validateChangePassword({
      currentPassword: 'lama12345',
      newPassword: 'é'.repeat(37),
      confirmPassword: 'é'.repeat(37)
    });
    expect(tooManyBytes.newPassword).toContain('72 byte');

    const mismatch = validateChangePassword({
      currentPassword: 'lama12345',
      newPassword: 'passwordBaru1',
      confirmPassword: 'passwordBaru2'
    });
    expect(mismatch.confirmPassword).toBe('Konfirmasi password tidak cocok.');

    expect(
      validateChangePassword({
        currentPassword: 'lama12345',
        newPassword: 'é'.repeat(36),
        confirmPassword: 'é'.repeat(36)
      })
    ).toEqual({});
  });
});

describe('pesan error area user', () => {
  test('apiErrorMessage memetakan jaringan, 5xx, 429, dan pesan server', () => {
    expect(apiErrorMessage(new ApiError(0, 'NETWORK_ERROR'))).toContain('Koneksi bermasalah');
    expect(apiErrorMessage(new ApiError(500, 'INTERNAL_ERROR'))).toContain('Server lagi bermasalah');
    expect(apiErrorMessage(new ApiError(429, 'TOO_MANY_REQUESTS', 'Terlalu banyak permintaan'))).toBe(
      'Terlalu banyak permintaan'
    );
    expect(apiErrorMessage(new ApiError(400, 'BAD_REQUEST', 'Password saat ini salah'))).toBe(
      'Password saat ini salah'
    );
    expect(apiErrorMessage(new Error('boom'), 'Fallback')).toBe('Fallback');
  });

  test('fieldErrorMessage mengambil pesan detail sesuai field', () => {
    const error = new ApiError(422, 'VALIDATION_ERROR', 'Request tidak valid', [
      { field: 'new_password', message: 'Password harus 8-72 byte' }
    ]);
    expect(fieldErrorMessage(error, 'new_password')).toBe('Password harus 8-72 byte');
    expect(fieldErrorMessage(error, 'name')).toBeNull();
  });
});
