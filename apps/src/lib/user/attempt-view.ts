import { ApiError } from '#lib/api/errors.ts';
import type {
  AttemptStatus,
  AttemptSummary,
  QuestionType,
  ReviewItem,
  ReviewOption
} from '#lib/api/types.ts';
import { formatScore } from '#lib/shared/format/number.ts';

/** Status attempt yang sudah final dan boleh dibuka hasil/pembahasannya. */
export const FINAL_ATTEMPT_STATUSES: readonly AttemptStatus[] = ['submitted', 'expired'];

export function isFinalAttemptStatus(status: string | null | undefined): boolean {
  return status === 'submitted' || status === 'expired';
}

export function canViewAttemptReview(status: string | null | undefined): boolean {
  return isFinalAttemptStatus(status);
}

/**
 * ID attempt dari query `?attempt=` harus bilangan bulat positif tanpa leading zero
 * dan masih aman direpresentasikan sebagai number JavaScript.
 */
export function parseAttemptId(raw: string | null | undefined): number | null {
  if (typeof raw !== 'string') return null;
  const trimmed = raw.trim();
  if (!/^[1-9]\d*$/.test(trimmed)) return null;
  const id = Number(trimmed);
  return Number.isSafeInteger(id) ? id : null;
}

export type AttemptQuery =
  | { kind: 'missing' }
  | { kind: 'invalid'; raw: string }
  | { kind: 'valid'; id: number };

/** Bedakan query `attempt` yang tidak ada, tidak valid, dan valid (termasuk duplikat aneh). */
export function parseAttemptQuery(
  searchParams: Pick<URLSearchParams, 'has' | 'getAll'>
): AttemptQuery {
  if (!searchParams.has('attempt')) return { kind: 'missing' };
  const values = searchParams.getAll('attempt');
  if (values.length !== 1) return { kind: 'invalid', raw: values.join('&attempt=') };
  const raw = values[0] ?? '';
  const id = parseAttemptId(raw);
  return id === null ? { kind: 'invalid', raw } : { kind: 'valid', id };
}

function attemptTimestamp(value: string | null | undefined): number {
  if (!value) return 0;
  const timestamp = Date.parse(value);
  return Number.isFinite(timestamp) ? timestamp : 0;
}

function latestTimestamp(attempt: AttemptSummary): number {
  const submitted = attemptTimestamp(attempt.submitted_at);
  return submitted > 0 ? submitted : attemptTimestamp(attempt.started_at);
}

/**
 * Pilih attempt final terbaru dari gabungan riwayat `submitted` + `expired`.
 * Attempt `in_progress` diabaikan; waktu selesai jadi urutan utama, lalu id terbesar.
 */
export function pickLatestFinalAttempt(
  attempts: readonly AttemptSummary[]
): AttemptSummary | null {
  let latest: AttemptSummary | null = null;
  for (const item of attempts) {
    if (!isFinalAttemptStatus(item.status)) continue;
    if (!latest) {
      latest = item;
      continue;
    }
    const currentTime = latestTimestamp(item);
    const latestTime = latestTimestamp(latest);
    if (currentTime > latestTime || (currentTime === latestTime && item.id > latest.id)) {
      latest = item;
    }
  }
  return latest;
}

export type ScoreBreakdownRow = {
  subtest: string;
  score: number;
  correct: number;
  total: number;
  weight: number;
};

export type ScoreBreakdownSummary = {
  rows: ScoreBreakdownRow[];
  total: number | null;
};

function isFiniteNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value);
}

/**
 * Narrowing manual `AttemptResult.score_breakdown` (object `additionalProperties: true`).
 * `_total` berupa angka; subtest berupa `{score, correct, total, weight}`. Entri yang
 * bentuknya tidak valid diabaikan supaya halaman tidak crash dan tetap bisa menampilkan
 * skor total saja.
 */
export function readScoreBreakdown(raw: unknown): ScoreBreakdownSummary {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
    return { rows: [], total: null };
  }
  const record = raw as Record<string, unknown>;
  const total = isFiniteNumber(record._total) ? record._total : null;
  const rows: ScoreBreakdownRow[] = [];
  for (const [subtest, value] of Object.entries(record)) {
    if (subtest === '_total') continue;
    if (!value || typeof value !== 'object' || Array.isArray(value)) continue;
    const cell = value as Record<string, unknown>;
    if (
      !isFiniteNumber(cell.score) ||
      !isFiniteNumber(cell.correct) ||
      !isFiniteNumber(cell.total) ||
      !isFiniteNumber(cell.weight)
    ) {
      continue;
    }
    rows.push({
      subtest,
      score: cell.score,
      correct: cell.correct,
      total: cell.total,
      weight: cell.weight
    });
  }
  rows.sort((left, right) => left.subtest.localeCompare(right.subtest, 'id'));
  return { rows, total };
}

