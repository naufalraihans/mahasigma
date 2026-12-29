import { adminErrorMessage } from '#lib/admin/helpers.ts';
import { ApiError } from '#lib/api/errors.ts';
import type { AdminQuestionCreateInput, AdminQuestionInput } from '#lib/api/types/admin.ts';
import type {
  AssessmentPackage, AssessmentPackageInput, AssessmentPackageStatus, AssessmentPackageUpdate,
  AssessmentTryout, AssessmentTryoutInput, AssessmentTryoutQuestion,
  AssessmentTryoutStatus, AssessmentTryoutSubtest, AssessmentTryoutSubtestInput,
  AssessmentTryoutUpdate
} from '#lib/api/types/admin-assessments.ts';

export type TryoutForm = {
  slug: string; title: string; description: string;
  is_free: boolean; status: AssessmentTryoutStatus;
};
export type PackageForm = {
  slug: string; name: string; description: string; price: string; original_price: string;
  duration_days: string; cover_image_url: string; status: AssessmentPackageStatus;
};
export type FormErrors = Record<string, string>;
const MAX_INT = 2_147_483_647;

export function assessmentPagination(search: URLSearchParams): { page: number; per_page: number } {
  function positive(value: string | null, fallback: number, max: number): number {
    const n = Number(value);
    return Number.isSafeInteger(n) && n > 0 ? Math.min(n, max) : fallback;
  }
  return { page: positive(search.get('page'), 1, 1_000_000), per_page: positive(search.get('per_page'), 20, 100) };
}
export function tryoutForm(item?: AssessmentTryout): TryoutForm {
  return {
    slug: item?.slug ?? '', title: item?.title ?? '', description: item?.description ?? '',
    is_free: item?.is_free ?? false,
    status: item?.status ?? 'draft'
  };
}

/** Label durasi admin; nilai 0/non-positif berarti durasi belum diatur dari subtes. */
export function tryoutDurationLabel(minutes: number): string {
  return Number.isFinite(minutes) && minutes > 0 ? `${Math.round(minutes)} menit` : 'Belum diatur';
}
export function packageForm(item?: AssessmentPackage): PackageForm {
  return {
    slug: item?.slug ?? '', name: item?.name ?? '', description: item?.description ?? '',
    price: String(item?.price ?? 0), original_price: item?.original_price == null ? '' : String(item.original_price),
    duration_days: String(item?.duration_days ?? 30), cover_image_url: item?.cover_image_url ?? '',
    status: item?.status ?? 'draft'
  };
}
function validInteger(value: string, min: number): boolean {
  return /^\d+$/.test(value.trim()) && Number.isSafeInteger(Number(value)) && Number(value) >= min && Number(value) <= MAX_INT;
}
export function validateTryoutForm(
  form: TryoutForm,
  savedQuestionCount: number,
  creating: boolean
): FormErrors {
  const errors: FormErrors = {};
  if (!form.slug.trim()) errors.slug = 'Slug wajib diisi.';
  if (!form.title.trim()) errors.title = 'Judul wajib diisi.';
  if (!['draft', 'published'].includes(form.status)) errors.status = 'Status tidak valid.';
  if (creating && form.status !== 'draft') errors.status = 'Buat draft dahulu, lalu simpan soal sebelum publikasi.';
  if (!creating && form.status === 'published' && savedQuestionCount === 0) errors.status = 'Simpan minimal satu soal berstatus ready sebelum publikasi.';
  return errors;
}
export function validatePackageForm(form: PackageForm): FormErrors {
  const errors: FormErrors = {};
  if (!form.slug.trim()) errors.slug = 'Slug wajib diisi.';
  if (!form.name.trim()) errors.name = 'Nama wajib diisi.';
  if (!validInteger(form.price, 0)) errors.price = 'Harga harus bilangan bulat 0–2.147.483.647.';
  if (!validInteger(form.duration_days, 0)) errors.duration_days = 'Durasi harus bilangan bulat 0–2.147.483.647 hari.';
  if (form.original_price.trim() && (!validInteger(form.original_price, 0) || Number(form.original_price) < Number(form.price))) {
    errors.original_price = 'Harga awal harus bilangan bulat, minimal sebesar harga jual.';
  }
  if (!['draft', 'active', 'archived'].includes(form.status)) errors.status = 'Status tidak valid.';
  return errors;
}
export function tryoutCreatePayload(form: TryoutForm): AssessmentTryoutInput {
  return { slug: form.slug.trim(), title: form.title.trim(), description: form.description || null,
    is_free: form.is_free, status: 'draft' };
}
export function tryoutUpdatePayload(
  form: TryoutForm,
  original: AssessmentTryout & { subtests?: readonly AssessmentTryoutSubtest[] }
): AssessmentTryoutUpdate {
  const input: AssessmentTryoutUpdate = {};
  if (form.slug !== original.slug) input.slug = form.slug.trim();
  if (form.title !== original.title) input.title = form.title.trim();
  if (form.description !== (original.description ?? '')) input.description = form.description || null;
  // duration_minutes selalu diturunkan server dari subtes; UI tidak pernah mengirimnya saat PATCH.
  if (form.is_free !== original.is_free) input.is_free = form.is_free;
  if (form.status !== original.status) input.status = form.status;
  return input;
}

