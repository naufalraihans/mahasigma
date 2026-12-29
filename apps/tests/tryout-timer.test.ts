import { describe, expect, test } from 'bun:test';
import {
  computeClockOffset,
  formatRemaining,
  parseIsoMs,
  remainingMs,
  serverNowMs,
  syncServerClock,
  timerTone
} from '#lib/user/timer.ts';

const T0 = '2026-12-21T10:00:00+07:00'; // 03:00:00Z
const CLIENT_AT_T0 = Date.parse('2026-12-21T02:00:00Z'); // jam klien 1 jam lebih lambat

describe('timer server-authoritative: offset & sinkronisasi', () => {
  test('computeClockOffset memakai server_time - clientNow saat response diterima', () => {
    expect(computeClockOffset(T0, CLIENT_AT_T0)).toBe(60 * 60 * 1000);
    expect(computeClockOffset(T0, Date.parse(T0))).toBe(0);
    expect(computeClockOffset('bukan-tanggal', CLIENT_AT_T0)).toBeNull();
    expect(computeClockOffset('', CLIENT_AT_T0)).toBeNull();
    expect(computeClockOffset(null, CLIENT_AT_T0)).toBeNull();
    expect(computeClockOffset(T0, Number.NaN)).toBeNull();
  });

  test('parseIsoMs menerima RFC3339 dengan offset +07:00 dan menolak nilai kosong', () => {
    expect(parseIsoMs(T0)).toBe(Date.parse('2026-12-21T03:00:00Z'));
    expect(parseIsoMs('2026-12-21T03:00:00Z')).toBe(Date.parse('2026-12-21T03:00:00Z'));
    expect(parseIsoMs(null)).toBeNull();
    expect(parseIsoMs(undefined)).toBeNull();
    expect(parseIsoMs('  ')).toBeNull();
    expect(parseIsoMs('2026-99-99')).toBeNull();
  });

  test('syncServerClock memperbarui offset dan deadline dari response server', () => {
    const expires = '2026-12-21T10:30:00+07:00';
    const initial = syncServerClock(
      { offsetMs: 0, expiresAtMs: 0 },
      { serverTime: T0, expiresAt: expires, clientNow: CLIENT_AT_T0 }
    );
    expect(initial.offsetMs).toBe(3_600_000);
    expect(initial.expiresAtMs).toBe(Date.parse(expires));

    // Autosave berikutnya: server_time lebih maju 10 detik dan grace/deadline bergeser +30 detik.
    const nextExpires = '2026-12-21T10:30:30+07:00';
    const updated = syncServerClock(initial, {
      serverTime: '2026-12-21T10:00:10+07:00',
      expiresAt: nextExpires,
      clientNow: CLIENT_AT_T0 + 10_000
    });
    expect(updated.offsetMs).toBe(3_600_000);
    expect(updated.expiresAtMs).toBe(Date.parse(nextExpires));
  });

  test('server_time tidak valid mempertahankan offset lama; expires_at valid tetap menimpa deadline', () => {
    const current = { offsetMs: 5000, expiresAtMs: 100_000 };
    const onlyDeadline = syncServerClock(current, {
      serverTime: 'rusak',
      expiresAt: '2026-12-21T10:30:00+07:00',
      clientNow: 1_000
    });
    expect(onlyDeadline.offsetMs).toBe(5000);
    expect(onlyDeadline.expiresAtMs).toBe(Date.parse('2026-12-21T10:30:00+07:00'));

    const onlyOffset = syncServerClock(current, {
      serverTime: T0,
      expiresAt: null,
      clientNow: CLIENT_AT_T0
    });
    expect(onlyOffset.offsetMs).toBe(3_600_000);
    expect(onlyOffset.expiresAtMs).toBe(100_000);

    const unchanged = syncServerClock(current, {
      serverTime: 'rusak',
      expiresAt: 'rusak',
      clientNow: 1000
    });
    expect(unchanged).toBe(current);
  });
  test('response stale pada scope subtes yang sama tidak memundurkan offset maupun deadline', () => {
    const scope = 'subtest:PU:1';
    const newer = syncServerClock(
      { offsetMs: 0, expiresAtMs: 0 },
      {
        serverTime: '2026-12-21T10:00:10+07:00',
        expiresAt: '2026-12-21T10:20:40+07:00',
        clientNow: CLIENT_AT_T0 + 10_000,
        scope
      }
    );
    expect(newer.offsetMs).toBe(60 * 60 * 1000);
    expect(newer.expiresAtMs).toBe(Date.parse('2026-12-21T10:20:40+07:00'));

    const stale = syncServerClock(newer, {
      serverTime: '2026-12-21T10:00:05+07:00',
      expiresAt: '2026-12-21T10:20:35+07:00',
      clientNow: CLIENT_AT_T0 + 10_500,
      scope
    });
    expect(stale).toBe(newer);
    expect(stale.offsetMs).toBe(60 * 60 * 1000);
    expect(stale.expiresAtMs).toBe(Date.parse('2026-12-21T10:20:40+07:00'));
  });

  test('scope subtes baru selalu menerima sinkronisasi walau timestamp/deadline berbeda', () => {
    const pu = syncServerClock(
      { offsetMs: 0, expiresAtMs: 0 },
      {
        serverTime: '2026-12-21T10:00:30+07:00',
        expiresAt: '2026-12-21T10:20:30+07:00',
        clientNow: CLIENT_AT_T0 + 30_000,
        scope: 'subtest:PU:1'
      }
    );
    const literasi = syncServerClock(pu, {
      serverTime: '2026-12-21T10:00:05+07:00',
      expiresAt: '2026-12-21T10:10:00+07:00',
      clientNow: CLIENT_AT_T0 + 5_000,
      scope: 'subtest:Literasi:2'
    });
    expect(literasi.syncScope).toBe('subtest:Literasi:2');
    expect(literasi.offsetMs).toBe(60 * 60 * 1000);
    expect(literasi.expiresAtMs).toBe(Date.parse('2026-12-21T10:10:00+07:00'));
  });

  test('deadline absolut server tetap otoritas pada response lebih baru (termasuk lebih pendek)', () => {
    const scope = 'subtest:PU:1';
    const first = syncServerClock(
      { offsetMs: 0, expiresAtMs: 0 },
      {
        serverTime: '2026-12-21T10:00:10+07:00',
        expiresAt: '2026-12-21T10:25:00+07:00',
        clientNow: CLIENT_AT_T0 + 10_000,
        scope
      }
    );
    const shortened = syncServerClock(first, {
      serverTime: '2026-12-21T10:00:20+07:00',
      expiresAt: '2026-12-21T10:15:00+07:00',
      clientNow: CLIENT_AT_T0 + 20_000,
      scope
    });
    expect(shortened.expiresAtMs).toBe(Date.parse('2026-12-21T10:15:00+07:00'));
    expect(shortened.offsetMs).toBe(60 * 60 * 1000);
  });
});

