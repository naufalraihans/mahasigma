import { describe, expect, test } from 'bun:test';
import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import type { ReviewItem } from '#lib/api/types.ts';
import {
  groupReviewItems,
  reviewQuestionHref,
  selectReviewQuestion
} from '#lib/user/review-page.ts';

const source = (path: string) => readFileSync(resolve('src', path), 'utf8');
function makeReviewItem(question_id: number, subtest: ReviewItem['subtest']): ReviewItem {
  return {
    question_id,
    subtest,
    type: 'single_choice',
    stem: `<p>Soal sintetis ${question_id}</p>`,
    options: [],
    user_answer: ['A'],
    correct_answer: ['A'],
    is_correct: true,
    explanation: `<p>Materi sintetis ${question_id}</p>`,
    score: 1
  };
}
const penalaran = 'Penalaran Logis';
const verbal = 'Verbal';
const items = [
  makeReviewItem(101, penalaran),
  makeReviewItem(102, penalaran),
  makeReviewItem(201, verbal)
];
const review = { attempt_id: 907, items };

// Lampiran kontrak yang dibaca: handler menolak review in_progress dan repo membatasi userID.
test('kontrak backend review final & kepemilikan sudah ditegakkan tanpa ubahan', () => {
  const backendRoot = resolve(import.meta.dir, '../../backend');
  const handler = readFileSync(resolve(backendRoot, 'internal/handler/attempt.go'), 'utf8');
  const repository = readFileSync(resolve(backendRoot, 'internal/repository/attempt.go'), 'utf8');
  expect(handler).toContain('item.Status == "in_progress"');
  expect(handler).toContain('ATTEMPT_BELUM_SELESAI');
  expect(repository).toContain('GetAttempt(ctx context.Context, userID, attemptID int64');
  expect(repository).toContain('loadAttemptForUpdate(ctx, tx, attemptID, userID)');
});

describe('route fokus struktural, bukan CSS hide', () => {
  test('list, hasil, dashboard dan profil tetap di shell lama; tiga route pindah', () => {
    expect(existsSync(resolve('src/routes/(user)/tryout/[slug]/hasil/+page.svelte'))).toBeTrue();
    expect(existsSync(resolve('src/routes/(user)/tryout/+page.svelte'))).toBeTrue();
    expect(existsSync(resolve('src/routes/(user)/dashboard/+page.svelte'))).toBeTrue();
    expect(existsSync(resolve('src/routes/(user)/profil/+page.svelte'))).toBeTrue();
    expect(existsSync(resolve('src/routes/(user)/tryout/[slug]/+page.svelte'))).toBeFalse();
    expect(existsSync(resolve('src/routes/(user)/tryout/[slug]/kerjakan/+page.svelte'))).toBeFalse();
    expect(existsSync(resolve('src/routes/(user)/tryout/[slug]/pembahasan/+page.svelte'))).toBeFalse();
    expect(source('routes/(user)/+layout.svelte')).toContain('UserShell');
    expect(source('routes/(tryout)/+layout.svelte')).not.toContain('UserShell');
    expect(source('routes/(tryout)/+layout.svelte')).toContain('id="konten-tryout"');
    expect(source('routes/(tryout)/+layout.svelte')).toContain('tryoutDetailHref(slug)');
    expect(source('routes/(tryout)/tryout/[slug]/kerjakan/+page.svelte')).toContain('KerjakanEngine');
  });

  test('instruksi dihapus tanpa mengganti engine/jawaban/timer', () => {
    const detail = source('routes/(tryout)/tryout/[slug]/+page.svelte');
    expect(detail).not.toContain('<h2>Sebelum mulai</h2>');
    expect(detail).not.toContain('Aturan pengerjaan');
    expect(detail).toContain('startAttempt(slug)');
    expect(detail).toContain('PembahasanGate');
    expect(detail).toContain('<PembahasanGate {slug} {attempts} />');
    expect(source('lib/user/components/KerjakanEngine.svelte')).toContain('ExamTimer');
  });
});

