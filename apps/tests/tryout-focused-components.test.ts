import { expect, test } from 'bun:test';
import { render } from 'svelte/server';
import { loadSSR } from './svelte-ssr-test-loader.ts';
import type { AttemptSummary, ReviewItem } from '#lib/api/types.ts';

const appUrl = (name: string) => new URL(`../src/lib/${name}`, import.meta.url).href;
const stub = (code: string) => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`;
const richTextStub = stub(`export default (renderer, { html = '', label = '' }) => renderer.push('<section role="region" aria-label="' + label + '">' + html + '</section>');`);
const [ReviewQuestionCard, ReviewNavigator, PembahasanGate] = await Promise.all([
  loadSSR('src/lib/user/components/ReviewQuestionCard.svelte', {
    '#lib/question/EdraQuestionContent.svelte': richTextStub,
    '#lib/user/attempt-view.ts': appUrl('user/attempt-view.ts'),
    '#lib/user/tryout.ts': appUrl('user/tryout.ts')
  }),
  loadSSR('src/lib/user/components/ReviewNavigator.svelte', {
    'lucide-svelte/icons/check': stub('export default () => {};'),
    'lucide-svelte/icons/circle': stub('export default () => {};'),
    '#lib/user/attempt-view.ts': appUrl('user/attempt-view.ts')
  }),
  loadSSR('src/lib/user/components/PembahasanGate.svelte', {
    'lucide-svelte/icons/book-open': stub('export default () => {};'),
    'lucide-svelte/icons/lock-keyhole': stub('export default () => {};'),
    '#lib/user/attempt-view.ts': appUrl('user/attempt-view.ts'),
    '#lib/user/tryout.ts': appUrl('user/tryout.ts')
  })
]);

const item = (question_id: number, subtest: string, user_answer: string[], correct_answer: string[]): ReviewItem => ({
  question_id, subtest, type: 'single_choice', stem: `<p>Soal sintetis ${question_id}</p>`,
  user_answer, correct_answer, is_correct: user_answer.length > 0 && user_answer.join() === correct_answer.join(),
  explanation: `<p>Penjelasan sintetis untuk ${question_id}</p>`, score: user_answer.join() === correct_answer.join() ? 1 : 0,
  options: [
    { id: question_id * 10 + 1, label: 'A', content: '<p>Opsi pertama</p>', is_correct: correct_answer.includes('A') },
    { id: question_id * 10 + 2, label: 'B', content: '<p>Opsi kedua</p>', is_correct: correct_answer.includes('B') }
  ]
});
const attempt = (id: number, status: AttemptSummary['status'], submitted_at: string | null = null): AttemptSummary => ({
  id, tryout_id: 12, tryout_slug: 'latihan-fokus', tryout_title: 'Latihan fokus sintetis',
  status, score: status === 'submitted' ? 50 : null, correct_count: status === 'submitted' ? 1 : 0, total_questions: 2,
  started_at: '2026-12-20T00:00:00Z', submitted_at
});

test('SSR kartu satu soal merender status/kunci aktual dan hanya penjelasan item itu', () => {
  const one = item(101, 'Penalaran Dasar', ['A'], ['B']);
  const two = item(102, 'Penalaran Dasar', ['B'], ['B']);
  const { body } = render(ReviewQuestionCard, { props: { item: one, number: 1 } });
  expect(body.match(/<article\b/g)).toHaveLength(1);
  expect(body).toContain('Soal sintetis 101');
  expect(body).toContain('Penjelasan sintetis untuk 101');
  expect(body).not.toContain(two.stem);
  expect(body).not.toContain(two.explanation ?? '');
  expect(body).toContain('Kunci jawaban');
  expect(body).toContain('Jawabanmu');
  expect(body).toContain('Salah');
  expect(body).toContain('tabindex="-1"');
  expect(body).not.toContain('<textarea');
  expect(body).not.toContain('saveAnswer');
});

test('SSR review kosong terbaca dan navigator memakai index zero-based untuk soal 1', () => {
  const empty = item(201, 'Verbal', [], ['B']);
  const body = render(ReviewQuestionCard, { props: { item: empty, number: 1 } }).body;
  expect(body).toContain('Kosong');
  expect(body).toContain('Kunci jawaban');
  const navigator = render(ReviewNavigator, {
    props: { items: [item(1, 'Verbal', [], ['B']), item(2, 'Verbal', ['B'], ['B'])], currentIndex: 0, label: 'Navigasi sintetis', onselect: () => {} }
  }).body;
  expect(navigator).toContain('aria-current="step"');
  expect(navigator).toContain('<nav');
  expect(navigator).toContain('Soal 1');
  expect(navigator).not.toContain('Soal 0');
});

test('SSR gate: hanya final yang menjadi link; ongoing tidak membuat aksi mulai', () => {
  const slug = 'latihan-fokus';
  const eligible = render(PembahasanGate, { props: { slug, attempts: [attempt(11, 'in_progress'), { ...attempt(99, 'expired', '2026-12-24T00:00:00Z'), tryout_slug: 'slug-lain' }, attempt(8, 'submitted', '2026-12-23T00:00:00Z')] } }).body;
  expect(eligible).toContain('href="/tryout/latihan-fokus/pembahasan?attempt=8"');
  expect(eligible).not.toContain('startAttempt');
  const locked = render(PembahasanGate, { props: { slug, attempts: [attempt(11, 'in_progress')] } }).body;
  expect(locked).toContain('aria-disabled="true"');
  expect(locked).not.toContain('/pembahasan?attempt=11');
  expect(locked).toContain('Selesaikan satu tryout terlebih dahulu.');
});
