import type { ApiClient, Page } from '#lib/api/client.ts';
import type {
  AssessmentPackage, AssessmentPackageDetail, AssessmentPackageInput, AssessmentPackageListParams,
  AssessmentPackageUpdate, AssessmentQuestionListItem, AssessmentQuestionListParams,
  AssessmentTryout, AssessmentTryoutDetail, AssessmentTryoutInput, AssessmentTryoutListParams,
  AssessmentTryoutSubtestInput,
  AssessmentTryoutUpdate, AssessmentUpload
} from '#lib/api/types/admin-assessments.ts';

async function resolveClient(client?: ApiClient): Promise<ApiClient> {
  if (client) return client;
  const mod = await import('#lib/api/client.ts');
  return { get: mod.get, post: mod.post, patch: mod.patch, put: mod.put, del: mod.del, upload: mod.upload, download: mod.download };
}

export async function listAssessmentTryouts(params: AssessmentTryoutListParams = {}, client?: ApiClient): Promise<Page<AssessmentTryout>> {
  return (await resolveClient(client)).get('/v1/admin/tryouts', { query: params });
}
export async function getAssessmentTryout(id: number, client?: ApiClient): Promise<AssessmentTryoutDetail> {
  return (await resolveClient(client)).get(`/v1/admin/tryouts/${id}`);
}
export async function createAssessmentTryout(input: AssessmentTryoutInput, client?: ApiClient): Promise<AssessmentTryout> {
  return (await resolveClient(client)).post('/v1/admin/tryouts', input);
}
export async function updateAssessmentTryout(id: number, input: AssessmentTryoutUpdate, client?: ApiClient): Promise<AssessmentTryout> {
  return (await resolveClient(client)).patch(`/v1/admin/tryouts/${id}`, input);
}
export async function deleteAssessmentTryout(id: number, client?: ApiClient): Promise<void> {
  return (await resolveClient(client)).del(`/v1/admin/tryouts/${id}`);
}
export async function reorderAssessmentQuestions(id: number, questionIds: number[], client?: ApiClient): Promise<AssessmentTryoutDetail> {
  return (await resolveClient(client)).put(`/v1/admin/tryouts/${id}/questions`, { question_ids: questionIds });
}
/** Ganti seluruh daftar subtes terurut milik tryout draft; body strict hanya name + duration_minutes. */
export async function replaceAssessmentSubtests(id: number, subtests: AssessmentTryoutSubtestInput[], client?: ApiClient): Promise<AssessmentTryoutDetail> {
  const body = {
    subtests: subtests.map((item) => ({ name: item.name, duration_minutes: item.duration_minutes }))
  };
  return (await resolveClient(client)).put(`/v1/admin/tryouts/${id}/subtests`, body);
}
/** Metadata-only questions endpoint; selalu dibatasi ke satu tryout. No invented stem or answer fields. */
export async function listAssessmentQuestions(tryoutId: number, params: AssessmentQuestionListParams = {}, client?: ApiClient): Promise<Page<AssessmentQuestionListItem>> {
  return (await resolveClient(client)).get('/v1/admin/questions', { query: { ...params, tryout_id: tryoutId } });
}
export async function listAssessmentPackages(params: AssessmentPackageListParams = {}, client?: ApiClient): Promise<Page<AssessmentPackage>> {
  return (await resolveClient(client)).get('/v1/admin/packages', { query: params });
}
export async function getAssessmentPackage(id: number, client?: ApiClient): Promise<AssessmentPackageDetail> {
  return (await resolveClient(client)).get(`/v1/admin/packages/${id}`);
}
export async function createAssessmentPackage(input: AssessmentPackageInput, client?: ApiClient): Promise<AssessmentPackage> {
  return (await resolveClient(client)).post('/v1/admin/packages', input);
}
export async function updateAssessmentPackage(id: number, input: AssessmentPackageUpdate, client?: ApiClient): Promise<AssessmentPackage> {
  return (await resolveClient(client)).patch(`/v1/admin/packages/${id}`, input);
}
export async function deleteAssessmentPackage(id: number, client?: ApiClient): Promise<void> {
  return (await resolveClient(client)).del(`/v1/admin/packages/${id}`);
}
export async function replaceAssessmentTryouts(id: number, tryoutIds: number[], client?: ApiClient): Promise<AssessmentPackageDetail> {
  return (await resolveClient(client)).put(`/v1/admin/packages/${id}/tryouts`, { tryout_ids: tryoutIds });
}
export async function uploadAssessmentCover(file: File, client?: ApiClient): Promise<AssessmentUpload> {
  const form = new FormData();
  form.append('file', file);
  return (await resolveClient(client)).upload('/v1/admin/uploads', form);
}