describe('timer server-authoritative: drift, koreksi, habis', () => {
  test('sisa waktu dihitung dari deadline - (clientNow + offset), bukan jam dinding klien mentah', () => {
    const deadline = Date.parse('2026-12-21T10:10:00+07:00');
    const offset = computeClockOffset(T0, CLIENT_AT_T0)!;

    // Jam klien 1 jam lebih lambat; 5 menit kemudian sisa tetap 5 menit, bukan 65 menit.
    const fiveMinutesLater = CLIENT_AT_T0 + 5 * 60 * 1000;
    expect(serverNowMs(fiveMinutesLater, offset)).toBe(Date.parse('2026-12-21T10:05:00+07:00'));
    expect(remainingMs(deadline, fiveMinutesLater, offset)).toBe(5 * 60 * 1000);

    // Tick berulang tidak mengakumulasi drift: selalu dihitung ulang dari deadline absolut.
    const t1 = remainingMs(deadline, fiveMinutesLater + 1500, offset);
    const t2 = remainingMs(deadline, fiveMinutesLater + 1500, offset);
    expect(t1).toBe(5 * 60 * 1000 - 1500);
    expect(t2).toBe(t1);
  });

  test('koreksi offset saat server_time baru datang mengatasi drift jam klien', () => {
    const deadline = Date.parse('2026-12-21T10:10:00+07:00');
    const synced = syncServerClock(
      { offsetMs: 0, expiresAtMs: deadline },
      { serverTime: T0, expiresAt: '2026-12-21T10:10:00+07:00', clientNow: CLIENT_AT_T0 }
    );

    // Klien maju 5 menit sendiri (drift) tanpa waktu nyata berlalu.
    const driftedClientNow = CLIENT_AT_T0 + 5 * 60 * 1000;
    expect(remainingMs(synced.expiresAtMs, driftedClientNow, synced.offsetMs)).toBe(5 * 60 * 1000);

    // Response server berikutnya mengoreksi offset: server ternyata baru 10:01, sisa 9 menit.
    const corrected = syncServerClock(synced, {
      serverTime: '2026-12-21T10:01:00+07:00',
      expiresAt: '2026-12-21T10:10:00+07:00',
      clientNow: driftedClientNow
    });
    expect(corrected.offsetMs).toBe(
      Date.parse('2026-12-21T10:01:00+07:00') - driftedClientNow
    );
    expect(remainingMs(corrected.expiresAtMs, driftedClientNow, corrected.offsetMs)).toBe(
      9 * 60 * 1000
    );
  });

  test('tepat di deadline dan sesudahnya sisa waktu 0 (habis)', () => {
    const deadline = Date.parse(T0);
    const offset = 0;
    expect(remainingMs(deadline, deadline - 1, offset)).toBe(1);
    expect(remainingMs(deadline, deadline, offset)).toBe(0);
    expect(remainingMs(deadline, deadline + 30_000, offset)).toBe(0);
    expect(remainingMs(Number.NaN, deadline, offset)).toBe(0);
    expect(remainingMs(deadline, deadline, Number.NaN)).toBe(0);
  });

  test('formatRemaining: MM:SS di bawah 1 jam, HH:MM:SS >= 1 jam, 00:00 saat habis', () => {
    expect(formatRemaining(0)).toBe('00:00');
    expect(formatRemaining(-5000)).toBe('00:00');
    expect(formatRemaining(Number.NaN)).toBe('00:00');
    expect(formatRemaining(1)).toBe('00:01');
    expect(formatRemaining(999)).toBe('00:01');
    expect(formatRemaining(1000)).toBe('00:01');
    expect(formatRemaining(59_999)).toBe('01:00');
    expect(formatRemaining(60_000)).toBe('01:00');
    expect(formatRemaining(90_500)).toBe('01:31');
    expect(formatRemaining(3_599_000)).toBe('59:59');
    expect(formatRemaining(3_600_000)).toBe('01:00:00');
    expect(formatRemaining(5_400_000)).toBe('01:30:00');
  });

  test('timerTone: badge 5 menit, 1 menit, dan habis', () => {
    expect(timerTone(Number.NaN)).toBe('expired');
    expect(timerTone(0)).toBe('expired');
    expect(timerTone(-1)).toBe('expired');
    expect(timerTone(1)).toBe('urgent');
    expect(timerTone(60_000)).toBe('urgent');
    expect(timerTone(60_001)).toBe('warning');
    expect(timerTone(5 * 60 * 1000)).toBe('warning');
    expect(timerTone(5 * 60 * 1000 + 1)).toBe('normal');
  });
});
