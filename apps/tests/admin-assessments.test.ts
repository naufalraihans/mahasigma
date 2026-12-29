import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import type { ApiClient, RequestOptions } from '#lib/api/client.ts';
import { ApiError } from '#lib/api/errors.ts';
import {
  createAssessmentPackage, createAssessmentTryout, deleteAssessmentPackage, deleteAssessmentTryout,
  getAssessmentPackage, getAssessmentTryout, listAssessmentPackages, listAssessmentQuestions,
  listAssessmentTryouts, reorderAssessmentQuestions, replaceAssessmentSubtests,
  replaceAssessmentTryouts, updateAssessmentPackage, updateAssessmentTryout, uploadAssessmentCover
} from '#lib/api/endpoints/admin-assessments.ts';
import {
  assessmentPagination, assessmentError, bulkQuestionFailure, bulkQuestionStatusConfirm,
  bulkQuestionStatusNoopNotice, bulkQuestionStatusNotice, bulkQuestionStatusTargets,
  bulkUpdateQuestionStatus, canEditSubtestRows, moveQuestion, packageCreatePayload,
  packageForm, packageUpdatePayload, questionCreateInputForTryout, questionSaveFollowUp,
  reorderQuestionIds, resolveAssessmentImage, sameQuestionOrder, sameTryoutSet, subtestRowsEqual,
  subtestRowsFromDetail, subtestRowsTotalDuration, tryoutCreatePayload, tryoutDurationLabel, tryoutForm,
  tryoutPublishBlockers, tryoutUpdatePayload, validateAssessmentImage, validatePackageForm,
  validateSubtestRows, validateTryoutForm
} from '#lib/admin/assessments/helpers.ts';
import type { AdminQuestionInput } from '#lib/api/types/admin.ts';
import type { AssessmentPackage, AssessmentTryout, AssessmentTryoutDetail } from '#lib/api/types/admin-assessments.ts';

type Call = { method: string; path: string; body?: unknown; options?: RequestOptions };
function stubClient(respond: (call: Call) => unknown | Promise<unknown> = () => undefined): { client: ApiClient; calls: Call[] } {
  const calls: Call[] = [];
  const invoke = async (method: string, path: string, body?: unknown, options?: RequestOptions) => {
    const call = { method, path, body, options }; calls.push(call); return respond(call);
  };
  const client: ApiClient = {
    get: <T>(path: string, options?: RequestOptions) => invoke('GET', path, undefined, options) as Promise<T>,
    post: <T>(path: string, body?: unknown, options?: RequestOptions) => invoke('POST', path, body, options) as Promise<T>,
    patch: <T>(path: string, body?: unknown, options?: RequestOptions) => invoke('PATCH', path, body, options) as Promise<T>,
    put: <T>(path: string, body?: unknown, options?: RequestOptions) => invoke('PUT', path, body, options) as Promise<T>,
    del: <T = void>(path: string, options?: RequestOptions) => invoke('DELETE', path, undefined, options) as Promise<T>,
    upload: <T>(path: string, body: FormData, options?: RequestOptions) => invoke('UPLOAD', path, body, options) as Promise<T>,
    download: (path: string, options?: RequestOptions) => invoke('DOWNLOAD', path, undefined, options) as Promise<Blob>
  };
  return { calls, client };
}

const basePackage: AssessmentPackage = {
  id: 7, slug: 'paket-awal', name: 'Paket Awal', description: 'Deskripsi', price: 100_000,
  original_price: 150_000, duration_days: 30, cover_image_url: '/uploads/cover.webp', status: 'draft',
  created_at: '2026-12-20T10:00:00+07:00', updated_at: '2026-12-20T10:00:00+07:00'
};
const baseTryout: AssessmentTryout = {
  id: 4, slug: 'tryout-awal', title: 'Tryout Awal', description: 'Deskripsi', duration_minutes: 60,
  is_free: false, status: 'draft', created_at: '2026-12-20T10:00:00+07:00', updated_at: '2026-12-20T10:00:00+07:00'
};
const baseTryoutDetail: AssessmentTryoutDetail = {
  ...baseTryout,
  questions: [
    { id: 9, subtest: 'PU', type: 'single_choice', order_index: 0, status: 'ready' },
    { id: 2, subtest: 'Literasi', type: 'true_false', order_index: 1, status: 'draft' }
  ],
  subtests: [
    { id: 21, name: 'PU', duration_minutes: 30, order_index: 0, question_count: 1 },
    { id: 22, name: 'Literasi', duration_minutes: 30, order_index: 1, question_count: 1 }
  ]
};

