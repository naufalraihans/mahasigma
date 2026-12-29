import { redirect } from '@sveltejs/kit';
import { loadPembahasanData } from '#lib/user/attempt-page.ts';
import { reviewQuestionHref, selectReviewQuestion } from '#lib/user/review-page.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, url }) => {
  const data = await loadPembahasanData(params.slug, url);
  if (data.state !== 'ready') {
    return {
      state: 'problem',
      slug: data.slug,
      problem: data.problem,
      detail: data.detail,
      selectedQuestion: null,
      selectedNumber: null
    };
  }
  const selection = selectReviewQuestion(
    data.review,
    url.searchParams.get('attempt'),
    url.searchParams.get('subtest'),
    url.searchParams.get('soal')
  );
  // Normalisasi hanya soal/subtes. Attempt eksplisit yang salah tidak diganti,
  // sedangkan problem auth/server tetap dikembalikan oleh loader sumber.
  if (selection.state === 'ready' && selection.repaired) {
    redirect(307, reviewQuestionHref(
      data.review.tryout.slug,
      data.review.attempt_id,
      selection.group.id,
      selection.number
    ));
  }
  return { ...data, selectedQuestion: selection.state === 'ready' ? selection.group.id : null, selectedNumber: selection.state === 'ready' ? selection.number : null };
};