/** Format skor hasil; nilai tidak tersedia memakai tanda strip, bukan NaN. */
export function formatResultScore(value: number | null | undefined): string {
  return formatScore(value, '-');
}

export function formatCorrectCount(
  correct: number | null | undefined,
  total: number | null | undefined
): string {
  if (
    typeof correct !== 'number' ||
    !Number.isFinite(correct) ||
    typeof total !== 'number' ||
    !Number.isFinite(total)
  ) {
    return 'Jumlah jawaban benar belum tersedia';
  }
  return `Benar ${Math.max(0, Math.round(correct))} dari ${Math.max(0, Math.round(total))} soal`;
}

export type ReviewOutcome = 'correct' | 'wrong' | 'empty';

export const REVIEW_OUTCOME_LABELS: Record<ReviewOutcome, string> = {
  correct: 'Benar',
  wrong: 'Salah',
  empty: 'Kosong'
};

export const REVIEW_OUTCOME_GLYPHS: Record<ReviewOutcome, string> = {
  correct: '✓',
  wrong: '✕',
  empty: '–'
};

export function isAnswerEmpty(answer: readonly string[] | null | undefined): boolean {
  if (!Array.isArray(answer) || answer.length === 0) return true;
  return answer.every((value) => typeof value !== 'string' || value.trim() === '');
}

/** Status per soal: benar, salah (ada jawaban tapi tidak tepat), atau kosong. */
export function reviewItemOutcome(
  item: Pick<ReviewItem, 'is_correct' | 'user_answer'>
): ReviewOutcome {
  if (item.is_correct) return 'correct';
  return isAnswerEmpty(item.user_answer) ? 'empty' : 'wrong';
}

export function reviewOutcomeLabel(outcome: ReviewOutcome): string {
  return REVIEW_OUTCOME_LABELS[outcome] ?? 'Kosong';
}

export type ReviewSummary = {
  total: number;
  correct: number;
  wrong: number;
  empty: number;
};

export function summarizeReviewItems(
  items: readonly Pick<ReviewItem, 'is_correct' | 'user_answer'>[]
): ReviewSummary {
  const summary: ReviewSummary = { total: items.length, correct: 0, wrong: 0, empty: 0 };
  for (const item of items) {
    summary[reviewItemOutcome(item)] += 1;
  }
  return summary;
}

/** Format jawaban review untuk dibaca manusia; nilai kosong menjadi "Kosong". */
export function formatReviewAnswer(
  type: QuestionType,
  values: readonly string[] | null | undefined
): string {
  if (isAnswerEmpty(values)) return 'Kosong';
  const cleaned = (values ?? [])
    .filter((value): value is string => typeof value === 'string')
    .map((value) => value.trim())
    .filter((value) => value.length > 0);
  if (cleaned.length === 0) return 'Kosong';
  if (type === 'true_false') {
    return cleaned
      .map((value) => {
        const lower = value.toLowerCase();
        if (lower === 'true') return 'Benar';
        if (lower === 'false') return 'Salah';
        return value;
      })
      .join(', ');
  }
  return cleaned.join(', ');
}

export type ReviewOptionMark = {
  option: ReviewOption;
  isCorrect: boolean;
  isChosen: boolean;
};

export function annotateReviewOptions(
  item: Pick<ReviewItem, 'options' | 'user_answer'>
): ReviewOptionMark[] {
  const options = Array.isArray(item.options) ? item.options : [];
  const chosen = new Set(item.user_answer ?? []);
  return options.map((option) => ({
    option,
    isCorrect: Boolean(option.is_correct),
    isChosen: chosen.has(option.label)
  }));
}

export type BooleanReviewChoice = {
  value: 'true' | 'false';
  label: string;
  isCorrect: boolean;
  isChosen: boolean;
};

export function booleanReviewChoices(
  item: Pick<ReviewItem, 'correct_answer' | 'user_answer'>
): BooleanReviewChoice[] {
  const normalize = (values: readonly string[] | null | undefined) =>
    new Set(
      (values ?? [])
        .filter((value): value is string => typeof value === 'string')
        .map((value) => value.trim().toLowerCase())
    );
  const correct = normalize(item.correct_answer);
  const chosen = normalize(item.user_answer);
  return [
    { value: 'true', label: 'Benar', isCorrect: correct.has('true'), isChosen: chosen.has('true') },
    { value: 'false', label: 'Salah', isCorrect: correct.has('false'), isChosen: chosen.has('false') }
  ];
}

