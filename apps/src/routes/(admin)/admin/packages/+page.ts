import { listAssessmentPackages } from '#lib/api/endpoints/admin-assessments.ts';
import { assessmentError, assessmentPagination } from '#lib/admin/assessments/helpers.ts';
import type { AssessmentPackageStatus } from '#lib/api/types/admin-assessments.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
  const status = url.searchParams.get('status');
  const query = { ...assessmentPagination(url.searchParams), status: (status === 'draft' || status === 'active' || status === 'archived' ? status : undefined) as AssessmentPackageStatus | undefined };
  try { return { result: await listAssessmentPackages(query), query, errorMessage: null }; }
  catch (error) { return { result: null, query, errorMessage: assessmentError(error) }; }
};
