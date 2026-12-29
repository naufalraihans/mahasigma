import type { AttemptReview, ReviewItem } from '#lib/api/types.ts';

/** API review memberi nama subtes (bukan id/item_subtest_id). Nilai ini dipakai apa adanya. */
export type ReviewGroup = {
  id: string;
  name: string;
  items: ReviewItem[];
};

export type ReviewSelection = {
  state: 'ready';
  groups: ReviewGroup[];
  group: ReviewGroup;
  item: ReviewItem;
  /** Nomor soal satu-based dalam urutan snapshot subtes. */
  number: number;
  /** Posisi keseluruhan untuk konteks, bukan identitas attempt. */
  globalIndex: number;
  repaired: boolean;
} | {
  state: 'empty' | 'invalid_attempt';
};

function positiveInteger(value: string | null): number | null {
  if (!value || !/^[1-9]\d*$/.test(value)) return null;
  const parsed = Number(value);
  return Number.isSafeInteger(parsed) ? parsed : null;
}

export function groupReviewItems(items: ReviewItem[]): ReviewGroup[] {
  const groups: ReviewGroup[] = [];
  // Snapshot server berurutan. Item berbeda subtes tidak dicampur, juga saat
  // ada nama subtes berulang pada rentang yang berbeda.
  for (const item of items) {
    const name = item.subtest;
    let group = groups.at(-1);
    if (!group || group.name !== name) {
      group = { id: name, name, items: [] };
      groups.push(group);
    }
    group.items.push(item);
  }
  return groups;
}

export function reviewQuestionHref(
  slug: string,
  attemptId: number,
  subtestId: string,
  number: number
): string {
  const params = new URLSearchParams({ attempt: String(attemptId) });
  params.set('subtest', String(subtestId));
  params.set('soal', String(number));
  return `/tryout/${encodeURIComponent(slug)}/pembahasan?${params.toString()}`;
}

/**
 * ID attempt tidak pernah dijepit atau diganti. `null` berarti loader sudah
 * memilih final terbaru saat query attempt kosong. Nomor soal/subtes dijepit
 * ke snapshot aktual, tanpa asumsi jumlah tetap atau id database.
 */
export function selectReviewQuestion(
  review: Pick<AttemptReview, 'attempt_id' | 'items'>,
  requestedAttempt: string | null,
  requestedSubtest: string | null,
  requestedNumber: string | null
): ReviewSelection {
  const attempt = requestedAttempt === null ? review.attempt_id : positiveInteger(requestedAttempt);
  if (attempt === null || attempt !== review.attempt_id) return { state: 'invalid_attempt' };
  const groups = groupReviewItems(review.items).filter(group => group.items.length > 0);
  if (groups.length === 0) return { state: 'empty' };
  const group = groups.find(({ id }) => id === requestedSubtest) ?? groups[0]!;
  const requested = positiveInteger(requestedNumber) ?? 1;
  const number = Math.max(1, Math.min(requested, group.items.length));
  const item = group.items[number - 1];
  if (!item) return { state: 'empty' };
  return {
    state: 'ready',
    groups,
    group,
    item,
    number,
    globalIndex: review.items.indexOf(item),
    repaired: requested !== number || group.id !== requestedSubtest
  };
}