describe('gate pembahasan berdasarkan riwayat final', () => {
  test('menggunakan pemilih final eksisting, bukan panjang array/id hardcode', () => {
    const gate = source('lib/user/components/PembahasanGate.svelte');
    expect(gate).toContain('pickLatestFinalAttempt((attempts ?? []).filter((attempt) => attempt.tryout_slug === slug))');
    expect(gate).toContain('tryoutReviewHref(slug, eligible.id)');
    expect(gate).toContain('aria-disabled="true"');
    expect(gate).toContain('Pembahasan masih terkunci');
    expect(gate).not.toMatch(/attempt(?:=|=\\?\"\?)(?:3|4)\b/);
    expect(gate).not.toContain('startAttempt');
    expect(gate).not.toContain('disabled={!attempts');
  });
});

describe('pemilihan item review', () => {
  test('grup mengikuti metadata subtes dan urutan item dari respons nyata', () => {
    const groups = groupReviewItems(items);
    expect(groups.map((group) => [group.id, group.name, group.items.length])).toEqual([
      ['Penalaran Logis', 'Penalaran Logis', 2],
      ['Verbal', 'Verbal', 1]
    ]);
    const selected = selectReviewQuestion(review, '907', 'Verbal', '1');
    expect(selected.state).toBe('ready');
    expect(selected.state === 'ready' && [selected.item.question_id, selected.number, selected.globalIndex]).toEqual([201, 1, 2]);
  });

  test('soal pertama bukan zero-index, dan jumlah mengikuti subtes', () => {
    for (const value of [null, '0', '-8', 'satu', '1.5', '9007199254740992']) {
      const selected = selectReviewQuestion(review, '907', 'Penalaran Logis', value);
      expect(selected.state).toBe('ready');
      expect(selected.state === 'ready' && [selected.item.question_id, selected.number, selected.globalIndex]).toEqual([101, 1, 0]);
    }
    const beyond = selectReviewQuestion(review, '907', 'Penalaran Logis', '999');
    expect(beyond.state === 'ready' && [beyond.number, beyond.item.question_id, beyond.repaired]).toEqual([2, 102, true]);
  });

  test('subtes tidak dikenal kembali ke subtes awal; subtes lain reset soal 1', () => {
    const invalid = selectReviewQuestion(review, '907', 'tidak-ada', '2');
    expect(invalid.state === 'ready' && [invalid.group.id, invalid.number, invalid.repaired]).toEqual(['Penalaran Logis', 2, true]);
    const fresh = selectReviewQuestion(review, '907', 'Verbal', '999');
    expect(fresh.state === 'ready' && [fresh.group.id, fresh.number, fresh.item.question_id]).toEqual(['Verbal', 1, 201]);
  });

  test('attempt invalid/milik slug lain tidak diganti dengan candidat palsu', () => {
    for (const id of ['0', 'abc', '1.5', '-1', '906', Number.MAX_SAFE_INTEGER + '0']) {
      expect(selectReviewQuestion(review, id, 'Penalaran Logis', '1').state).toBe('invalid_attempt');
    }
    expect(selectReviewQuestion(review, null, 'Penalaran Logis', '1').state).toBe('ready');
    expect(selectReviewQuestion({ attempt_id: 907, items: [] }, '907', 'Penalaran Logis', '1').state).toBe('empty');
  });

  test('deep-link URL mempertahankan attempt, subtes dan soal dengan encoding aman', () => {
    expect(reviewQuestionHref('slug/dinamis', 907, 'Verbal', 2)).toBe('/tryout/slug%2Fdinamis/pembahasan?attempt=907&subtest=Verbal&soal=2');
  });

  test('review page hanya satu kartu aktif dan tidak memiliki editor/save client', () => {
    const page = source('routes/(tryout)/tryout/[slug]/pembahasan/+page.svelte');
    expect((page.match(/<ReviewQuestionCard/g) ?? []).length).toBe(1);
    expect(page).toContain('item={selection.item}');
    expect(page).toContain('selection.number - 1');
    expect(page).not.toContain('each review.items as item');
    expect(page).toContain('data.selectedQuestion');
    expect(page).toContain('data.selectedNumber');
    expect(page).not.toContain('shallow: true');
    const loader = source('routes/(tryout)/tryout/[slug]/pembahasan/+page.ts');
    expect(loader).toContain('await loadPembahasanData(params.slug, url)');
    expect(loader).toContain('selection.repaired');
    expect(page).toContain("attemptProblemCopy(data.problem, 'review'");
    const card = source('lib/user/components/ReviewQuestionCard.svelte');
    expect(card).not.toMatch(/<input|<textarea|<select|saveAnswer|startAttempt|patch\(/);
    expect(card).toContain('{item.subtest}');
  });
});