describe('admin assessment form contract helpers', () => {
  test('tryout create is always a draft; updates distinguish omitted from explicit nullable clear', () => {
    const form = { ...tryoutForm(baseTryout), status: 'published' as const, description: '' };
    const payload = tryoutCreatePayload(form);
    expect(payload).toEqual({ slug: 'tryout-awal', title: 'Tryout Awal', description: null, is_free: false, status: 'draft' });
    expect(payload).not.toHaveProperty('duration_minutes');
    expect(tryoutForm()).not.toHaveProperty('duration_minutes');
    expect(tryoutUpdatePayload(tryoutForm(baseTryout), baseTryout)).toEqual({});
    expect(tryoutUpdatePayload(form, baseTryout)).toEqual({ description: null, status: 'published' });
    expect(tryoutUpdatePayload({ ...tryoutForm(baseTryout), title: 'Baru' }, { ...baseTryout, duration_minutes: 0 })).toEqual({ title: 'Baru' });
    expect(validateTryoutForm({ ...tryoutForm(), status: 'published' }, 0, true).status).toContain('draft');
    expect(validateTryoutForm({ ...tryoutForm(baseTryout), status: 'published' }, 1, false)).toEqual({});
    expect(validateTryoutForm({ ...tryoutForm(baseTryout), status: 'published' }, 0, false).status).toContain('ready');
    expect(baseTryoutDetail.questions.map((question) => question.status)).toEqual(['ready', 'draft']);
  });

  test('tryout form validation does not require duration and payloads never send it', () => {
    const complete = tryoutForm(baseTryout);
    expect(validateTryoutForm(complete, 0, true)).toEqual({});
    expect(validateTryoutForm(complete, 2, false)).toEqual({});
    expect(tryoutForm()).toEqual({ slug: '', title: '', description: '', status: 'draft', is_free: false });

    // Bentuk form lama yang masih membawa duration_minutes tetap valid dan field itu diabaikan.
    const legacy = { ...tryoutForm(baseTryout), duration_minutes: 'rusak' };
    expect(validateTryoutForm(legacy, 0, true)).toEqual({});
    expect(validateTryoutForm(legacy, 2, false)).toEqual({});
    expect(tryoutCreatePayload(legacy)).toEqual({
      slug: 'tryout-awal', title: 'Tryout Awal', description: 'Deskripsi', is_free: false, status: 'draft'
    });
    expect(tryoutCreatePayload(legacy)).not.toHaveProperty('duration_minutes');
    expect(tryoutUpdatePayload({ ...legacy, title: 'Baru' }, { ...baseTryout, duration_minutes: 15 })).toEqual({ title: 'Baru' });
    expect(tryoutUpdatePayload({ ...legacy, description: 'Baru' }, { ...baseTryout, subtests: baseTryoutDetail.subtests })).toEqual({ description: 'Baru' });
  });

  test('package price validation and exact create/update null semantics', () => {
    const form = packageForm(basePackage);
    expect(validatePackageForm(form)).toEqual({});
    expect(validatePackageForm({ ...form, price: '150001' }).original_price).toContain('minimal');
    expect(validatePackageForm({ ...form, price: '12.5' }).price).toContain('bilangan bulat');
    expect(packageUpdatePayload(form, basePackage)).toEqual({});
    const cleared = { ...form, description: '', original_price: '', cover_image_url: '' };
    expect(packageUpdatePayload(cleared, basePackage)).toEqual({ description: null, original_price: null, cover_image_url: null });
    expect(packageUpdatePayload({ ...form, price: '90000' }, basePackage)).toEqual({ price: 90000 });
    const legacy = { ...basePackage, slug: ' original-slug ', name: ' Original name ', cover_image_url: ' /uploads/legacy.png ' };
    expect(packageUpdatePayload({ ...packageForm(legacy), description: 'New description' }, legacy)).toEqual({ description: 'New description' });
    expect(packageCreatePayload({ ...form, description: '', original_price: '', cover_image_url: '' })).toEqual({
      slug: 'paket-awal', name: 'Paket Awal', description: null, price: 100000, original_price: null,
      duration_days: 30, cover_image_url: null, status: 'draft'
    });
  });

  test('ordered question move differs from unordered package membership set', () => {
    expect(moveQuestion([10, 20, 30], 1, -1)).toEqual([20, 10, 30]);
    expect(sameQuestionOrder([10, 20], [20, 10])).toBe(false);
    expect(sameQuestionOrder([10, 20], [10, 20])).toBe(true);
    expect(sameTryoutSet([1, 2], [2, 1])).toBe(true);
    expect(sameTryoutSet([1, 1], [1, 1])).toBe(false);
    expect(sameTryoutSet([1, 2], [1])).toBe(false);
  });

  test('reorder helper only accepts an exact permutation of owned question IDs', () => {
    expect(reorderQuestionIds([10, 20, 30], [30, 10, 20])).toEqual([30, 10, 20]);
    expect(reorderQuestionIds([10, 20, 30], [10, 20, 30])).toEqual([10, 20, 30]);
    expect(reorderQuestionIds([10, 20], [10, 30])).toBeNull();
    expect(reorderQuestionIds([10, 20], [10])).toBeNull();
    expect(reorderQuestionIds([10, 20], [10, 20, 30])).toBeNull();
    expect(reorderQuestionIds([10, 20], [10, 10])).toBeNull();
    expect(reorderQuestionIds([10, 10], [10, 10])).toBeNull();
  });

  test('question creation wrapper adds tryout_id outside the question metadata input', () => {
    const input: AdminQuestionInput = {
      subtest: 'Penalaran Umum', type: 'true_false', status: 'draft', stem: '<p>Pernyataan</p>',
      explanation: null, short_answer: null, options: []
    };
    expect(input).not.toHaveProperty('tryout_id');
    expect(questionCreateInputForTryout(12, input)).toEqual({ ...input, tryout_id: 12 });
    expect(input).not.toHaveProperty('tryout_id');
    for (const invalid of [0, -1, 1.5, Number.NaN]) {
      expect(() => questionCreateInputForTryout(invalid, input)).toThrow('Tryout tujuan tidak valid');
    }
  });

  test('lost rich content on create still closes editor and reloads list with a warning', () => {
    const createdLost = questionSaveFollowUp({ creating: true, savedId: 42, savedStatus: 'draft', richContentLost: true });
    expect(createdLost).toMatchObject({ closeEditor: true, updateEditingId: false, editorError: '' });
    expect(createdLost.notice).toContain('Soal #42 berhasil dibuat sebagai draft');
    expect(createdLost.notice).toContain('tidak mempertahankan sebagian blok Edra');
    expect(createdLost.notice).toContain('tombol Edit');

    const updatedLost = questionSaveFollowUp({ creating: false, savedId: 42, savedStatus: 'ready', richContentLost: true });
    expect(updatedLost).toMatchObject({ closeEditor: false, updateEditingId: true, notice: '' });
    expect(updatedLost.editorError).toContain('Draf editor tetap dibuka');

    const createdReady = questionSaveFollowUp({ creating: true, savedId: 7, savedStatus: 'ready', richContentLost: false });
    expect(createdReady).toMatchObject({ closeEditor: true, updateEditingId: true, editorError: '' });
    expect(createdReady.notice).toBe('Soal #7 berhasil disimpan sebagai ready di tryout ini.');

    const updatedDraft = questionSaveFollowUp({ creating: false, savedId: 7, savedStatus: 'draft', richContentLost: false });
    expect(updatedDraft).toMatchObject({ closeEditor: true, updateEditingId: true, editorError: '' });
    expect(updatedDraft.notice).toBe('Soal #7 berhasil disimpan sebagai draft di tryout ini.');
  });

  test('pagination, upload limits/MIME, and API-based upload preview URL', () => {
    expect(assessmentPagination(new URLSearchParams('page=3&per_page=50'))).toEqual({ page: 3, per_page: 50 });
    expect(assessmentPagination(new URLSearchParams('page=0&per_page=101'))).toEqual({ page: 1, per_page: 100 });
    expect(validateAssessmentImage({ type: 'image/webp', size: 5 * 1024 * 1024 })).toBeNull();
    expect(validateAssessmentImage({ type: 'image/gif', size: 20 })).toContain('JPEG');
    expect(validateAssessmentImage({ type: 'image/png', size: 5 * 1024 * 1024 + 1 })).toContain('5 MiB');
    expect(resolveAssessmentImage('/uploads/cover.webp', 'http://localhost:8080')).toBe('http://localhost:8080/uploads/cover.webp');
    expect(resolveAssessmentImage('javascript:alert(1)', 'http://localhost:8080')).toBeNull();
    expect(resolveAssessmentImage('/uploads/../secret.png', 'http://localhost:8080')).toBeNull();
  });

  test('server validation/conflict errors remain visible with field details', () => {
    const invalid = new ApiError(422, 'VALIDATION_ERROR', 'invalid', [{ field: 'price', message: 'must be >= 0' }]);
    expect(assessmentError(invalid)).toContain('price: must be >= 0');
    expect(assessmentError(new ApiError(409, 'CONFLICT', 'slug duplicate'), 'package')).toContain('order atau entitlement');
    expect(assessmentError(new ApiError(409, 'CONFLICT', 'slug duplicate'))).toContain('slug sudah digunakan');
    expect(assessmentError(new ApiError(409, 'TRYOUT_PUBLISHED', 'Subtest tryout published tidak dapat diubah'))).toContain('tidak dapat diubah');
  });

  test('subtest rows: trim, unique, duration bounds, total sync, and draft-only editing', () => {
    const rows = subtestRowsFromDetail(baseTryoutDetail.subtests);
    expect(rows).toEqual([
      { key: 'existing-21', name: 'PU', duration_minutes: '30' },
      { key: 'existing-22', name: 'Literasi', duration_minutes: '30' }
    ]);
    expect(subtestRowsEqual(rows, baseTryoutDetail.subtests)).toBe(true);
    expect(subtestRowsEqual([{ key: 'a', name: 'PU', duration_minutes: '30' }], baseTryoutDetail.subtests)).toBe(false);

    const valid = validateSubtestRows([
      { key: 'a', name: '  PU  ', duration_minutes: '20' },
      { key: 'b', name: 'Literasi', duration_minutes: '15' }
    ]);
    expect(valid.errors).toEqual({});
    expect(valid.payload).toEqual([
      { name: 'PU', duration_minutes: 20 },
      { name: 'Literasi', duration_minutes: 15 }
    ]);
    expect(valid.totalDuration).toBe(35);
    expect(subtestRowsTotalDuration(rows)).toBe(60);
    expect(subtestRowsTotalDuration([{ key: 'x', name: 'PU', duration_minutes: '0' }])).toBeNull();

    const emptyDraft = validateSubtestRows([]);
    expect(emptyDraft.errors).toEqual({});
    expect(emptyDraft.payload).toEqual([]);
    expect(emptyDraft.totalDuration).toBe(0);

    const published = validateSubtestRows([], { published: true });
    expect(published.payload).toBeNull();
    expect(published.errors.form).toContain('draft');

    const invalid = validateSubtestRows([
      { key: 'a', name: '   ', duration_minutes: '0' },
      { key: 'b', name: 'PU', duration_minutes: '10' },
      { key: 'c', name: 'PU', duration_minutes: '1.5' },
      { key: 'd', name: 'x'.repeat(101), duration_minutes: '90' }
    ]);
    expect(invalid.payload).toBeNull();
    expect(invalid.errors['row-0-name']).toContain('wajib');
    expect(invalid.errors['row-0-duration']).toContain('bilangan bulat');
    expect(invalid.errors['row-2-name']).toContain('duplikat');
    expect(invalid.errors['row-2-duration']).toContain('bilangan bulat');
    expect(invalid.errors['row-3-name']).toContain('100');
    // Backend membolehkan nama yang hanya beda kapitalisasi (case-sensitive).
    expect(validateSubtestRows([
      { key: 'a', name: 'pu', duration_minutes: '5' },
      { key: 'b', name: 'PU', duration_minutes: '5' }
    ]).errors).toEqual({});
    expect(validateSubtestRows(Array.from({ length: 51 }, (_, index) => ({
      key: String(index), name: `S${index}`, duration_minutes: '1'
    }))).errors.form).toContain('50');
  });

  test('subtest name limit counts Unicode code points like backend runes', () => {
    const emoji100 = '😀'.repeat(100);
    expect(emoji100.length).toBe(200); // UTF-16 length > 100, code point length = 100
    const valid = validateSubtestRows([{ key: 'a', name: emoji100, duration_minutes: '5' }]);
    expect(valid.errors).toEqual({});
    expect(valid.payload).toEqual([{ name: emoji100, duration_minutes: 5 }]);

    const over = validateSubtestRows([{ key: 'a', name: `${emoji100}😀`, duration_minutes: '5' }]);
    expect(over.payload).toBeNull();
    expect(over.errors['row-0-name']).toContain('100');

    const ascii100 = validateSubtestRows([{ key: 'a', name: 'x'.repeat(100), duration_minutes: '5' }]);
    expect(ascii100.errors).toEqual({});
  });

  test('subtest editing is blocked while importer is running or tryout is locked', () => {
    const editable = { published: false, savingSubtests: false, deletingTryout: false, importerImporting: false };
    expect(canEditSubtestRows(editable)).toBe(true);
    expect(canEditSubtestRows({ ...editable, importerImporting: true })).toBe(false);
    expect(canEditSubtestRows({ ...editable, published: true })).toBe(false);
    expect(canEditSubtestRows({ ...editable, savingSubtests: true })).toBe(false);
    expect(canEditSubtestRows({ ...editable, deletingTryout: true })).toBe(false);

    const page = readFileSync('src/routes/(admin)/admin/tryouts/[id]/+page.svelte', 'utf8');
    expect(page).toContain(
      "disabled={savingSubtests || deletingTryout || importerImporting || tryout.status === 'published'} class=\"space-y-3\""
    );
    expect(page).toContain('if (!tryout || savingSubtests || deletingTryout || importerImporting) return;');
    expect(page).toContain('if (!canEditSubtestsNow()) return;');
  });

  test('admin tryout UI has no manual duration field and shows derived duration from subtests', () => {
    const createPage = readFileSync('src/routes/(admin)/admin/tryouts/+page.svelte', 'utf8');
    expect(createPage).not.toContain('Durasi awal (menit)');
    expect(createPage).not.toContain('durasi awal');
    expect(createPage).not.toContain('tryout-duration_minutes');
    expect(createPage).not.toContain('draft.duration_minutes');
    expect(createPage).toContain('Durasi total dihitung otomatis dari durasi subtes.');
    expect(createPage).toContain('Status *');
    expect(createPage).toContain('Tryout gratis');

    const detailPage = readFileSync('src/routes/(admin)/admin/tryouts/[id]/+page.svelte', 'utf8');
    expect(detailPage).not.toContain('Durasi awal (menit)');
    expect(detailPage).not.toContain('durasi awal');
    expect(detailPage).not.toContain('tryout-duration_minutes');
    expect(detailPage).not.toContain('draft.duration_minutes');
    expect(detailPage).not.toContain('Durasi total (menit)');
    expect(detailPage).toContain('Dihitung otomatis dari jumlah durasi subtes.');
    expect(detailPage.match(/Dihitung otomatis/g)).toHaveLength(1);
    expect(detailPage).toContain("'Belum diatur'");
    expect(detailPage).toContain('tryoutUpdatePayload(draft, tryout)');
  });

  test('tryout settings are compact summary cards whose full editors live in exclusive dialogs', () => {
    const page = readFileSync('src/routes/(admin)/admin/tryouts/[id]/+page.svelte', 'utf8');
    expect(page).toContain("import AssessmentDialog from '#lib/admin/assessments/AssessmentDialog.svelte';");
    expect(page).toContain("let activeDialog = $state<'subtests' | 'details' | null>(null);");
    expect(page).toContain('aria-labelledby="tryout-subtests-heading"');
    expect(page).toContain('aria-labelledby="tryout-detail-heading"');
    expect(page).toContain('title="Subtes & durasi"');
    expect(page).toContain('title="Detail & publikasi tryout"');
    expect(page.match(/<AssessmentDialog /g)).toHaveLength(2);
    expect(page).toContain("{:else if tryout && activeDialog === 'details'}");
    expect(page).toContain('onclick={openSubtestsDialog}');
    expect(page).toContain('onclick={openDetailsDialog}');
    expect(page).toContain('disabled={dialogOpenBlocked}');
    expect(page).toContain('onclose={closeSubtestsDialog}');
    expect(page).toContain('onclose={closeDetailsDialog}');
    expect(page).toContain('if (subtestRowsDirty && !window.confirm(');
    expect(page).toContain('if (metaDraftDirty && !window.confirm(');
    expect(page).toContain('resetSubtestDraft();');
    expect(page).toContain('resetMetaDraft();');

    const subtestsDialogStart = page.indexOf('<AssessmentDialog title="Subtes & durasi"');
    const detailDialogStart = page.indexOf('<AssessmentDialog title="Detail & publikasi tryout"');
    const detailDialogEnd = page.indexOf('</AssessmentDialog>', detailDialogStart);
    const subtestsDialogEnd = page.indexOf('</AssessmentDialog>', subtestsDialogStart);
    const subtestFieldset = page.indexOf("disabled={savingSubtests || deletingTryout || importerImporting || tryout.status === 'published'} class=\"space-y-3\"");
    const detailForm = page.indexOf('<form onsubmit={saveDetails}');
    expect(subtestFieldset).toBeGreaterThan(subtestsDialogStart);
    expect(subtestFieldset).toBeLessThan(subtestsDialogEnd);
    expect(detailForm).toBeGreaterThan(detailDialogStart);
    expect(detailForm).toBeLessThan(detailDialogEnd);
    expect(page.match(/<form onsubmit=\{saveDetails\}/g)).toHaveLength(1);

    const publishedStart = page.indexOf('{#if tryoutPublished}');
    const publishedList = page.indexOf('Daftar subtes (hanya baca)', publishedStart);
    const draftStart = page.indexOf('{:else}', publishedList);
    const publishedBranch = page.slice(publishedStart, draftStart);
    expect(publishedList).toBeGreaterThan(publishedStart);
    expect(draftStart).toBeGreaterThan(publishedList);
    expect(publishedBranch).toContain('Daftar subtes (hanya baca)');
    expect(publishedBranch).toContain('Total durasi:');
    expect(publishedBranch).not.toContain('<input');
    expect(publishedBranch).not.toContain('<button');
  });

  test('admin duration label treats zero/negative as not configured; dashboard formats duration', () => {
    expect(tryoutDurationLabel(0)).toBe('Belum diatur');
    expect(tryoutDurationLabel(-5)).toBe('Belum diatur');
    expect(tryoutDurationLabel(Number.NaN)).toBe('Belum diatur');
    expect(tryoutDurationLabel(35)).toBe('35 menit');
    const dashboard = readFileSync('src/routes/(user)/dashboard/+page.svelte', 'utf8');
    expect(dashboard).not.toContain('{tryout.duration_minutes} menit');
    expect(dashboard).toContain('formatTryoutDuration(tryout.duration_minutes)');
  });

  test('publish blockers detect missing subtests, unregistered labels, empty subtests, and drafts', () => {
    expect(tryoutPublishBlockers([], [])).toEqual([
      'Belum ada subtes terkonfigurasi.',
      'Belum ada soal pada tryout.'
    ]);
    expect(tryoutPublishBlockers(baseTryoutDetail.questions, baseTryoutDetail.subtests)).toEqual([
      'Masih ada soal draft; semua soal harus ready.'
    ]);
    const blockers = tryoutPublishBlockers(
      [
        { subtest: 'PU', status: 'ready' },
        { subtest: 'Lama', status: 'ready' }
      ],
      [{ name: 'PU' }, { name: 'Literasi' }]
    );
    expect(blockers).toContain('Soal memakai subtes tidak terdaftar: Lama.');
    expect(blockers).toContain('Subtes “Literasi” belum memiliki soal.');
    expect(blockers.join(' ')).not.toContain('draft');
  });
});