export type SubtestEditGuard = {
  published: boolean;
  savingSubtests: boolean;
  deletingTryout?: boolean;
  importerImporting: boolean;
};

/**
 * Baris subtes tidak boleh diubah saat tryout published, sedang menyimpan/menghapus,
 * atau saat impor Markdown/ZIP berjalan (allowedSubtests tidak boleh berubah di tengah impor).
 */
export function canEditSubtestRows(input: SubtestEditGuard): boolean {
  return (
    !input.published &&
    !input.savingSubtests &&
    !input.deletingTryout &&
    !input.importerImporting
  );
}

/** Hitung code point Unicode (setara rune Go), bukan unit UTF-16 JavaScript. */
function codePointLength(value: string): number {
  return [...value].length;
}

export type SubtestDraftRow = {
  key: string;
  name: string;
  duration_minutes: string;
};

export function subtestRowsFromDetail(
  subtests: readonly AssessmentTryoutSubtest[] | null | undefined
): SubtestDraftRow[] {
  return [...(subtests ?? [])]
    .sort((left, right) => left.order_index - right.order_index || left.id - right.id)
    .map((subtest) => ({
      key: `existing-${subtest.id}`,
      name: subtest.name,
      duration_minutes: String(subtest.duration_minutes)
    }));
}

/** Total durasi dari baris form subtes; null bila ada durasi belum valid/overflow. */
export function subtestRowsTotalDuration(rows: readonly SubtestDraftRow[]): number | null {
  let total = 0;
  for (const row of rows) {
    const raw = String(row.duration_minutes ?? '').trim();
    if (!/^\d+$/.test(raw)) return null;
    const value = Number(raw);
    if (!Number.isSafeInteger(value) || value < 1 || value > MAX_INT) return null;
    total += value;
    if (total > MAX_INT) return null;
  }
  return total;
}

export type SubtestValidation = {
  errors: Record<string, string>;
  payload: AssessmentTryoutSubtestInput[] | null;
  totalDuration: number | null;
};

