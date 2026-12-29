import type {
  PdfJobAsset,
  PdfJobDetail,
  PdfJobResultSummary,
  PdfJobStatus,
  PdfJobSummary,
  PdfToolSettings,
  PdfToolSettingsSource,
  PdfToolSettingsTestResult,
  PdfToolSettingsUpdate
} from '#lib/api/types/pdf-tools.ts';
import { ApiError } from '#lib/api/errors.ts';

export const PDF_MAX_UPLOAD_BYTES = 32 * 1024 * 1024;
export const PDF_MARKDOWN_MAX_BYTES = 1_000_000;
export const PDF_JOBS_PER_PAGE = 50;
export const PDF_POLL_INTERVAL_MS = 2000;
export const PDF_VALIDATION_DEBOUNCE_MS = 400;
export const PDF_VALIDATION_MAX_DETAILS = 3;

const STATUS_LABELS: Record<PdfJobStatus, string> = {
  queued: 'Antre',
  running: 'Diproses',
  succeeded: 'Selesai',
  failed: 'Gagal'
};

const STAGE_LABELS: Record<string, string> = {
  queued: 'Menunggu antrean',
  waiting: 'Menunggu antrean',
  starting: 'Menyiapkan proses',
  preparing: 'Menyiapkan proses',
  rendering: 'Merender halaman',
  render: 'Merender halaman',
  parsing: 'Membaca & menyusun soal',
  extracting: 'Membaca & menyusun soal',
  finalizing: 'Menyelesaikan hasil',
  assembling: 'Menyusun hasil',
  done: 'Selesai',
  completed: 'Selesai',
  succeeded: 'Selesai',
  failed: 'Gagal'
};

export function pdfJobStatusLabel(status: string): string {
  return STATUS_LABELS[status as PdfJobStatus] ?? 'Status tidak dikenal';
}

export function isPdfJobActive(status: string): boolean {
  return status === 'queued' || status === 'running';
}

export function isPdfJobTerminal(status: string): boolean {
  return status === 'succeeded' || status === 'failed';
}

export function hasActivePdfJobs(jobs: ReadonlyArray<Pick<PdfJobSummary, 'status'>>): boolean {
  return jobs.some((job) => isPdfJobActive(job.status));
}

/** Stage tool diterjemahkan ke label singkat; stage tak dikenal tetap ditampilkan apa adanya. */
export function pdfJobStageLabel(stage: string | null | undefined): string {
  const raw = typeof stage === 'string' ? stage.trim() : '';
  if (!raw) return 'Menunggu antrean';
  const normalized = raw.toLowerCase().replace(/[\s-]+/g, '_');
  const mapped = STAGE_LABELS[normalized] ?? STAGE_LABELS[normalized.replace(/_/g, '')];
  if (mapped) return mapped;
  return raw.length > 48 ? `${raw.slice(0, 47)}…` : raw;
}

/** Persentase 0–100; null bila total tidak tersedia (bar progres disembunyikan). */
export function pdfJobProgressPercent(
  current: number | null | undefined,
  total: number | null | undefined
): number | null {
  if (typeof total !== 'number' || !Number.isFinite(total) || total <= 0) return null;
  if (typeof current !== 'number' || !Number.isFinite(current) || current <= 0) return 0;
  return Math.min(100, Math.max(0, Math.round((current / total) * 100)));
}

export function pdfJobProgressLabel(
  current: number | null | undefined,
  total: number | null | undefined
): string | null {
  if (typeof total !== 'number' || !Number.isFinite(total) || total <= 0) return null;
  const safeTotal = Math.round(total);
  const safeCurrent = Math.min(
    safeTotal,
    Math.max(0, Math.round(typeof current === 'number' && Number.isFinite(current) ? current : 0))
  );
  return `${safeCurrent}/${safeTotal}`;
}

export function pdfElapsedLabel(startIso: string | null | undefined, now = Date.now()): string {
  if (!startIso) return '';
  const start = Date.parse(startIso);
  if (!Number.isFinite(start)) return '';
  const seconds = Math.max(0, Math.floor((now - start) / 1000));
  if (seconds < 60) return `${seconds} dtk`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes} mnt ${seconds % 60} dtk`;
  return `${Math.floor(minutes / 60)} jam ${minutes % 60} mnt`;
}

export function pdfFormatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '-';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const units = ['KiB', 'MiB', 'GiB'] as const;
  let value = bytes / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toLocaleString('id-ID', { maximumFractionDigits: value >= 10 ? 1 : 2 })} ${units[unit]}`;
}