describe('admin bulk question status helpers', () => {
  const questions = [
    { id: 11, status: 'ready' as const },
    { id: 12, status: 'draft' as const },
    { id: 13, status: 'ready' as const },
    { id: 14, status: 'draft' as const }
  ];

  test('targets only questions whose status differs, preserving list order', () => {
    expect(bulkQuestionStatusTargets(questions, 'ready')).toEqual([12, 14]);
    expect(bulkQuestionStatusTargets(questions, 'draft')).toEqual([11, 13]);
    expect(bulkQuestionStatusTargets([{ id: 1, status: 'ready' }], 'ready')).toEqual([]);
    expect(bulkQuestionStatusTargets([], 'draft')).toEqual([]);
  });

  test('no-op when every question already matches the target makes no API calls or progress events', async () => {
    const calls: number[] = [];
    const progress: unknown[] = [];
    const result = await bulkUpdateQuestionStatus(
      [{ id: 1, status: 'ready' }, { id: 2, status: 'ready' }],
      'ready',
      async (id) => { calls.push(id); },
      { onProgress: (event) => progress.push(event) }
    );
    expect(calls).toEqual([]);
    expect(progress).toEqual([]);
    expect(result).toEqual({
      target: 'ready', total: 0, succeededIds: [], failures: [], skippedIds: [], stoppedEarly: false
    });
    expect(bulkQuestionStatusNotice(result)).toBe('Tidak ada soal yang ditandai siap.');
    expect(bulkQuestionStatusNoopNotice('ready')).toBe('Semua soal sudah berstatus siap.');
    expect(bulkQuestionStatusNoopNotice('draft')).toBe('Semua soal sudah berstatus draft.');
  });

  test('updates sequentially, sends status-only payloads, and reports progress', async () => {
    const calls: Array<{ id: number; input: Record<string, unknown> }> = [];
    const progress: unknown[] = [];
    let active = 0;
    let maxActive = 0;
    const result = await bulkUpdateQuestionStatus(questions, 'ready', async (id, input) => {
      active += 1;
      maxActive = Math.max(maxActive, active);
      calls.push({ id, input: { ...input } });
      await new Promise((resolve) => setTimeout(resolve, 1));
      active -= 1;
      return { id };
    }, { onProgress: (event) => progress.push(event) });
    expect(calls).toEqual([
      { id: 12, input: { status: 'ready' } },
      { id: 14, input: { status: 'ready' } }
    ]);
    expect(calls.every((call) => Object.keys(call.input).join(',') === 'status')).toBe(true);
    expect(maxActive).toBe(1);
    expect(progress).toEqual([
      { completed: 1, total: 2, id: 12 },
      { completed: 2, total: 2, id: 14 }
    ]);
    expect(result).toEqual({
      target: 'ready', total: 2, succeededIds: [12, 14], failures: [], skippedIds: [], stoppedEarly: false
    });
    expect(bulkQuestionStatusNotice(result)).toBe('2 soal ditandai siap.');
    expect(bulkQuestionStatusConfirm('ready', 2)).toBe('Tandai 2 soal draft sebagai siap? Soal yang belum valid tetap draft.');
    expect(bulkQuestionStatusConfirm('draft', 3)).toBe('Tandai 3 soal ready sebagai draft?');
  });

  test('continues past 422/409 failures, leaves failed questions untouched, and summarizes IDs with reasons', async () => {
    const attempted: number[] = [];
    const result = await bulkUpdateQuestionStatus(
      [
        { id: 190, status: 'draft' },
        { id: 191, status: 'draft' },
        { id: 194, status: 'draft' },
        { id: 195, status: 'draft' }
      ],
      'ready',
      async (id) => {
        attempted.push(id);
        if (id === 191) throw new ApiError(422, 'VALIDATION_ERROR', 'Kunci jawaban belum valid');
        if (id === 195) throw new ApiError(409, 'TRYOUT_PUBLISHED', 'Tryout sudah dipublikasikan');
        return { id, status: 'ready' };
      }
    );
    expect(attempted).toEqual([190, 191, 194, 195]);
    expect(result.succeededIds).toEqual([190, 194]);
    expect(result.failures).toEqual([
      { id: 191, message: 'Kunci jawaban belum valid', status: 422, fatal: false },
      { id: 195, message: 'Tryout sudah dipublikasikan', status: 409, fatal: false }
    ]);
    expect(result.skippedIds).toEqual([]);
    expect(result.stoppedEarly).toBe(false);
    expect(bulkQuestionStatusNotice(result)).toBe(
      '2 soal ditandai siap. 2 tetap draft: #191, #195. Alasan: #191: Kunci jawaban belum valid; #195: Tryout sudah dipublikasikan.'
    );
  });

  test('stops after fatal auth/network/5xx errors and reports partial success plus skipped questions', async () => {
    for (const fatalError of [
      new ApiError(401, 'UNAUTHORIZED'),
      new ApiError(403, 'FORBIDDEN'),
      new ApiError(500, 'INTERNAL_ERROR'),
      new ApiError(0, 'NETWORK_ERROR'),
      new Error('unexpected transport failure')
    ]) {
      const attempted: number[] = [];
      const result = await bulkUpdateQuestionStatus(
        [{ id: 1, status: 'draft' }, { id: 2, status: 'draft' }, { id: 3, status: 'draft' }, { id: 4, status: 'draft' }],
        'ready',
        async (id) => {
          attempted.push(id);
          if (id === 2) throw fatalError;
          return { id };
        }
      );
      expect(attempted).toEqual([1, 2]);
      expect(result.succeededIds).toEqual([1]);
      expect(result.skippedIds).toEqual([3, 4]);
      expect(result.stoppedEarly).toBe(true);
      expect(result.failures).toHaveLength(1);
      expect(result.failures[0]).toMatchObject({ id: 2, fatal: true });
      const notice = bulkQuestionStatusNotice(result);
      expect(notice).toContain('1 soal ditandai siap.');
      expect(notice).toContain('1 tetap draft: #2.');
      expect(notice).toContain('2 soal belum diproses karena proses dihentikan.');
      expect(notice).toContain('Alasan: #2: ');
    }
    expect(bulkQuestionFailure(new ApiError(401, 'UNAUTHORIZED'), 9).message).toContain('Sesi admin berakhir');
    expect(bulkQuestionFailure(new ApiError(0, 'NETWORK_ERROR'), 9).message).toContain('Koneksi bermasalah');
    expect(bulkQuestionFailure(new ApiError(429, 'TOO_MANY_REQUESTS'), 9)).toMatchObject({ fatal: true });
    expect(bulkQuestionFailure(new ApiError(404, 'NOT_FOUND', 'Soal tidak ditemukan'), 9)).toMatchObject({
      fatal: false, message: 'Soal tidak ditemukan'
    });
  });

  test('draft bulk skips ready-matching targets, sends status draft, and reports ready questions left behind', async () => {
    const calls: Array<{ id: number; status: string }> = [];
    const result = await bulkUpdateQuestionStatus(
      [{ id: 5, status: 'ready' }, { id: 6, status: 'draft' }, { id: 7, status: 'ready' }],
      'draft',
      async (id, input) => {
        calls.push({ id, status: input.status });
        if (id === 7) throw new ApiError(409, 'TRYOUT_PUBLISHED', 'Tryout published');
        return { id };
      }
    );
    expect(calls).toEqual([{ id: 5, status: 'draft' }, { id: 7, status: 'draft' }]);
    expect(result.succeededIds).toEqual([5]);
    expect(result.failures.map((failure) => failure.id)).toEqual([7]);
    expect(bulkQuestionStatusNotice(result)).toBe(
      '1 soal dikembalikan ke draft. 1 tetap ready: #7. Alasan: #7: Tryout published.'
    );
  });

  test('notice truncates long ID lists and reasons deterministically', () => {
    const failures = Array.from({ length: 12 }, (_, index) => ({
      id: 100 + index,
      message: `R${index} ${'x'.repeat(120)}`,
      status: 422,
      fatal: false
    }));
    const notice = bulkQuestionStatusNotice({
      target: 'ready', total: 12, succeededIds: [], failures, skippedIds: [], stoppedEarly: false
    });
    expect(notice).toContain('Tidak ada soal yang ditandai siap.');
    expect(notice).toContain('12 tetap draft: #100, #101, #102, #103, #104, #105, #106, #107, #108, #109, +2 lainnya.');
    expect(notice).toContain('Alasan: #100: R0 ');
    expect(notice).toContain('…; +9 lainnya.');
    expect(notice).not.toContain('#110:');
    expect(notice.length).toBeLessThan(450);
  });

  test('tryout detail page wires bulk buttons, guards, progress live region, and confirmation', () => {
    const page = readFileSync('src/routes/(admin)/admin/tryouts/[id]/+page.svelte', 'utf8');
    expect(page).toContain('bulkUpdateQuestionStatus,');
    expect(page).toContain('Tandai semua siap');
    expect(page).toContain('Tandai semua draft');
    expect(page).toContain("onclick={() => void runBulkStatus('ready')}");
    expect(page).toContain("onclick={() => void runBulkStatus('draft')}");
    expect(page).toContain('disabled={bulkReadyDisabled}');
    expect(page).toContain('disabled={bulkDraftDisabled}');
    expect(page).toContain('const bulkReadyDisabled = $derived(bulkStatusBlocked || draftCount === 0);');
    expect(page).toContain('const bulkDraftDisabled = $derived(bulkStatusBlocked || tryoutPublished || readyCount === 0);');
    expect(page).toContain('Memproses {bulkProgress.completed}/{bulkProgress.total}…');
    expect(page).toContain('role="status" aria-live="polite" aria-atomic="true"');
    expect(page).toContain('window.confirm(bulkQuestionStatusConfirm(target, targets.length))');
    expect(page).toContain('updateAdminQuestion(id, input)');
    expect(page).toContain('await reloadAfter(bulkQuestionStatusNotice(result));');
    expect(page).toContain('if (!tryout || bulkTarget !== null || bulkStatusBlocked) return;');
    expect(page).toContain("if (target === 'draft' && tryout.status === 'published')");
    expect(page).not.toContain('{@html');
    const questionsHeading = page.indexOf('id="tryout-questions-heading"');
    const readyButton = page.indexOf('Tandai semua siap');
    const draftButton = page.indexOf('Tandai semua draft');
    const firstQuestionItem = page.indexOf('{#each displayQuestions as question, index (question.id)}');
    expect(readyButton).toBeGreaterThan(questionsHeading);
    expect(draftButton).toBeGreaterThan(readyButton);
    expect(draftButton).toBeLessThan(firstQuestionItem);
  });
});

