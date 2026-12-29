import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import type { AttemptSummary } from '#lib/api/types.ts';
import {
  SCORE_MAX,
  clampScore,
  formatShortDateWIB,
  ringGeometry,
  scorePercent,
  scoreTicks,
  scoredAttempts,
  shortTryoutLabel
} from '#lib/user/score-visuals.ts';

const read = (path: string) => readFileSync(path, 'utf8');

function makeAttempt(overrides: Partial<AttemptSummary> & { id: number }): AttemptSummary {
  return {
    tryout_id: 1,
    tryout_slug: `tryout-${overrides.id}`,
    tryout_title: `Tryout ${overrides.id}`,
    status: 'submitted',
    score: 70,
    correct_count: 7,
    total_questions: 10,
    started_at: '2026-12-01T01:00:00Z',
    submitted_at: '2026-12-01T02:00:00Z',
    ...overrides
  };
}

describe('geometri gauge dan bar skor', () => {
  test('scorePercent dan clampScore membatasi 0..100 serta menangani null/NaN', () => {
    expect(SCORE_MAX).toBe(100);
    expect(scorePercent(0)).toBe(0);
    expect(scorePercent(50)).toBe(50);
    expect(scorePercent(100)).toBe(100);
    expect(scorePercent(140)).toBe(100);
    expect(scorePercent(-10)).toBe(0);
    expect(scorePercent(null)).toBe(0);
    expect(scorePercent(undefined)).toBe(0);
    expect(scorePercent(Number.NaN)).toBe(0);
    expect(scorePercent(Number.POSITIVE_INFINITY)).toBe(0);
    expect(scorePercent(40, 0)).toBe(0);
    expect(clampScore(120)).toBe(100);
    expect(clampScore(-5)).toBe(0);
    expect(clampScore(null)).toBe(0);
    expect(clampScore(30, 50)).toBe(30);
  });

  test('ringGeometry menghitung radius, keliling, dan dash offset dengan benar', () => {
    const empty = ringGeometry(null, { size: 120, strokeWidth: 10 });
    expect(empty.percent).toBe(0);
    expect(empty.radius).toBe(55);
    expect(empty.dashOffset).toBe(empty.circumference);
    expect(empty.circumference).toBeCloseTo(2 * Math.PI * 55, 1);

    const half = ringGeometry(50, { size: 120, strokeWidth: 10 });
    expect(half.percent).toBe(50);
    expect(half.dashOffset).toBeCloseTo(half.circumference / 2, 1);

    const zero = ringGeometry(0, { size: 120, strokeWidth: 10 });
    expect(zero.percent).toBe(0);
    expect(zero.dashOffset).toBe(zero.circumference);

    const full = ringGeometry(150, { size: 120, strokeWidth: 10 });
    expect(full.percent).toBe(100);
    expect(full.dashOffset).toBe(0);

    const negative = ringGeometry(-25);
    expect(negative.percent).toBe(0);
    expect(negative.dashOffset).toBe(negative.circumference);
  });

  test('scoreTicks menghasilkan 0, tengah, maksimum yang aman', () => {
    expect(scoreTicks()).toEqual([0, 50, 100]);
    expect(scoreTicks(50)).toEqual([0, 25, 50]);
    expect(scoreTicks(0)).toEqual([0, 50, 100]);
    expect(scoreTicks(Number.NaN)).toEqual([0, 50, 100]);
  });
});

