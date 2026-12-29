import { listAssessmentTryouts } from '#lib/api/endpoints/admin-assessments.ts';
import { assessmentError, assessmentPagination } from '#lib/admin/assessments/helpers.ts';
import type { AssessmentTryoutStatus } from '#lib/api/types/admin-assessments.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
  const status = url.searchParams.get('status');
  const query = { ...assessmentPagination(url.searchParams), status: (status === 'draft' || status === 'published' ? status : undefined) as AssessmentTryoutStatus | undefined };
  try { return { result: await listAssessmentTryouts(query), query, errorMessage: null }; }
  catch (error) { return { result: null, query, errorMessage: assessmentError(error) }; }
};
