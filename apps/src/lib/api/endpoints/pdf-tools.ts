import type { ApiClient, Page } from '#lib/api/client.ts';
import type {
  PdfJobDetail,
  PdfJobListParams,
  PdfJobSummary,
  PdfToolSettings,
  PdfToolSettingsTestInput,
  PdfToolSettingsTestResult,
  PdfToolSettingsUpdate
} from '#lib/api/types/pdf-tools.ts';

const JOBS_PATH = '/v1/admin/pdf-tools/jobs';
const SETTINGS_PATH = '/v1/admin/pdf-tools/settings';

async function resolveClient(client?: ApiClient): Promise<ApiClient> {
  if (client) return client;
  const mod = await import('#lib/api/client.ts');
  return {
    get: mod.get,
    post: mod.post,
    patch: mod.patch,
    put: mod.put,
    del: mod.del,
    upload: mod.upload,
    download: mod.download
  };
}

export function pdfJobAssetPath(jobId: number, assetName: string): string {
  return `${JOBS_PATH}/${jobId}/assets/${encodeURIComponent(assetName)}`;
}

export async function listPdfJobs(
  params: PdfJobListParams = {},
  client?: ApiClient
): Promise<Page<PdfJobSummary>> {
  const api = await resolveClient(client);
  return api.get<Page<PdfJobSummary>>(JOBS_PATH, {
    query: { page: params.page, per_page: params.per_page }
  });
}

/** POST multipart satu field `file`; server membalas PdfJobSummary berstatus queued. */
export async function uploadPdfJob(file: File, client?: ApiClient): Promise<PdfJobSummary> {
  const api = await resolveClient(client);
  const form = new FormData();
  form.set('file', file);
  return api.upload<PdfJobSummary>(JOBS_PATH, form);
}

export async function getPdfJob(id: number, client?: ApiClient): Promise<PdfJobDetail> {
  const api = await resolveClient(client);
  return api.get<PdfJobDetail>(`${JOBS_PATH}/${id}`);
}

/** Body strict hanya `{markdown}`; hanya job succeeded yang dapat diedit. */
export async function updatePdfJobMarkdown(
  id: number,
  markdown: string,
  client?: ApiClient
): Promise<PdfJobDetail> {
  const api = await resolveClient(client);
  return api.put<PdfJobDetail>(`${JOBS_PATH}/${id}/markdown`, { markdown });
}

export async function deletePdfJob(id: number, client?: ApiClient): Promise<void> {
  const api = await resolveClient(client);
  return api.del<void>(`${JOBS_PATH}/${id}`);
}

export async function downloadPdfJobZip(id: number, client?: ApiClient): Promise<Blob> {
  const api = await resolveClient(client);
  return api.download(`${JOBS_PATH}/${id}/download`);
}

/** Aset gambar privat job; path dibangun dari id + nama, bukan URL bebas. */
export async function downloadPdfJobAsset(
  id: number,
  assetName: string,
  client?: ApiClient
): Promise<Blob> {
  const api = await resolveClient(client);
  return api.download(pdfJobAssetPath(id, assetName));
}

export async function getPdfToolSettings(client?: ApiClient): Promise<PdfToolSettings> {
  const api = await resolveClient(client);
  return api.get<PdfToolSettings>(SETTINGS_PATH);
}

/** Body strict hanya base_url, model_name, dan api_key bila diisi; key kosong tidak dikirim. */
export async function updatePdfToolSettings(
  input: PdfToolSettingsUpdate,
  client?: ApiClient
): Promise<PdfToolSettings> {
  const api = await resolveClient(client);
  const body: PdfToolSettingsUpdate = {
    base_url: input.base_url.trim(),
    model_name: input.model_name.trim()
  };
  const apiKey = typeof input.api_key === 'string' ? input.api_key.trim() : '';
  if (apiKey) body.api_key = apiKey;
  return api.put<PdfToolSettings>(SETTINGS_PATH, body);
}

/** Tes koneksi provider tanpa menyimpan; api_key kosong/whitespace tidak dikirim. */
export async function testPdfToolSettings(
  input: PdfToolSettingsTestInput,
  client?: ApiClient
): Promise<PdfToolSettingsTestResult> {
  const api = await resolveClient(client);
  const body: PdfToolSettingsTestInput = {};
  if (typeof input.base_url === 'string') body.base_url = input.base_url.trim();
  if (typeof input.model_name === 'string') body.model_name = input.model_name.trim();
  const apiKey = typeof input.api_key === 'string' ? input.api_key.trim() : '';
  if (apiKey) body.api_key = apiKey;
  return api.post<PdfToolSettingsTestResult>(`${SETTINGS_PATH}/test`, body);
}