/** Validasi klien yang mencerminkan kontrak PUT /subtests: nama trim unik, durasi int >= 1, draft saja. */
export function validateSubtestRows(
  rows: readonly SubtestDraftRow[],
  options: { published?: boolean } = {}
): SubtestValidation {
  const errors: Record<string, string> = {};
  if (options.published) {
    errors.form = 'Subtes tryout published tidak dapat diubah; kembalikan status ke draft terlebih dahulu.';
    return { errors, payload: null, totalDuration: null };
  }
  if (rows.length > 50) errors.form = 'Maksimal 50 subtes per tryout.';
  const seen = new Set<string>();
  const payload: AssessmentTryoutSubtestInput[] = [];
  let total = 0;
  rows.forEach((row, index) => {
    const name = String(row.name ?? '').trim();
    const rawDuration = String(row.duration_minutes ?? '').trim();
    if (!name) {
      errors[`row-${index}-name`] = 'Nama subtes wajib diisi.';
    } else if (codePointLength(name) > 100) {
      errors[`row-${index}-name`] = 'Nama subtes maksimal 100 karakter.';
    } else if (seen.has(name)) {
      errors[`row-${index}-name`] = `Nama subtes “${name}” duplikat; nama subtes harus unik.`;
    } else {
      seen.add(name);
    }
    const duration = /^\d+$/.test(rawDuration) ? Number(rawDuration) : Number.NaN;
    const durationValid = Number.isSafeInteger(duration) && duration >= 1 && duration <= MAX_INT;
    if (!durationValid) {
      errors[`row-${index}-duration`] = 'Durasi harus bilangan bulat 1–2.147.483.647 menit.';
    } else {
      total += duration;
    }
    payload.push({ name, duration_minutes: durationValid ? duration : 0 });
  });
  if (total > MAX_INT) errors.form = 'Total durasi subtes melebihi 2.147.483.647 menit.';
  const valid = Object.keys(errors).length === 0;
  return {
    errors,
    payload: valid ? payload : null,
    totalDuration: valid ? total : subtestRowsTotalDuration(rows)
  };
}

export function subtestRowsEqual(
  rows: readonly SubtestDraftRow[],
  original: readonly AssessmentTryoutSubtest[] | null | undefined
): boolean {
  const ordered = [...(original ?? [])].sort(
    (left, right) => left.order_index - right.order_index || left.id - right.id
  );
  if (rows.length !== ordered.length) return false;
  return rows.every((row, index) => {
    const raw = String(row.duration_minutes ?? '').trim();
    return (
      row.name.trim() === ordered[index].name &&
      /^\d+$/.test(raw) &&
      Number(raw) === ordered[index].duration_minutes
    );
  });
}

/** Faktor yang menghalangi publikasi menurut data lokal; server tetap menjadi penentu akhir. */
export function tryoutPublishBlockers(
  questions: readonly Pick<AssessmentTryoutQuestion, 'subtest' | 'status'>[],
  subtests: readonly Pick<AssessmentTryoutSubtest, 'name'>[] | null | undefined
): string[] {
  const blockers: string[] = [];
  const configured = new Set((subtests ?? []).map((subtest) => subtest.name));
  if (!subtests || subtests.length === 0) blockers.push('Belum ada subtes terkonfigurasi.');
  if (questions.length === 0) blockers.push('Belum ada soal pada tryout.');
  const unknown = [
    ...new Set(questions.filter((question) => !configured.has(question.subtest)).map((question) => question.subtest))
  ];
  if (unknown.length > 0) blockers.push(`Soal memakai subtes tidak terdaftar: ${unknown.join(', ')}.`);
  for (const subtest of subtests ?? []) {
    if (!questions.some((question) => question.subtest === subtest.name)) {
      blockers.push(`Subtes “${subtest.name}” belum memiliki soal.`);
    }
  }
  if (questions.some((question) => question.status !== 'ready')) {
    blockers.push('Masih ada soal draft; semua soal harus ready.');
  }
  return blockers;
}
export function packageCreatePayload(form: PackageForm): AssessmentPackageInput {
  return { slug: form.slug.trim(), name: form.name.trim(), description: form.description || null,
    price: Number(form.price), original_price: form.original_price.trim() ? Number(form.original_price) : null,
    duration_days: Number(form.duration_days), cover_image_url: form.cover_image_url.trim() || null, status: form.status };
}
export function packageUpdatePayload(form: PackageForm, original: AssessmentPackage): AssessmentPackageUpdate {
  const input: AssessmentPackageUpdate = {};
  if (form.slug !== original.slug) input.slug = form.slug.trim();
  if (form.name !== original.name) input.name = form.name.trim();
  if (form.description !== (original.description ?? '')) input.description = form.description || null;
  if (Number(form.price) !== original.price) input.price = Number(form.price);
  const originalPrice = form.original_price.trim() ? Number(form.original_price) : null;
  if (originalPrice !== original.original_price) input.original_price = originalPrice;
  if (Number(form.duration_days) !== original.duration_days) input.duration_days = Number(form.duration_days);
  if (form.cover_image_url !== (original.cover_image_url ?? '')) input.cover_image_url = form.cover_image_url.trim() || null;
  if (form.status !== original.status) input.status = form.status;
  return input;
}
export function moveQuestion<T>(items: readonly T[], index: number, direction: -1 | 1): T[] {
  const next = [...items];
  const target = index + direction;
  if (index < 0 || index >= items.length || target < 0 || target >= items.length) return next;
  [next[index], next[target]] = [next[target], next[index]];
  return next;
}
export function sameQuestionOrder(a: readonly number[], b: readonly number[]): boolean {
  return a.length === b.length && a.every((id, index) => id === b[index]);
}
export function sameTryoutSet(a: readonly number[], b: readonly number[]): boolean {
  const set = new Set(a);
  return set.size === a.length && a.length === b.length && new Set(b).size === b.length && b.every((id) => set.has(id));
}
/**
 * Reorder endpoint hanya menerima permutasi persis dari soal milik tryout.
 * Mengembalikan array payload atau null bila ada ID hilang, asing, atau duplikat.
 */