export function pdfMarkdownByteLength(source: string): number {
  return new TextEncoder().encode(source).byteLength;
}

export function pdfMarkdownSizeError(source: string): string {
  const bytes = pdfMarkdownByteLength(source);
  return bytes > PDF_MARKDOWN_MAX_BYTES
    ? `Markdown ${bytes.toLocaleString('id-ID')} byte UTF-8; maksimum ${PDF_MARKDOWN_MAX_BYTES.toLocaleString('id-ID')} byte.`
    : '';
}

export function pdfUploadFileError(file: Pick<File, 'name' | 'size'> | null | undefined): string {
  if (!file) return 'Pilih file PDF terlebih dahulu.';
  if (!/\.pdf$/i.test(file.name)) return 'Pilih file dengan ekstensi .pdf.';
  if (file.size <= 0) return 'File PDF kosong.';
  if (file.size > PDF_MAX_UPLOAD_BYTES) return 'Ukuran PDF melebihi batas 32 MiB.';
  return '';
}

/**
 * Parser hanya memeriksa format URL upload; aset privat job tidak pernah
 * dirender lewat URL /uploads. Pemetaan ini mencegah false-positive gambar
 * belum terpetakan saat validasi sintaks Markdown.
 */
export function pdfAssetImageUrls(
  assets: ReadonlyArray<Pick<PdfJobAsset, 'name'>>
): Record<string, string> {
  const urls: Record<string, string> = {};
  for (const asset of assets) urls[`assets/${asset.name}`] = `/uploads/${asset.name}`;
  return urls;
}

export type PdfMarkdownIssue = { line: number; message: string };
export type PdfMarkdownQuestionLike = {
  key: string;
  line: number;
  importable: boolean;
  ready: boolean;
  errors: ReadonlyArray<PdfMarkdownIssue>;
};
export type PdfMarkdownResultLike = {
  questions: ReadonlyArray<PdfMarkdownQuestionLike>;
  diagnostics: ReadonlyArray<PdfMarkdownIssue>;
  readyCount: number;
  draftCount: number;
  reviewCount: number;
};
export type PdfMarkdownValidation = {
  tone: 'ok' | 'error';
  label: string;
  details: string[];
  moreCount: number;
};

function pdfIssueText(issue: PdfMarkdownIssue): string {
  const message = issue.message.trim().replace(/\s+/g, ' ');
  const shortened = message.length > 180 ? `${message.slice(0, 179)}…` : message;
  return issue.line > 0 ? `Baris ${issue.line}: ${shortened}` : shortened;
}

/** Ringkasan validasi sintaks Markdown memakai parser importer yang sama dengan halaman tryout. */
export function pdfMarkdownValidation(result: PdfMarkdownResultLike): PdfMarkdownValidation {
  const total = result.questions.length;
  const issueSet = new Set<string>();
  for (const diagnostic of result.diagnostics) {
    if (diagnostic.message.trim()) issueSet.add(pdfIssueText(diagnostic));
  }
  for (const question of result.questions) {
    for (const error of question.errors) {
      if (error.message.trim()) issueSet.add(pdfIssueText(error));
    }
  }
  const issues = [...issueSet];
  const details = issues.slice(0, PDF_VALIDATION_MAX_DETAILS);
  const moreCount = Math.max(0, issues.length - PDF_VALIDATION_MAX_DETAILS);

  if (total === 0) {
    return {
      tone: 'error',
      label: issues.length
        ? `Belum ada soal terbaca · ${issues.length} masalah.`
        : 'Belum ada soal yang terbaca dari Markdown.',
      details,
      moreCount
    };
  }

  const importable = result.questions.filter((question) => question.importable).length;
  const broken = Math.min(total, Math.max(result.reviewCount, total - importable));
  if (broken > 0 || issues.length > 0) {
    return {
      tone: 'error',
      label: `Perlu diperbaiki: ${broken} dari ${total} soal bermasalah · ${importable} bisa diimpor.`,
      details,
      moreCount
    };
  }

  return {
    tone: 'ok',
    label: `Siap diimpor: ${total} soal (${result.readyCount} ready, ${result.draftCount} draft).`,
    details: [],
    moreCount: 0
  };
}