export type AttemptViewProblem =
  | 'invalid'
  | 'empty'
  | 'not_finished'
  | 'forbidden'
  | 'not_found'
  | 'unauthorized'
  | 'network'
  | 'server'
  | 'unknown';

export type AttemptViewErrorInfo = {
  kind: Exclude<AttemptViewProblem, 'invalid' | 'empty'>;
  status: number | null;
  code: string;
  message: string;
  action: 'work' | 'detail' | 'login' | 'retry' | 'none';
};

/**
 * Pemetaan error endpoint result/review:
 * 409 ATTEMPT_BELUM_SELESAI -> tawarkan kembali ke halaman kerjakan;
 * 403/404 -> pesan jelas + kembali ke detail; 401 -> login; jaringan/5xx -> coba lagi.
 */
export function classifyAttemptViewError(
  error: unknown,
  fallback = 'Terjadi kesalahan saat memuat data attempt. Coba lagi ya.'
): AttemptViewErrorInfo {
  if (!(error instanceof ApiError)) {
    return { kind: 'unknown', status: null, code: '', message: fallback, action: 'none' };
  }
  const message = error.message.trim() || fallback;
  const base = { status: error.status, code: error.code, message };

  if (error.status === 401) return { ...base, kind: 'unauthorized', action: 'login' };
  if (error.status === 0) return { ...base, kind: 'network', action: 'retry' };
  if (error.status === 403) return { ...base, kind: 'forbidden', action: 'detail' };
  if (error.status === 404) return { ...base, kind: 'not_found', action: 'detail' };
  if (error.status === 409) return { ...base, kind: 'not_finished', action: 'work' };
  if (error.status >= 500) return { ...base, kind: 'server', action: 'retry' };
  return { ...base, kind: 'unknown', action: 'none' };
}

export type AttemptViewMode = 'result' | 'review';

export type AttemptProblemCopy = {
  title: string;
  description: string;
};

/** Judul & deskripsi state non-siap untuk halaman hasil/pembahasan. */
export function attemptProblemCopy(
  problem: AttemptViewProblem,
  mode: AttemptViewMode,
  detail?: string
): AttemptProblemCopy {
  const isResult = mode === 'result';
  switch (problem) {
    case 'invalid':
      return {
        title: isResult ? 'Tautan hasil tidak valid' : 'Tautan pembahasan tidak valid',
        description:
          'Parameter attempt pada tautan ini tidak valid. Gunakan tombol di bawah untuk membuka data terbaru.'
      };
    case 'empty':
      return {
        title: isResult ? 'Belum ada hasil tryout' : 'Belum ada pembahasan',
        description: isResult
          ? 'Kamu belum menyelesaikan attempt untuk tryout ini. Selesaikan tryout terlebih dahulu untuk melihat skor dan pembahasan.'
          : 'Kamu belum menyelesaikan attempt untuk tryout ini. Selesaikan tryout terlebih dahulu untuk membuka pembahasan soal.'
      };
    case 'not_finished':
      return {
        title: isResult ? 'Hasil belum tersedia' : 'Pembahasan belum tersedia',
        description: isResult
          ? 'Attempt ini belum selesai. Selesaikan dulu tryout-nya agar skor dan pembahasan bisa dibuka.'
          : 'Attempt ini belum selesai. Lanjutkan pengerjaan dan kumpulkan jawabanmu untuk membuka pembahasan.'
      };
    case 'forbidden':
      return {
        title: isResult ? 'Hasil tidak bisa dibuka' : 'Pembahasan tidak bisa dibuka',
        description: detail?.trim() || 'Kamu tidak punya akses ke attempt ini.'
      };
    case 'not_found':
      return {
        title: 'Attempt tidak ditemukan',
        description: detail?.trim() || 'Attempt yang kamu cari tidak ditemukan atau bukan milik akun ini.'
      };
    case 'unauthorized':
      return {
        title: 'Sesi kamu berakhir',
        description: 'Silakan masuk lagi untuk membuka halaman ini.'
      };
    case 'network':
      return {
        title: 'Koneksi bermasalah',
        description:
          'Data tidak bisa dimuat karena koneksi ke server terputus. Periksa jaringanmu lalu muat ulang halaman ini.'
      };
    case 'server':
      return {
        title: 'Server sedang bermasalah',
        description: 'Data belum bisa dimuat saat ini. Coba muat ulang beberapa saat lagi.'
      };
    default:
      return {
        title: isResult ? 'Gagal memuat hasil' : 'Gagal memuat pembahasan',
        description: detail?.trim() || 'Terjadi kesalahan saat memuat data. Coba muat ulang halaman ini.'
      };
  }
}