export function reorderQuestionIds(ownedIds: readonly number[], nextIds: readonly number[]): number[] | null {
  if (!sameTryoutSet(ownedIds, nextIds)) return null;
  if (new Set(nextIds).size !== nextIds.length) return null;
  return [...nextIds];
}
/** Payload create soal selalu membungkus tryout_id di wrapper, bukan di metadata importer. */
export function questionCreateInputForTryout(tryoutId: number, input: AdminQuestionInput): AdminQuestionCreateInput {
  if (!Number.isSafeInteger(tryoutId) || tryoutId < 1) throw new Error('Tryout tujuan tidak valid.');
  return { ...input, tryout_id: tryoutId };
}
export const QUESTION_RICH_CONTENT_LOST_MESSAGE = 'API yang sedang berjalan belum mempertahankan sebagian blok Edra. Draf editor tetap dibuka; jangan anggap rumus atau kotak sudah tersimpan. Hubungi pengelola layanan lokal sebelum melanjutkan.';
export type QuestionSaveFollowUp = {
  closeEditor: boolean;
  updateEditingId: boolean;
  editorError: string;
  notice: string;
};
/**
 * After a question POST/PATCH: a created question with lost rich content still
 * closes the editor and refreshes the list with a warning instead of leaving
 * editingId set while selectedQuestion is empty ("gagal dimuat" state).
 */
