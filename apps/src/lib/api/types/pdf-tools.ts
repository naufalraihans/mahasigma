/** Tipe dari OpenAPI admin PDF tools (`/v1/admin/pdf-tools/jobs`). */
export type PdfJobStatus = 'queued' | 'running' | 'succeeded' | 'failed';
export type PdfJobAssetKind = 'preview' | 'figure' | 'other';

export interface PdfJobListParams {
  page?: number;
  per_page?: number;
}

export interface PdfJobSummary {
  id: number;
  status: PdfJobStatus;
  original_filename: string;
  stage: string | null;
  current: number | null;
  total: number | null;
  progress_message: string | null;
  error_code: string | null;
  error_message: string | null;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
  updated_at: string;
}

export interface PdfJobAsset {
  name: string;
  kind: PdfJobAssetKind;
  mime: string;
  bytes: number;
  /** URL API relatif terautentikasi; UI memuatnya lewat fetch Blob. */
  url: string;
}

/** Agregat aman dari review.json; field yang tidak dikirim tool bersifat opsional. */
export interface PdfJobResultSummary {
  mode?: string;
  page_count?: number;
  questions_total?: number;
  questions_by_status?: Record<string, number>;
  figures?: number;
  dropped_questions?: number;
  failed_chunks?: number;
  unassigned_figures?: number;
  diagnostics?: number;
  previews?: number;
  chunks_total?: number;
  chunks_succeeded?: number;
  chunks_failed?: number;
  model?: string;
  [key: string]: unknown;
}

export interface PdfJobDetail extends PdfJobSummary {
  markdown: string | null;
  markdown_bytes: number;
  result_summary: PdfJobResultSummary | null;
  assets: PdfJobAsset[];
}

export type PdfToolSettingsSource = 'database' | 'env' | 'none';

/** Metadata provider efektif; API key tidak pernah dikembalikan server. */
export interface PdfToolSettings {
  base_url: string;
  model_name: string;
  api_key_set: boolean;
  configured: boolean;
  source: PdfToolSettingsSource;
  updated_at: string | null;
}

/** Body strict PUT settings; `api_key` kosong/null berarti pertahankan key tersimpan atau fallback env. */
export interface PdfToolSettingsUpdate {
  base_url: string;
  model_name: string;
  api_key?: string | null;
}

export type PdfToolTestCode =
  | 'CONNECTED'
  | 'PROVIDER_AUTH_FAILED'
  | 'PROVIDER_MODEL_NOT_FOUND'
  | 'PROVIDER_RATE_LIMITED'
  | 'PROVIDER_UNAVAILABLE'
  | 'PROVIDER_UNREACHABLE'
  | 'PROVIDER_INVALID_RESPONSE';

/** Body strict POST settings/test; field kosong tidak dikirim agar backend memakai nilai tersimpan/env. */
export interface PdfToolSettingsTestInput {
  base_url?: string;
  model_name?: string;
  api_key?: string | null;
}

export interface PdfToolSettingsTestResult {
  ok: boolean;
  code: PdfToolTestCode;
  message: string;
  latency_ms: number;
  model_name?: string;
}