describe('data tren skor attempt', () => {
  test('hanya attempt final berskor, urut lama ke baru, maksimal 5', () => {
    const attempts: AttemptSummary[] = [
      makeAttempt({
        id: 8,
        score: 70,
        submitted_at: '2026-12-08T02:00:00Z',
        started_at: '2026-12-08T01:00:00Z'
      }),
      makeAttempt({
        id: 7,
        status: 'in_progress',
        score: null,
        submitted_at: null,
        started_at: '2026-12-07T01:00:00Z'
      }),
      makeAttempt({
        id: 6,
        score: 90,
        submitted_at: '2026-12-06T02:00:00Z',
        started_at: '2026-12-06T01:00:00Z'
      }),
      makeAttempt({
        id: 5,
        status: 'submitted',
        score: null,
        submitted_at: '2026-12-05T02:00:00Z',
        started_at: '2026-12-05T01:00:00Z'
      }),
      makeAttempt({
        id: 4,
        status: 'expired',
        score: 45,
        submitted_at: '2026-12-04T02:00:00Z',
        started_at: '2026-12-04T01:00:00Z'
      }),
      makeAttempt({
        id: 3,
        score: 60,
        submitted_at: '2026-12-03T02:00:00Z',
        started_at: '2026-12-03T01:00:00Z'
      }),
      makeAttempt({
        id: 2,
        score: 55,
        submitted_at: '2026-12-02T02:00:00Z',
        started_at: '2026-12-02T01:00:00Z'
      }),
      makeAttempt({
        id: 1,
        score: 30,
        submitted_at: '2026-12-01T02:00:00Z',
        started_at: '2026-12-01T01:00:00Z'
      })
    ];

    const points = scoredAttempts(attempts);
    expect(points.map((point) => point.id)).toEqual([2, 3, 4, 6, 8]);
    expect(points.map((point) => point.score)).toEqual([55, 60, 45, 90, 70]);
    expect(points[0]?.percent).toBe(55);
    expect(points[2]?.percent).toBe(45);
    expect(points.every((point) => point.label.length > 0 && point.dateLabel.length > 0)).toBe(true);
  });

  test('mengembalikan array kosong bila tidak ada attempt final berskor', () => {
    expect(scoredAttempts([])).toEqual([]);
    expect(scoredAttempts(null)).toEqual([]);
    expect(
      scoredAttempts([
        makeAttempt({ id: 1, status: 'in_progress', score: null, submitted_at: null }),
        makeAttempt({ id: 2, status: 'submitted', score: null })
      ])
    ).toEqual([]);
  });

  test('persentase bar di-clamp 0..100 untuk skor di luar rentang', () => {
    const points = scoredAttempts([
      makeAttempt({ id: 1, score: 150, submitted_at: '2026-12-01T02:00:00Z' }),
      makeAttempt({ id: 2, score: -20, submitted_at: '2026-12-02T02:00:00Z' })
    ]);
    expect(points.map((point) => point.percent)).toEqual([100, 0]);
  });

  test('label pendek dan tanggal singkat aman untuk nilai kosong/aneh', () => {
    expect(shortTryoutLabel('Tryout SNBT 1')).toBe('Tryout SNBT 1');
    expect(shortTryoutLabel('Simulasi SNBT Nasional 2026')).toBe('Simulasi SNBT…');
    expect(shortTryoutLabel('')).toBe('Tryout');
    expect(shortTryoutLabel(null)).toBe('Tryout');
    const long = shortTryoutLabel('Tryout Nasional Berbasis Komputer SNBT 2026');
    expect(long.length).toBeLessThanOrEqual(16);
    expect(long.endsWith('…')).toBe(true);

    expect(formatShortDateWIB('2026-12-25T10:00:00+07:00')).toContain('25');
    expect(formatShortDateWIB('bukan-tanggal')).toBe('-');
    expect(formatShortDateWIB(null)).toBe('-');
  });
});