export function pdfJobSummaryFromDetail(detail: PdfJobDetail): PdfJobSummary {
  return {
    id: detail.id,
    status: detail.status,
    original_filename: detail.original_filename,
    stage: detail.stage,
    current: detail.current,
    total: detail.total,
    progress_message: detail.progress_message,
    error_code: detail.error_code,
    error_message: detail.error_message,
    created_at: detail.created_at,
    started_at: detail.started_at,
    finished_at: detail.finished_at,
    updated_at: detail.updated_at
  };
}

export function pdfToolsError(error: unknown, fallback = 'Terjadi kesalahan. Coba lagi.'): string {
  if (error instanceof ApiError) {
    if (error.code === 'NETWORK_ERROR') return 'Koneksi bermasalah. Periksa jaringan lalu coba lagi.';
    return error.message.trim() || 'Permintaan gagal. Coba lagi.';
  }
  if (error instanceof Error && error.message.trim()) return error.message.trim();
  return fallback;
}

export type PdfResultMetric = { label: string; value: string };

export function pdfResultMetrics(summary: PdfJobResultSummary | null | undefined): PdfResultMetric[] {
  if (!summary) return [];
  const metrics: PdfResultMetric[] = [];
  const pushNumber = (label: string, value: unknown): void => {
    if (typeof value === 'number' && Number.isFinite(value)) {
      metrics.push({ label, value: value.toLocaleString('id-ID') });
    }
  };
  pushNumber('Soal', summary.questions_total);
  if (summary.questions_by_status && typeof summary.questions_by_status === 'object') {
    const ready = summary.questions_by_status.ready;
    const draft = summary.questions_by_status.draft;
    if (typeof ready === 'number' || typeof draft === 'number') {
      metrics.push({
        label: 'Status soal',
        value: `${typeof ready === 'number' ? ready : 0} ready · ${typeof draft === 'number' ? draft : 0} draft`
      });
    }
  }
  pushNumber('Halaman', summary.page_count);
  pushNumber('Gambar', summary.figures);
  pushNumber('Preview', summary.previews);
  return metrics;
}

export const PDF_SETTINGS_BASE_URL_MAX = 2048;
export const PDF_SETTINGS_MODEL_MAX = 200;
export const PDF_SETTINGS_API_KEY_MAX = 4096;

export type PdfSettingsFormValues = {
  base_url: string;
  model_name: string;
  api_key: string;
};

export type PdfSettingsField = 'base_url' | 'model_name' | 'api_key';
export type PdfSettingsFieldErrors = Partial<Record<PdfSettingsField, string>>;

export type PdfSettingsValidation =
  | { valid: true; payload: PdfToolSettingsUpdate }
  | { valid: false; errors: PdfSettingsFieldErrors };

const CONTROL_CHARS = /[\u0000-\u001f\u007f]/u;

export function pdfSettingsStatusLabel(settings: Pick<PdfToolSettings, 'configured'>): string {
  return settings.configured ? 'AI siap' : 'Belum diatur';
}

export function pdfSettingsSourceLabel(source: PdfToolSettingsSource): string {
  switch (source) {
    case 'database':
      return 'Database';
    case 'env':
      return 'Environment server';
    default:
      return 'Belum diatur';
  }
}

/** Peringatan bahwa provider efektif berasal dari env dan akan tertimpa bila disimpan dari UI. */
export function pdfSettingsSourceNote(settings: Pick<PdfToolSettings, 'source'> | null): string {
  return settings?.source === 'env'
    ? 'Provider berasal dari environment server. Menyimpan pengaturan di sini akan menimpa nilai env.'
    : '';
}

