import { error } from '@sveltejs/kit';
import { getAssessmentTryout } from '#lib/api/endpoints/admin-assessments.ts';
import { assessmentError } from '#lib/admin/assessments/helpers.ts';
import { ApiError } from '#lib/api/errors.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params }) => {
  const tryoutId = Number(params.id);
  if (!/^\d+$/.test(params.id) || !Number.isSafeInteger(tryoutId) || tryoutId < 1) {
    error(404, 'Tryout tidak ditemukan.');
  }
  try {
    return { tryout: await getAssessmentTryout(tryoutId), tryoutId, errorMessage: null };
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 404) error(404, 'Tryout tidak ditemukan.');
    return { tryout: null, tryoutId, errorMessage: assessmentError(cause) };
  }
};