describe('dashboard dan halaman hasil memakai visualisasi skor', () => {
  const dashboard = read('src/routes/(user)/dashboard/+page.svelte');
  const hasil = read('src/routes/(user)/tryout/[slug]/hasil/+page.svelte');
  const ring = read('src/lib/user/components/ScoreRing.svelte');
  const bars = read('src/lib/user/components/SubtestScoreBars.svelte');
  const chart = read('src/lib/user/components/AttemptScoreChart.svelte');

  test('dashboard tanpa deskripsi lama dan tanpa kartu Total attempt', () => {
    expect(dashboard).not.toContain(
      'Pantau progres tryout, skor per subtest, dan akses paket kamu dalam satu tempat.'
    );
    expect(dashboard).not.toContain('Total attempt');
    expect(dashboard).not.toContain('attempts_total');
    expect(dashboard).not.toContain('ListChecks');

    const headerStart = dashboard.indexOf('<PageHeader');
    const headerEnd = dashboard.indexOf('/>', headerStart);
    expect(headerStart).toBeGreaterThan(-1);
    const pageHeader = dashboard.slice(headerStart, headerEnd);
    expect(pageHeader).toContain('title="Dashboard"');
    expect(pageHeader).not.toContain('description');
  });

  test('dashboard tetap menampilkan Skor terbaik, durasi terformat, dan grafik baru', () => {
    expect(dashboard).toContain('Skor terbaik');
    expect(dashboard).toContain('formatScore(dashboard.best_score)');
    expect(dashboard).toContain('<ScoreRing score={dashboard.best_score} label="Skor terbaik"');
    expect(dashboard).toContain('<AttemptScoreChart points={scorePoints} />');
    expect(dashboard).toContain('<SubtestScoreBars scores={subtestScores} />');
    expect(dashboard).toContain('formatTryoutDuration(tryout.duration_minutes)');
    expect(dashboard).not.toContain('{tryout.duration_minutes} menit');
    expect(dashboard).toContain('{#if scorePoints.length > 0}');
  });

  test('halaman hasil memuat ScoreRing skor akhir dan SubtestScoreBars berbobot', () => {
    expect(hasil).toContain("import ScoreRing from '#lib/user/components/ScoreRing.svelte'");
    expect(hasil).toContain('<ScoreRing score={result.score} label="Skor akhir"');
    expect(hasil).toContain('<SubtestScoreBars scores={subtestScores} caption="Skor subtest" showWeight />');
    expect(hasil).toContain('formatResultScore(result.score)');
    expect(hasil).toContain('dari 100');
    expect(hasil).toContain('formatCorrectCount(result.correct_count, result.total_questions)');
    expect(hasil).toContain('attemptStatusLabel(result.status)');
  });

  test('ScoreRing, SubtestScoreBars, dan AttemptScoreChart aksesibel dan berbasis SVG/token', () => {
    expect(ring).toContain('role="img"');
    expect(ring).toContain('aria-label={ariaLabel}');
    expect(ring).toContain('ringGeometry(score');
    expect(ring).toContain('stroke-dashoffset={geometry.dashOffset}');
    expect(ring).toContain('belum ada skor');
    expect(ring).not.toContain('{@html');

    expect(bars).toContain('scorePercent(item.average_score, maxScore)');
    expect(bars).toContain('scoreTicks(maxScore)');
    expect(bars).toContain('showWeight');
    expect(bars).toContain('style={`width: ${pct}%`}');
    expect(bars).toContain('bg-border');
    expect(bars).toContain('bg-primary');
    expect(bars).not.toContain('{@html');

    expect(chart).toContain('role="img"');
    expect(chart).toContain('aria-label={summary}');
    expect(chart).toContain('style={`height: ${point.percent}%`}');
    expect(chart).toContain('formatScore(point.score)');
    expect(chart).not.toContain('{@html');
  });

  test('file UI user yang diubah bebas em dash dan {@html}', () => {
    const files = [
      dashboard,
      hasil,
      ring,
      bars,
      chart,
      read('src/lib/user/components/UserShell.svelte'),
      read('src/lib/user/score-visuals.ts'),
      read('src/lib/user/nav-collapse.ts')
    ];
    for (const content of files) {
      expect(content).not.toContain('\u2014');
      expect(content).not.toContain('{@html');
    }
  });
});
