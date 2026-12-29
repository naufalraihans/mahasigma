import type { QuestionType } from '#lib/api/types.ts';

/** Batas kontrak `AnswerUpdateRequest` (OpenAPI): maks 10 item, tiap item <= 200 karakter. */
export const MAX_ANSWER_ITEMS = 10;
export const MAX_ANSWER_LENGTH = 200;

/**
 * Normalisasi jawaban ke bentuk kanonik API (selalu array string):
 * - single_choice: ["A"]
 * - multi_choice: ["A", "C"] (unik, terurut stabil; [] sah untuk mengosongkan)
 * - true_false: ["true"] | ["false"]
 * - short_text: ["jakarta"] (trim, maks 200 karakter; teks kosong -> [""])
 */
export function normalizeAnswer(
  type: QuestionType,
  raw: readonly string[] | null | undefined
): string[] {
  const values = Array.isArray(raw) ? raw : [];
  switch (type) {
    case 'single_choice': {
      const first = values.find((value) => typeof value === 'string' && value !== '');
      return first ? [first] : [];
    }
    case 'multi_choice': {
      const unique = new Set<string>();
      for (const value of values) {
        if (typeof value === 'string' && value !== '') unique.add(value);
      }
      return [...unique].sort().slice(0, MAX_ANSWER_ITEMS);
    }
    case 'true_false': {
      const first = values.find((value) => value === 'true' || value === 'false');
      return first ? [first] : [];
    }
    case 'short_text': {
      const text = typeof values[0] === 'string' ? values[0] : '';
      return [text.trim().slice(0, MAX_ANSWER_LENGTH)];
    }
    default:
      return [];
  }
}

/** Satu pintu konversi nilai UI ke payload PATCH jawaban. */
export function toAnswerPayload(
  type: QuestionType,
  raw: readonly string[] | null | undefined
): string[] {
  return normalizeAnswer(type, raw);
}

/** Jawaban dianggap kosong bila tidak ada pilihan / teks kosong setelah trim. */
export function isBlankAnswer(
  type: QuestionType,
  answer: readonly string[] | null | undefined
): boolean {
  const normalized = normalizeAnswer(type, answer);
  if (type === 'short_text') return normalized[0] === '';
  return normalized.length === 0;
}

export function isAnswered(
  type: QuestionType,
  answer: readonly string[] | null | undefined
): boolean {
  return !isBlankAnswer(type, answer);
}

/** Bandingkan dua jawaban setelah normalisasi (urutan multi_choice tidak berpengaruh). */
export function answersEqual(
  type: QuestionType,
  left: readonly string[] | null | undefined,
  right: readonly string[] | null | undefined
): boolean {
  const a = normalizeAnswer(type, left);
  const b = normalizeAnswer(type, right);
  if (a.length !== b.length) return false;
  return a.every((value, index) => value === b[index]);
}

/**
 * Hanya multi_choice (`[]`) dan short_text (`[""]`) yang boleh mengirim jawaban kosong
 * untuk menghapus jawaban lama; single_choice/true_false tidak punya aksi kosong.
 */
export function canSendBlankAnswer(type: QuestionType): boolean {
  return type === 'multi_choice' || type === 'short_text';
}

/** Hitung jumlah soal yang belum terjawab dari state jawaban UI. */
export function countUnanswered(
  questions: readonly { id: number; type: QuestionType }[],
  answers: Readonly<Record<number, readonly string[] | undefined>>
): number {
  let count = 0;
  for (const question of questions) {
    if (isBlankAnswer(question.type, answers[question.id] ?? null)) count += 1;
  }
  return count;
}