/** Kasus key tidak terbaca (DB) atau env tanpa key yang perlu diisi ulang lewat form. */
export function pdfSettingsKeyWarning(
  settings: Pick<
    PdfToolSettings,
    'source' | 'api_key_set' | 'configured' | 'base_url' | 'model_name'
  > | null
): string {
  if (!settings || settings.api_key_set) return '';
  const hasProviderFields =
    settings.base_url.trim().length > 0 || settings.model_name.trim().length > 0;
  if (settings.source === 'database' && hasProviderFields && !settings.configured) {
    return 'API key tersimpan tidak dapat dibaca. Masukkan API key baru untuk mengaktifkan AI.';
  }
  if (settings.source === 'env' && !settings.configured) {
    return 'API key belum tersedia di environment server. Isi API key di sini untuk menimpanya.';
  }
  return '';
}

export function pdfSettingsApiKeyHint(
  settings: Pick<PdfToolSettings, 'api_key_set' | 'source'> | null
): string {
  if (!settings?.api_key_set) {
    return 'API key wajib diisi karena belum ada key tersimpan atau fallback env.';
  }
  if (settings.source === 'env') {
    return 'API key berasal dari environment server. Kosongkan untuk memakai key env saat menyimpan pengaturan database.';
  }
  return 'API key tidak pernah ditampilkan ulang. Kosongkan untuk mempertahankan key tersimpan.';
}

/** Form tidak pernah diisi API key dari server; key harus diketik ulang bila ingin diganti. */
export function pdfSettingsForm(settings: PdfToolSettings | null): PdfSettingsFormValues {
  return {
    base_url: settings?.base_url ?? '',
    model_name: settings?.model_name ?? '',
    api_key: ''
  };
}

