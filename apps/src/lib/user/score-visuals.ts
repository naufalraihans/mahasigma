import type { AttemptSummary } from '#lib/api/types.ts';

export const SCORE_MAX = 100;

function round2(value: number): number {
  return Math.round(value * 100) / 100;
}

/** Batasi skor ke rentang 0..maxScore; null/NaN/tak hingga menjadi 0. */
export function clampScore(value: number | null | undefined, maxScore: number = SCORE_MAX): number {
  if (
    value === null ||
    value === undefined ||
    !Number.isFinite(value) ||
    !Number.isFinite(maxScore) ||
    maxScore <= 0
  ) {
    return 0;
  }
  return Math.min(maxScore, Math.max(0, value));
}

/** Persentase 0..100 terhadap maxScore; null/NaN menjadi 0. */
export function scorePercent(
  value: number | null | undefined,
  maxScore: number = SCORE_MAX
): number {
  if (
    value === null ||
    value === undefined ||
    !Number.isFinite(value) ||
    !Number.isFinite(maxScore) ||
    maxScore <= 0
  ) {
    return 0;
  }
  return Math.min(100, Math.max(0, (value / maxScore) * 100));
}

export type RingGeometry = {
  radius: number;
  circumference: number;
  dashOffset: number;
  percent: number;
};

/** Geometri donut gauge SVG: radius, keliling, dan dash offset sesuai persentase skor. */
export function ringGeometry(
  value: number | null | undefined,
  options: { size?: number; strokeWidth?: number; maxScore?: number } = {}
): RingGeometry {
  const size = Math.max(1, options.size ?? 120);
  const strokeWidth = Math.max(0, Math.min(options.strokeWidth ?? 10, size / 2));
  const maxScore = options.maxScore ?? SCORE_MAX;
  const radius = Math.max(0, (size - strokeWidth) / 2);
  const circumference = 2 * Math.PI * radius;
  const percent = scorePercent(value, maxScore);
  const dashOffset = circumference * (1 - percent / 100);
  return {
    radius: round2(radius),
    circumference: round2(circumference),
    dashOffset: round2(dashOffset),
    percent: round2(percent)
  };
}

/** Tiga penanda skala (0, tengah, maksimum) untuk sumbu grafik skor. */
export function scoreTicks(maxScore: number = SCORE_MAX): [number, number, number] {
  const safeMax = Number.isFinite(maxScore) && maxScore > 0 ? maxScore : SCORE_MAX;
  return [0, safeMax / 2, safeMax];
}

export type AttemptScorePoint = {
  id: number;
  label: string;
  shortLabel: string;
  score: number;
  percent: number;
  dateLabel: string;
};

function attemptTimestamp(attempt: Pick<AttemptSummary, 'submitted_at' | 'started_at'>): number {
  for (const raw of [attempt.submitted_at, attempt.started_at]) {
    if (!raw) continue;
    const parsed = Date.parse(raw);
    if (Number.isFinite(parsed)) return parsed;
  }
  return 0;
}

function attemptDateValue(
  attempt: Pick<AttemptSummary, 'submitted_at' | 'started_at'>
): string | null {
  for (const raw of [attempt.submitted_at, attempt.started_at]) {
    if (raw && Number.isFinite(Date.parse(raw))) return raw;
  }
  return null;
}

/** Label pendek tryout untuk sumbu grafik; dipotong di spasi bila memungkinkan. */
export function shortTryoutLabel(title: string | null | undefined, maxLength = 16): string {
  const clean = (title ?? '').replace(/\s+/g, ' ').trim();
  if (!clean) return 'Tryout';
  if (clean.length <= maxLength) return clean;
  const cut = clean.slice(0, Math.max(1, maxLength - 1));
  const lastSpace = cut.lastIndexOf(' ');
  const base = lastSpace >= Math.floor(maxLength / 2) ? cut.slice(0, lastSpace) : cut;
  return `${base.trimEnd()}…`;
}

const SHORT_DATE_FORMATTER = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'short',
  timeZone: 'Asia/Jakarta'
});

/** Tanggal singkat WIB untuk label grafik, mis. "25 Des". */
export function formatShortDateWIB(
  value: string | null | undefined,
  fallback: string = '-'
): string {
  if (!value) return fallback;
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return fallback;
  try {
    return SHORT_DATE_FORMATTER.format(date).replace(/\./g, '');
  } catch {
    return fallback;
  }
}

/**
 * Attempt final berskor (bukan in_progress, skor angka) untuk grafik tren.
 * Urut lama ke baru (kiri ke kanan); hanya ambil maksimal 5 attempt terbaru.
 */
export function scoredAttempts(
  attempts: readonly AttemptSummary[] | null | undefined,
  maxScore: number = SCORE_MAX
): AttemptScorePoint[] {
  const eligible = (attempts ?? [])
    .filter(
      (attempt) =>
        Boolean(attempt) &&
        attempt.status !== 'in_progress' &&
        typeof attempt.score === 'number' &&
        Number.isFinite(attempt.score)
    )
    .map((attempt, index) => ({ attempt, index, time: attemptTimestamp(attempt) }))
    .sort(
      (left, right) =>
        left.time - right.time || left.attempt.id - right.attempt.id || left.index - right.index
    );

  return eligible.slice(-5).map(({ attempt }) => ({
    id: attempt.id,
    label: attempt.tryout_title,
    shortLabel: shortTryoutLabel(attempt.tryout_title),
    score: attempt.score as number,
    percent: round2(scorePercent(attempt.score, maxScore)),
    dateLabel: formatShortDateWIB(attemptDateValue(attempt))
  }));
}