export function questionSaveFollowUp(input: {
  creating: boolean;
  savedId: number;
  savedStatus: 'draft' | 'ready';
  richContentLost: boolean;
}): QuestionSaveFollowUp {
  const statusLabel = input.savedStatus === 'draft' ? 'draft' : 'ready';
  if (!input.richContentLost) {
    return {
      closeEditor: true,
      updateEditingId: true,
      editorError: '',
      notice: `Soal #${input.savedId} berhasil disimpan sebagai ${statusLabel} di tryout ini.`
    };
  }
  if (input.creating) {
    return {
      closeEditor: true,
      updateEditingId: false,
      editorError: '',
      notice: `Soal #${input.savedId} berhasil dibuat sebagai ${statusLabel}, tetapi API tidak mempertahankan sebagian blok Edra. Buka kembali soal melalui tombol Edit dan periksa rumus atau kotak sebelum digunakan.`
    };
  }
  return {
    closeEditor: false,
    updateEditingId: true,
    editorError: QUESTION_RICH_CONTENT_LOST_MESSAGE,
    notice: ''
  };
}
export function validateAssessmentImage(file: Pick<File, 'size' | 'type'>): string | null {
  if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type)) return 'Pilih gambar JPEG, PNG, atau WebP.';
  if (file.size <= 0 || file.size > 5 * 1024 * 1024) return 'Ukuran gambar harus lebih dari 0 dan maksimal 5 MiB.';
  return null;
}
/** Only safe image schemes; API-relative uploads resolve against the API, never the FE host. */
export function resolveAssessmentImage(value: string | null | undefined, apiBase: string): string | null {
  const raw = value?.trim();
  if (!raw || (!/^https?:\/\//i.test(raw) && !/^\/uploads\/[a-z0-9][a-z0-9._-]*$/i.test(raw))) return null;
  try {
    const url = new URL(raw, `${apiBase.replace(/\/+$/, '')}/`);
    return ['http:', 'https:'].includes(url.protocol) && !url.username && !url.password ? url.href : null;
  } catch { return null; }
}
export function assessmentError(error: unknown, deleting?: 'tryout' | 'package'): string {
  if (!(error instanceof ApiError)) return adminErrorMessage(error);
  if (error.status === 409 && error.code === 'TRYOUT_PUBLISHED') {
    return error.message.trim() || 'Subtes tryout published tidak dapat diubah; ubah status ke draft terlebih dahulu.';
  }
  if (error.status === 409 && deleting) return deleting === 'tryout'
    ? 'Tryout masih direferensi attempt atau order dan tidak dapat dihapus. Pertahankan sebagai draft bila tidak ingin dipublikasikan.'
    : 'Paket masih direferensi order atau entitlement dan tidak dapat dihapus. Gunakan status arsip untuk menghentikan penjualan.';
  if (error.status === 409) return `Konflik data: ${error.message}. Periksa apakah slug sudah digunakan.`;
  if (error.status === 422) {
    return `Validasi server: ${error.message}${error.details.length ? `, ${error.details.map((d) => `${d.field}: ${d.message}`).join('; ')}` : ''}`;
  }
  return adminErrorMessage(error);
}

export type BulkQuestionStatusTarget = 'ready' | 'draft';

export type BulkQuestionStatusQuestion = Pick<AssessmentTryoutQuestion, 'id' | 'status'>;

/** ID soal yang statusnya belum sama dengan target, sesuai urutan daftar. */
export function bulkQuestionStatusTargets(
  questions: readonly BulkQuestionStatusQuestion[],
  target: BulkQuestionStatusTarget
): number[] {
  return questions.filter((question) => question.status !== target).map((question) => question.id);
}

export type BulkQuestionStatusFailure = {
  id: number;
  message: string;
  status: number | null;
  fatal: boolean;
};

export type BulkQuestionStatusResult = {
  target: BulkQuestionStatusTarget;
  total: number;
  succeededIds: number[];
  failures: BulkQuestionStatusFailure[];
  skippedIds: number[];
  stoppedEarly: boolean;
};

export type BulkQuestionStatusProgress = { completed: number; total: number; id: number };

/**
 * Klasifikasi error PATCH per soal. 422/409/404 adalah masalah soal itu sendiri:
 * dicatat lalu proses lanjut. Error auth/request/rate-limit/5xx/network dianggap
 * fatal karena soal berikutnya hampir pasti gagal dengan alasan yang sama.
 */
export function bulkQuestionFailure(error: unknown, id: number): BulkQuestionStatusFailure {
  if (error instanceof ApiError) {
    const status = error.status;
    const fatal =
      status === 0 || status === 400 || status === 401 || status === 403 ||
      status === 408 || status === 429 || status >= 500;
    const message = fatal ? adminErrorMessage(error) : error.message.trim() || adminErrorMessage(error);
    return { id, message, status, fatal };
  }
  return { id, message: adminErrorMessage(error), status: null, fatal: true };
}

/**
 * Jalankan PATCH status satu per satu, hanya untuk soal yang perlu diubah.
 * Tidak pernah melempar error per soal; kegagalan dikumpulkan di `failures`.
 * Saat error fatal, loop berhenti dan sisa soal dicatat di `skippedIds`.
 */
export async function bulkUpdateQuestionStatus(
  questions: readonly BulkQuestionStatusQuestion[],
  target: BulkQuestionStatusTarget,
  update: (id: number, input: { status: BulkQuestionStatusTarget }) => Promise<unknown>,
  options: { onProgress?: (progress: BulkQuestionStatusProgress) => void } = {}
): Promise<BulkQuestionStatusResult> {
  const targets = bulkQuestionStatusTargets(questions, target);
  const total = targets.length;
  const succeededIds: number[] = [];
  const failures: BulkQuestionStatusFailure[] = [];
  const skippedIds: number[] = [];
  for (let index = 0; index < targets.length; index += 1) {
    const id = targets[index];
    let fatal = false;
    try {
      await update(id, { status: target });
      succeededIds.push(id);
    } catch (error) {
      const failure = bulkQuestionFailure(error, id);
      failures.push(failure);
      fatal = failure.fatal;
    }
    options.onProgress?.({ completed: index + 1, total, id });
    if (fatal) {
      skippedIds.push(...targets.slice(index + 1));
      break;
    }
  }
  return {
    target,
    total,
    succeededIds,
    failures,
    skippedIds,
    stoppedEarly: skippedIds.length > 0
  };
}

export function bulkQuestionStatusConfirm(target: BulkQuestionStatusTarget, total: number): string {
  return target === 'ready'
    ? `Tandai ${total} soal draft sebagai siap? Soal yang belum valid tetap draft.`
    : `Tandai ${total} soal ready sebagai draft?`;
}

export function bulkQuestionStatusNoopNotice(target: BulkQuestionStatusTarget): string {
  return target === 'ready' ? 'Semua soal sudah berstatus siap.' : 'Semua soal sudah berstatus draft.';
}

const BULK_NOTICE_MAX_IDS = 10;
const BULK_NOTICE_MAX_REASONS = 3;
const BULK_NOTICE_MAX_REASON_LENGTH = 80;

function truncateNoticeText(value: string, maxLength: number): string {
  const chars = [...value];
  return chars.length > maxLength ? `${chars.slice(0, maxLength - 1).join('')}…` : value;
}

function noticeQuestionIds(ids: readonly number[]): string {
  const shown = ids.slice(0, BULK_NOTICE_MAX_IDS).map((id) => `#${id}`);
  const remaining = ids.length - shown.length;
  return remaining > 0 ? `${shown.join(', ')}, +${remaining} lainnya` : shown.join(', ');
}

/** Ringkasan singkat hasil aksi massal: jumlah sukses, ID yang gagal, sisa yang dilewati, alasan terpotong. */
export function bulkQuestionStatusNotice(result: BulkQuestionStatusResult): string {
  const other = result.target === 'ready' ? 'draft' : 'ready';
  const succeeded = result.succeededIds.length;
  const parts: string[] = [];
  if (result.target === 'ready') {
    parts.push(succeeded > 0 ? `${succeeded} soal ditandai siap.` : 'Tidak ada soal yang ditandai siap.');
  } else {
    parts.push(succeeded > 0 ? `${succeeded} soal dikembalikan ke draft.` : 'Tidak ada soal yang dikembalikan ke draft.');
  }
  if (result.failures.length > 0) {
    parts.push(`${result.failures.length} tetap ${other}: ${noticeQuestionIds(result.failures.map((failure) => failure.id))}.`);
  }
  if (result.skippedIds.length > 0) {
    parts.push(`${result.skippedIds.length} soal belum diproses karena proses dihentikan.`);
  }
  const withReason = result.failures.filter((failure) => failure.message.trim());
  const reasons = withReason
    .slice(0, BULK_NOTICE_MAX_REASONS)
    .map((failure) => `#${failure.id}: ${truncateNoticeText(failure.message.trim(), BULK_NOTICE_MAX_REASON_LENGTH)}`);
  if (reasons.length > 0) {
    const omitted = withReason.length - reasons.length;
    parts.push(`Alasan: ${reasons.join('; ')}${omitted > 0 ? `; +${omitted} lainnya` : ''}.`);
  }
  return parts.join(' ');
}