function isValidHttpsBaseUrl(value: string): boolean {
  if (!value || /[\u0000-\u001f\u007f\s]/u.test(value)) return false;
  const authority = /^https:\/\/([^/?#]+)/u.exec(value)?.[1] ?? '';
  if (!authority || authority.includes('@')) return false;
  if (value.includes('?') || value.includes('#')) return false;
  try {
    const url = new URL(value);
    return (
      url.protocol === 'https:' &&
      url.hostname.length > 0 &&
      url.host.length > 0 &&
      !url.username &&
      !url.password &&
      !url.search &&
      !url.hash
    );
  } catch {
    return false;
  }
}

/**
 * Validasi klien yang mencerminkan aturan backend: base URL HTTPS absolut tanpa
 * kredensial/query/fragment, model 1–200 karakter, API key opsional bila
 * `api_key_set` sudah true (kosong = pertahankan key tersimpan/fallback env).
 */
export function validatePdfSettingsForm(
  values: PdfSettingsFormValues,
  settings: Pick<PdfToolSettings, 'api_key_set'> | null
): PdfSettingsValidation {
  const errors: PdfSettingsFieldErrors = {};
  const baseURL = values.base_url.trim();
  const modelName = values.model_name.trim();
  const apiKey = values.api_key.trim();

  if (!baseURL) {
    errors.base_url = 'Base URL wajib diisi.';
  } else if ([...baseURL].length > PDF_SETTINGS_BASE_URL_MAX) {
    errors.base_url = `Base URL maksimal ${PDF_SETTINGS_BASE_URL_MAX.toLocaleString('id-ID')} karakter.`;
  } else if (CONTROL_CHARS.test(baseURL) || /\s/u.test(baseURL) || !isValidHttpsBaseUrl(baseURL)) {
    errors.base_url = 'Base URL harus URL HTTPS absolut tanpa kredensial, query, atau fragment.';
  }

  if (!modelName) {
    errors.model_name = 'Model wajib diisi.';
  } else if ([...modelName].length > PDF_SETTINGS_MODEL_MAX) {
    errors.model_name = `Model maksimal ${PDF_SETTINGS_MODEL_MAX} karakter.`;
  } else if (CONTROL_CHARS.test(modelName)) {
    errors.model_name = 'Model mengandung karakter yang tidak didukung.';
  }

  if (!apiKey) {
    if (!settings?.api_key_set) errors.api_key = 'API key wajib diisi.';
  } else if (new TextEncoder().encode(apiKey).byteLength > PDF_SETTINGS_API_KEY_MAX) {
    errors.api_key = `API key maksimal ${PDF_SETTINGS_API_KEY_MAX.toLocaleString('id-ID')} karakter.`;
  } else if (CONTROL_CHARS.test(apiKey)) {
    errors.api_key = 'API key mengandung karakter yang tidak didukung.';
  }

  if (Object.keys(errors).length > 0) return { valid: false, errors };
  const payload: PdfToolSettingsUpdate = { base_url: baseURL, model_name: modelName };
  if (apiKey) payload.api_key = apiKey;
  return { valid: true, payload };
}

export type PdfTestResultView = {
  tone: 'success' | 'error';
  message: string;
};

export function pdfFormatLatency(latencyMs: number): string {
  if (!Number.isFinite(latencyMs) || latencyMs < 0) return '-';
  const seconds = latencyMs / 1000;
  return `${seconds.toLocaleString('id-ID', {
    minimumFractionDigits: 1,
    maximumFractionDigits: 1
  })} dtk`;
}

export function pdfTestFailureMessage(code: string): string {
  switch (code) {
    case 'PROVIDER_AUTH_FAILED':
      return 'API key ditolak provider. Periksa kembali API key.';
    case 'PROVIDER_MODEL_NOT_FOUND':
      return 'Model tidak ditemukan pada provider. Periksa nama model.';
    case 'PROVIDER_RATE_LIMITED':
      return 'Provider sedang membatasi laju permintaan. Coba lagi nanti.';
    case 'PROVIDER_UNAVAILABLE':
      return 'Provider sedang tidak tersedia. Coba lagi nanti.';
    case 'PROVIDER_UNREACHABLE':
      return 'Provider tidak dapat dihubungi. Periksa Base URL dan jaringan.';
    case 'PROVIDER_INVALID_RESPONSE':
      return 'Respons provider tidak dikenali.';
    default:
      return 'Tes koneksi gagal. Periksa pengaturan provider.';
  }
}

/** Hasil POST settings/test menjadi baris status: sukses + latensi, atau pesan aman dari backend. */
export function pdfTestResultView(result: PdfToolSettingsTestResult): PdfTestResultView {
  const backendMessage = typeof result.message === 'string' ? result.message.trim() : '';
  if (result.ok) {
    const base = (backendMessage || 'Terhubung ke provider AI').replace(/[.\s]+$/u, '');
    const model = typeof result.model_name === 'string' ? result.model_name.trim() : '';
    const modelSuffix = model && !base.toLowerCase().includes(model.toLowerCase()) ? ` · ${model}` : '';
    return {
      tone: 'success',
      message: `${base} (${pdfFormatLatency(result.latency_ms)})${modelSuffix}.`
    };
  }
  return {
    tone: 'error',
    message: backendMessage || pdfTestFailureMessage(result.code)
  };
}

/** Petakan error API (termasuk 422 details per field) ke error form pengaturan. */
export function pdfSettingsErrorDetails(error: unknown): {
  formError: string;
  fieldErrors: PdfSettingsFieldErrors;
} {
  const fieldErrors: PdfSettingsFieldErrors = {};
  if (error instanceof ApiError) {
    for (const detail of error.details) {
      if (
        (detail.field === 'base_url' || detail.field === 'model_name' || detail.field === 'api_key') &&
        !fieldErrors[detail.field]
      ) {
        fieldErrors[detail.field] = detail.message;
      }
    }
    if (Object.keys(fieldErrors).length > 0) return { formError: '', fieldErrors };
  }
  return { formError: pdfToolsError(error, 'Pengaturan AI belum tersimpan.'), fieldErrors };
}

export function pdfResultNotes(summary: PdfJobResultSummary | null | undefined): string[] {
  if (!summary) return [];
  const notes: string[] = [];
  const pushNote = (value: unknown, text: (count: string) => string): void => {
    if (typeof value === 'number' && Number.isFinite(value) && value > 0) {
      notes.push(text(value.toLocaleString('id-ID')));
    }
  };
  pushNote(summary.dropped_questions, (count) => `${count} soal dilewati`);
  pushNote(summary.failed_chunks, (count) => `${count} chunk gagal`);
  pushNote(summary.unassigned_figures, (count) => `${count} gambar tanpa pasangan`);
  pushNote(summary.diagnostics, (count) => `${count} diagnostik`);
  if (typeof summary.model === 'string' && summary.model.trim()) {
    notes.push(`Model: ${summary.model.trim()}`);
  }
  return notes;
}