describe('admin assessment API wrappers', () => {
  test('uses exact list filters, CRUD paths, and reorder/tryout relation payloads', async () => {
    const { client, calls } = stubClient((call) => { if (call.method === 'GET' && call.path.endsWith('/questions')) throw new ApiError(422, 'VALIDATION_ERROR', 'bad filter'); return {}; });
    await listAssessmentTryouts({ status: 'draft', page: 2, per_page: 10 }, client);
    await createAssessmentTryout({ slug: 'draft', title: 'Draft', is_free: true, status: 'draft' }, client);
    await getAssessmentTryout(4, client);
    await updateAssessmentTryout(4, { description: null }, client);
    await reorderAssessmentQuestions(4, [9, 2], client);
    await replaceAssessmentSubtests(4, [{ name: 'PU', duration_minutes: 20 }, { name: 'Literasi', duration_minutes: 15 }], client);
    await deleteAssessmentTryout(4, client);
    await listAssessmentPackages({ status: 'archived', page: 3, per_page: 20 }, client);
    await createAssessmentPackage({ slug: 'paket', name: 'Paket', price: 0, original_price: null, duration_days: 0, status: 'draft' }, client);
    await getAssessmentPackage(7, client);
    await updateAssessmentPackage(7, { cover_image_url: null }, client);
    await replaceAssessmentTryouts(7, [12, 3], client);
    await deleteAssessmentPackage(7, client);
    expect(calls).toEqual([
      { method: 'GET', path: '/v1/admin/tryouts', body: undefined, options: { query: { status: 'draft', page: 2, per_page: 10 } } },
      { method: 'POST', path: '/v1/admin/tryouts', body: { slug: 'draft', title: 'Draft', is_free: true, status: 'draft' }, options: undefined },
      { method: 'GET', path: '/v1/admin/tryouts/4', body: undefined, options: undefined },
      { method: 'PATCH', path: '/v1/admin/tryouts/4', body: { description: null }, options: undefined },
      { method: 'PUT', path: '/v1/admin/tryouts/4/questions', body: { question_ids: [9, 2] }, options: undefined },
      { method: 'PUT', path: '/v1/admin/tryouts/4/subtests', body: { subtests: [{ name: 'PU', duration_minutes: 20 }, { name: 'Literasi', duration_minutes: 15 }] }, options: undefined },
      { method: 'DELETE', path: '/v1/admin/tryouts/4', body: undefined, options: undefined },
      { method: 'GET', path: '/v1/admin/packages', body: undefined, options: { query: { status: 'archived', page: 3, per_page: 20 } } },
      { method: 'POST', path: '/v1/admin/packages', body: { slug: 'paket', name: 'Paket', price: 0, original_price: null, duration_days: 0, status: 'draft' }, options: undefined },
      { method: 'GET', path: '/v1/admin/packages/7', body: undefined, options: undefined },
      { method: 'PATCH', path: '/v1/admin/packages/7', body: { cover_image_url: null }, options: undefined },
      { method: 'PUT', path: '/v1/admin/packages/7/tryouts', body: { tryout_ids: [12, 3] }, options: undefined },
      { method: 'DELETE', path: '/v1/admin/packages/7', body: undefined, options: undefined }
    ]);
    await expect(listAssessmentQuestions(12, { subtest: 'PU', type: 'multi_choice', q: 'needle', page: 2, per_page: 10 }, client)).rejects.toMatchObject({ status: 422, code: 'VALIDATION_ERROR' });
    expect(calls.at(-1)).toEqual({ method: 'GET', path: '/v1/admin/questions', body: undefined, options: { query: { tryout_id: 12, subtest: 'PU', type: 'multi_choice', q: 'needle', page: 2, per_page: 10 } } });
  });

  test('cover upload uses the shared multipart wrapper and exact endpoint', async () => {
    const { client, calls } = stubClient(() => ({ url: '/uploads/generated.webp', filename: 'generated.webp', size: 123, mime: 'image/webp' }));
    const file = new File([new Uint8Array([1, 2])], 'cover.webp', { type: 'image/webp' });
    await uploadAssessmentCover(file, client);
    const form = calls[0].body as FormData;
    expect(calls[0].method).toBe('UPLOAD');
    expect(calls[0].path).toBe('/v1/admin/uploads');
    expect(form.get('file')).toMatchObject({ name: 'cover.webp', type: 'image/webp' });
    expect(calls[0].options).toBeUndefined();
  });

  test('subtest replace wrapper sends strict body and omits extra fields', async () => {
    const { client, calls } = stubClient(() => baseTryoutDetail);
    const input = [{ name: ' PU ', duration_minutes: 25, extra: 'ignored' }] as never;
    expect(await replaceAssessmentSubtests(4, input, client)).toEqual(baseTryoutDetail);
    expect(calls[0]).toEqual({
      method: 'PUT',
      path: '/v1/admin/tryouts/4/subtests',
      body: { subtests: [{ name: ' PU ', duration_minutes: 25 }] },
      options: undefined
    });
    await replaceAssessmentSubtests(4, [], client);
    expect(calls[1].body).toEqual({ subtests: [] });
    const failure = new ApiError(409, 'TRYOUT_PUBLISHED', 'Subtest tryout published tidak dapat diubah');
    const failing = stubClient(() => { throw failure; });
    await expect(replaceAssessmentSubtests(4, [], failing.client)).rejects.toBe(failure);
  });

  test.each([404, 409, 422])('mutation preserves HTTP %i errors for context-specific feedback', async (status) => {
    const failure = new ApiError(status, status === 404 ? 'NOT_FOUND' : status === 409 ? 'CONFLICT' : 'VALIDATION_ERROR', 'Server assessment error');
    const { client } = stubClient(() => { throw failure; });
    await expect(updateAssessmentTryout(9, { status: 'published' }, client)).rejects.toBe(failure);
    await expect(replaceAssessmentTryouts(7, [], client)).rejects.toBe(failure);
    await expect(deleteAssessmentPackage(7, client)).rejects.toBe(failure);
  });
});
