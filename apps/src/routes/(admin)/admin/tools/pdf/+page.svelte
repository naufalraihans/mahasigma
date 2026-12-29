<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import {
    Activity,
    Check,
    ChevronDown,
    CircleAlert,
    Copy,
    Download,
    FileText,
    FileUp,
    LoaderCircle,
    RefreshCw,
    Save,
    Settings,
    Trash2
  } from 'lucide-svelte';
  import {
    deletePdfJob,
    downloadPdfJobZip,
    getPdfJob,
    getPdfToolSettings,
    listPdfJobs,
    testPdfToolSettings,
    updatePdfJobMarkdown,
    updatePdfToolSettings,
    uploadPdfJob
  } from '#lib/api/endpoints/pdf-tools.ts';
  import { ApiError } from '#lib/api/errors.ts';
  import type {
    PdfJobAsset,
    PdfJobDetail,
    PdfJobSummary,
    PdfToolSettings
  } from '#lib/api/types/pdf-tools.ts';
  import AssessmentDialog from '#lib/admin/assessments/AssessmentDialog.svelte';
  import '#lib/admin/assessments/assessments.css';
  import PdfAssetThumbnail from '#lib/admin/components/PdfAssetThumbnail.svelte';
  import {
    PDF_JOBS_PER_PAGE,
    PDF_MARKDOWN_MAX_BYTES,
    PDF_POLL_INTERVAL_MS,
    PDF_VALIDATION_DEBOUNCE_MS,
    hasActivePdfJobs,
    isPdfJobActive,
    isPdfJobTerminal,
    pdfAssetImageUrls,
    pdfElapsedLabel,
    pdfFormatBytes,
    pdfJobProgressLabel,
    pdfJobProgressPercent,
    pdfJobStageLabel,
    pdfJobStatusLabel,
    pdfJobSummaryFromDetail,
    pdfMarkdownByteLength,
    pdfMarkdownValidation,
    pdfResultMetrics,
    pdfResultNotes,
    pdfSettingsApiKeyHint,
    pdfSettingsErrorDetails,
    pdfSettingsForm,
    pdfSettingsKeyWarning,
    pdfSettingsSourceLabel,
    pdfSettingsSourceNote,
    pdfSettingsStatusLabel,
    pdfTestResultView,
    pdfToolsError,
    pdfUploadFileError,
    validatePdfSettingsForm,
    type PdfMarkdownValidation,
    type PdfSettingsFieldErrors,
    type PdfSettingsFormValues,
    type PdfTestResultView
  } from '#lib/admin/pdf-tools/helpers.ts';
  import { parseQuestionMarkdown } from '#lib/question/markdown-import.ts';
  import Button from '#lib/shared/components/Button.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import NoticeBanner from '#lib/shared/components/NoticeBanner.svelte';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';

  const MAX_BYTES_LABEL = PDF_MARKDOWN_MAX_BYTES.toLocaleString('id-ID');

  let jobs = $state<PdfJobSummary[]>([]);
  let listLoading = $state(true);
  let listRefreshing = $state(false);
  let listError = $state('');
  let unavailable = $state(false);
  let unavailableMessage = $state('');

  let selectedId = $state<number | null>(null);
  let detail = $state<PdfJobDetail | null>(null);
  let detailLoading = $state(false);
  let detailError = $state('');

  let markdownBase = $state('');
  let markdownDraft = $state('');
  let saving = $state(false);
  let saveError = $state('');
  let saveNotice = $state('');

  let actionError = $state('');
  let downloadBusy = $state(false);
  let deletingJobId = $state<number | null>(null);
  let copiedAssetName = $state('');

  let uploadFile = $state<File | null>(null);
  let uploadError = $state('');
  let uploadProviderBlocked = $state(false);
  let uploading = $state(false);
  let fileInput: HTMLInputElement | undefined = $state();

  let settings = $state<PdfToolSettings | null>(null);
  let settingsLoading = $state(true);
  let settingsError = $state('');
  let settingsDialogOpen = $state(false);
  let settingsLoadBusy = $state(false);
  let settingsForm = $state<PdfSettingsFormValues>(pdfSettingsForm(null));
  let settingsFieldErrors = $state<PdfSettingsFieldErrors>({});
  let settingsFormError = $state('');
  let settingsDialogNotice = $state('');
  let settingsSavedNotice = $state('');
  let settingsSaving = $state(false);
  let settingsTesting = $state(false);
  let settingsTestResult = $state<PdfTestResultView | null>(null);

  let previewsOpen = $state(false);
  let validationResult = $state<PdfMarkdownValidation | null>(null);
  let validationRunning = $state(false);

  let pollTimer: ReturnType<typeof setTimeout> | null = null;
  let copiedTimer: ReturnType<typeof setTimeout> | null = null;
  let detailSeq = 0;
  let listSeq = 0;
  let settingsSeq = 0;
  let settingsTestSeq = 0;
  let validationSeq = 0;
  let destroyed = false;

  const markdownDirty = $derived(
    detail?.status === 'succeeded' && markdownDraft !== markdownBase
  );
  const markdownBytes = $derived(pdfMarkdownByteLength(markdownDraft));
  const markdownTooLarge = $derived(markdownBytes > PDF_MARKDOWN_MAX_BYTES);
  const saveDisabled = $derived(!markdownDirty || saving || markdownTooLarge);
  const downloadDisabled = $derived(
    !detail ||
      detail.status !== 'succeeded' ||
      markdownDirty ||
      saving ||
      downloadBusy ||
      markdownTooLarge
  );
  const stageLabel = $derived(
    detail
      ? pdfJobStageLabel(detail.stage ?? (detail.status === 'queued' ? 'queued' : 'starting'))
      : ''
  );
  const progressPercent = $derived(pdfJobProgressPercent(detail?.current, detail?.total));
  const progressLabel = $derived(pdfJobProgressLabel(detail?.current, detail?.total));
  const activeElapsed = $derived(
    detail && isPdfJobActive(detail.status)
      ? pdfElapsedLabel(detail.started_at ?? detail.created_at)
      : ''
  );
  const resultMetrics = $derived(pdfResultMetrics(detail?.result_summary));
  const resultNotes = $derived(pdfResultNotes(detail?.result_summary));
  const figures = $derived(detail?.assets.filter((asset) => asset.kind === 'figure') ?? []);
  const previews = $derived(detail?.assets.filter((asset) => asset.kind === 'preview') ?? []);
  const otherAssets = $derived(detail?.assets.filter((asset) => asset.kind === 'other') ?? []);

  function statusBadgeClass(status: string): string {
    switch (status) {
      case 'queued':
        return 'bg-amber-50 text-amber-800';
      case 'running':
        return 'bg-sky-50 text-sky-800';
      case 'succeeded':
        return 'bg-emerald-50 text-emerald-800';
      case 'failed':
        return 'bg-rose-50 text-rose-800';
      default:
        return 'bg-slate-100 text-slate-700';
    }
  }

  // Validasi sintaks memakai parser importer yang sama dengan halaman tryout,
  // di-debounce agar mengetik Markdown panjang tetap responsif.
  $effect(() => {
    const source = markdownDraft;
    const editable = detail?.status === 'succeeded';
    const assets = detail?.status === 'succeeded' ? detail.assets : [];
    const seq = ++validationSeq;
    if (!editable) {
      validationResult = null;
      validationRunning = false;
      return;
    }
    validationRunning = true;
    const timer = setTimeout(() => {
      if (destroyed || seq !== validationSeq) return;
      try {
        const parsed = parseQuestionMarkdown(source, { imageUrls: pdfAssetImageUrls(assets) });
        validationResult = pdfMarkdownValidation(parsed);
      } catch (error) {
        validationResult = {
          tone: 'error',
          label: 'Markdown gagal divalidasi.',
          details: [error instanceof Error ? error.message : 'Kesalahan tidak diketahui.'],
          moreCount: 0
        };
      } finally {
        if (seq === validationSeq) validationRunning = false;
      }
    }, PDF_VALIDATION_DEBOUNCE_MS);
    return () => clearTimeout(timer);
  });

  function hasActiveWork(): boolean {
    return hasActivePdfJobs(jobs) || (detail !== null && isPdfJobActive(detail.status));
  }

  function clearPollTimer(): void {
    if (pollTimer !== null) {
      clearTimeout(pollTimer);
      pollTimer = null;
    }
  }

  function maybeStartPolling(): void {
    if (destroyed || unavailable || pollTimer !== null || !hasActiveWork()) return;
    pollTimer = setTimeout(() => {
      pollTimer = null;
      void pollTick();
    }, PDF_POLL_INTERVAL_MS);
  }

  async function pollTick(): Promise<void> {
    if (destroyed || unavailable) return;
    try {
      if (!listRefreshing && !listLoading && deletingJobId === null && !uploading) {
        await fetchJobs('poll');
      }
      if (destroyed || unavailable) return;
      const id = selectedId;
      if (id !== null && !detailLoading) {
        const summary = jobs.find((job) => job.id === id);
        const missingDetail = !detail || detail.id !== id;
        const summaryChanged =
          summary !== undefined &&
          detail !== null &&
          (summary.updated_at !== detail.updated_at || summary.status !== detail.status);
        const detailActive = detail !== null && isPdfJobActive(detail.status);
        const summaryActive = summary !== undefined && isPdfJobActive(summary.status);
        if (missingDetail || summaryChanged || detailActive || summaryActive) {
          await loadDetail(id, { fromPoll: true });
        }
      }
    } finally {
      if (!destroyed) maybeStartPolling();
    }
  }

  async function fetchJobs(mode: 'initial' | 'refresh' | 'poll'): Promise<PdfJobSummary[] | null> {
    const seq = ++listSeq;
    if (mode === 'initial') listLoading = true;
    if (mode === 'refresh') listRefreshing = true;
    try {
      const page = await listPdfJobs({ page: 1, per_page: PDF_JOBS_PER_PAGE });
      // Respons lama (mis. polling yang kalah cepat dengan refresh/upload) diabaikan.
      if (destroyed || seq !== listSeq) return null;
      jobs = page.data;
      listError = '';
      unavailable = false;
      unavailableMessage = '';
      return page.data;
    } catch (error) {
      if (destroyed || seq !== listSeq) return null;
      if (error instanceof ApiError && error.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(error.message);
        return null;
      }
      if (mode !== 'poll') listError = pdfToolsError(error, 'Daftar job belum dapat dimuat.');
      return null;
    } finally {
      if (mode === 'initial') listLoading = false;
      if (mode === 'refresh') listRefreshing = false;
      if (mode !== 'poll' && !destroyed) maybeStartPolling();
    }
  }

  async function initialLoad(): Promise<void> {
    const data = await fetchJobs('initial');
    if (destroyed || !data) return;
    if (data.length > 0) selectJob(data[0].id, { force: true });
    maybeStartPolling();
  }

  async function manualRefresh(): Promise<void> {
    if (listRefreshing) return;
    listError = '';
    const data = await fetchJobs('refresh');
    if (destroyed || !data) return;
    if (selectedId === null) {
      if (data.length > 0) selectJob(data[0].id, { force: true });
      return;
    }
    const summary = data.find((job) => job.id === selectedId);
    if (summary && !detail && !detailLoading) {
      void loadDetail(selectedId, { resetDraft: true });
    } else if (
      summary &&
      detail &&
      (summary.updated_at !== detail.updated_at || summary.status !== detail.status)
    ) {
      void loadDetail(selectedId);
    }
    maybeStartPolling();
  }

  async function fetchSettings(mode: 'initial' | 'dialog'): Promise<PdfToolSettings | null> {
    const seq = ++settingsSeq;
    if (mode === 'initial') {
      settingsLoading = true;
      settingsError = '';
    } else {
      settingsLoadBusy = true;
    }
    try {
      const next = await getPdfToolSettings();
      if (destroyed || seq !== settingsSeq) return null;
      settings = next;
      settingsError = '';
      return next;
    } catch (error) {
      if (destroyed || seq !== settingsSeq) return null;
      if (error instanceof ApiError && error.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(error.message);
        return null;
      }
      if (mode === 'initial') settingsError = pdfToolsError(error, 'Pengaturan AI belum dapat dimuat.');
      return null;
    } finally {
      if (mode === 'initial') settingsLoading = false;
      else settingsLoadBusy = false;
    }
  }

  async function openSettingsDialog(reason = ''): Promise<void> {
    if (settingsDialogOpen || unavailable) return;
    settingsTestSeq += 1;
    settingsTesting = false;
    settingsTestResult = null;
    settingsDialogNotice = reason;
    settingsSavedNotice = '';
    settingsFormError = '';
    settingsFieldErrors = {};
    settingsForm = pdfSettingsForm(settings);
    settingsDialogOpen = true;
    // Selalu ambil metadata terbaru saat dialog dibuka; input dinonaktifkan selama memuat.
    const hadCachedSettings = settings !== null;
    const next = await fetchSettings('dialog');
    if (destroyed || !settingsDialogOpen) return;
    if (next) {
      settingsForm = pdfSettingsForm(next);
    } else if (!hadCachedSettings) {
      settingsFormError =
        settingsError ||
        'Pengaturan AI belum dapat dimuat. Isian tetap dapat diketik manual lalu disimpan.';
    }
  }

  function closeSettingsDialog(): void {
    if (settingsSaving || settingsTesting) return;
    settingsDialogOpen = false;
    settingsTestSeq += 1;
    settingsTesting = false;
    settingsTestResult = null;
    settingsFormError = '';
    settingsFieldErrors = {};
    settingsDialogNotice = '';
    settingsForm = pdfSettingsForm(settings);
  }

  function setSettingsField(field: keyof PdfSettingsFormValues, value: string): void {
    settingsForm = { ...settingsForm, [field]: value };
    if (settingsTestResult) settingsTestResult = null;
    if (field === 'base_url' || field === 'model_name' || field === 'api_key') {
      if (settingsFieldErrors[field]) {
        const next = { ...settingsFieldErrors };
        delete next[field];
        settingsFieldErrors = next;
      }
    }
    if (settingsFormError) settingsFormError = '';
  }

  async function submitSettings(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (settingsSaving || settingsTesting) return;
    settingsFormError = '';
    settingsFieldErrors = {};
    settingsTestSeq += 1;
    settingsTestResult = null;
    const validation = validatePdfSettingsForm(settingsForm, settings);
    if (!validation.valid) {
      settingsFieldErrors = validation.errors;
      settingsFormError = 'Periksa kembali isian pengaturan AI.';
      return;
    }
    settingsSaving = true;
    try {
      const updated = await updatePdfToolSettings(validation.payload);
      if (destroyed) return;
      settings = updated;
      settingsError = '';
      settingsDialogOpen = false;
      settingsTestSeq += 1;
      settingsTesting = false;
      settingsTestResult = null;
      settingsDialogNotice = '';
      settingsFieldErrors = {};
      settingsFormError = '';
      settingsForm = pdfSettingsForm(updated);
      if (uploadProviderBlocked) {
        uploadProviderBlocked = false;
        uploadError = '';
        settingsSavedNotice = 'Pengaturan AI tersimpan. Silakan unggah ulang PDF.';
      } else {
        settingsSavedNotice = 'Pengaturan AI tersimpan.';
      }
    } catch (error) {
      if (destroyed) return;
      if (error instanceof ApiError && error.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(error.message);
        return;
      }
      const mapped = pdfSettingsErrorDetails(error);
      settingsFieldErrors = mapped.fieldErrors;
      settingsFormError =
        mapped.formError ||
        (Object.keys(mapped.fieldErrors).length > 0
          ? 'Periksa kembali isian yang ditandai.'
          : 'Pengaturan AI belum tersimpan.');
    } finally {
      settingsSaving = false;
    }
  }

  async function testConnection(): Promise<void> {
    if (settingsSaving || settingsTesting) return;
    settingsFormError = '';
    settingsFieldErrors = {};
    settingsTestResult = null;
    const validation = validatePdfSettingsForm(settingsForm, settings);
    if (!validation.valid) {
      settingsFieldErrors = validation.errors;
      settingsFormError = 'Periksa kembali isian pengaturan AI sebelum tes koneksi.';
      return;
    }
    settingsTesting = true;
    const seq = ++settingsTestSeq;
    try {
      const result = await testPdfToolSettings(validation.payload);
      if (destroyed || seq !== settingsTestSeq || !settingsDialogOpen) return;
      settingsTestResult = pdfTestResultView(result);
    } catch (error) {
      if (destroyed || seq !== settingsTestSeq) return;
      if (error instanceof ApiError && error.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(error.message);
        return;
      }
      const mapped = pdfSettingsErrorDetails(error);
      if (Object.keys(mapped.fieldErrors).length > 0) {
        settingsFieldErrors = mapped.fieldErrors;
        settingsFormError = mapped.formError || 'Periksa kembali isian pengaturan AI.';
      } else {
        settingsTestResult = {
          tone: 'error',
          message: mapped.formError || 'Tes koneksi gagal. Coba lagi.'
        };
      }
    } finally {
      if (seq === settingsTestSeq) settingsTesting = false;
    }
  }

  function syncSummary(next: PdfJobDetail): void {
    if (!jobs.some((job) => job.id === next.id)) return;
    const summary = pdfJobSummaryFromDetail(next);
    jobs = jobs.map((job) => (job.id === next.id ? summary : job));
  }

  function applyDetail(next: PdfJobDetail, resetDraft: boolean): void {
    const sameJob = detail?.id === next.id;
    const wasDirty = sameJob && detail?.status === 'succeeded' && markdownDraft !== markdownBase;
    detail = next;
    // Edit lokal yang belum disimpan tidak boleh tertimpa hasil polling job yang sama.
    if (resetDraft || !sameJob || !wasDirty || next.status !== 'succeeded') {
      markdownBase = next.markdown ?? '';
      markdownDraft = next.markdown ?? '';
    }
    syncSummary(next);
  }

  async function loadDetail(
    id: number,
    opts: { resetDraft?: boolean; fromPoll?: boolean } = {}
  ): Promise<void> {
    const seq = ++detailSeq;
    const reset = opts.resetDraft === true;
    if (reset) {
      detailLoading = true;
      detailError = '';
    }
    try {
      const next = await getPdfJob(id);
      if (destroyed || seq !== detailSeq || selectedId !== id) return;
      applyDetail(next, reset || detail?.id !== next.id);
      detailError = '';
    } catch (error) {
      if (destroyed || seq !== detailSeq || selectedId !== id) return;
      if (error instanceof ApiError && error.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(error.message);
        return;
      }
      if (error instanceof ApiError && error.status === 404) {
        removeJobLocally(id);
        return;
      }
      if (reset) detailError = pdfToolsError(error, 'Detail job belum dapat dimuat.');
    } finally {
      if (seq === detailSeq) detailLoading = false;
      if (!opts.fromPoll) maybeStartPolling();
    }
  }

  function resetDetailState(): void {
    detail = null;
    markdownBase = '';
    markdownDraft = '';
    detailError = '';
    detailLoading = false;
    saveError = '';
    saveNotice = '';
    actionError = '';
    previewsOpen = false;
    copiedAssetName = '';
    validationResult = null;
    validationRunning = false;
  }

  function confirmDiscardDraft(): boolean {
    if (!markdownDirty) return true;
    return window.confirm('Perubahan Markdown belum disimpan. Buang perubahan dan lanjutkan?');
  }

  function selectJob(id: number | null, opts: { force?: boolean } = {}): void {
    if (id === selectedId) {
      if (id !== null && !detail && !detailLoading) void loadDetail(id, { resetDraft: true });
      return;
    }
    if (!opts.force && !confirmDiscardDraft()) return;
    clearPollTimer();
    detailSeq += 1;
    selectedId = id;
    resetDetailState();
    if (id !== null) void loadDetail(id, { resetDraft: true });
    else maybeStartPolling();
  }

  function removeJobLocally(id: number): void {
    listSeq += 1;
    const index = jobs.findIndex((job) => job.id === id);
    jobs = jobs.filter((job) => job.id !== id);
    if (selectedId !== id) return;
    const next = jobs[index] ?? jobs[index - 1] ?? null;
    selectJob(next?.id ?? null, { force: true });
  }

  function handleUnavailable(message: string): void {
    unavailable = true;
    unavailableMessage = message.trim() || 'Fitur Alat PDF sedang tidak tersedia.';
    clearPollTimer();
    detailSeq += 1;
    listSeq += 1;
    validationSeq += 1;
    jobs = [];
    listLoading = false;
    listRefreshing = false;
    listError = '';
    selectedId = null;
    detail = null;
    markdownBase = '';
    markdownDraft = '';
    detailError = '';
    detailLoading = false;
    saveError = '';
    saveNotice = '';
    actionError = '';
    uploadError = '';
    uploadProviderBlocked = false;
    uploading = false;
    deletingJobId = null;
    downloadBusy = false;
    validationResult = null;
    validationRunning = false;
    settingsSeq += 1;
    settings = null;
    settingsLoading = false;
    settingsError = '';
    settingsDialogOpen = false;
    settingsLoadBusy = false;
    settingsSaving = false;
    settingsTestSeq += 1;
    settingsTesting = false;
    settingsTestResult = null;
    settingsForm = pdfSettingsForm(null);
    settingsFieldErrors = {};
    settingsFormError = '';
    settingsDialogNotice = '';
    settingsSavedNotice = '';
  }

  function handleFileChange(event: Event): void {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0] ?? null;
    uploadError = '';
    uploadProviderBlocked = false;
    if (!file) {
      uploadFile = null;
      return;
    }
    const error = pdfUploadFileError(file);
    if (error) {
      uploadFile = null;
      uploadError = error;
      input.value = '';
      return;
    }
    uploadFile = file;
  }

  async function submitUpload(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (uploading) return;
    uploadError = '';
    uploadProviderBlocked = false;
    const file = uploadFile;
    const error = pdfUploadFileError(file);
    if (error || !file) {
      uploadError = error || 'Pilih file PDF terlebih dahulu.';
      return;
    }
    uploading = true;
    try {
      const job = await uploadPdfJob(file);
      if (destroyed) return;
      uploadFile = null;
      if (fileInput) fileInput.value = '';
      listSeq += 1;
      jobs = [job, ...jobs.filter((item) => item.id !== job.id)];
      listError = '';
      unavailable = false;
      selectJob(job.id);
      maybeStartPolling();
    } catch (err) {
      if (destroyed) return;
      if (err instanceof ApiError && err.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(err.message);
        return;
      }
      if (
        err instanceof ApiError &&
        (err.code === 'PROVIDER_NOT_CONFIGURED' || err.code === 'PROVIDER_KEY_UNREADABLE')
      ) {
        uploadProviderBlocked = true;
        uploadError = pdfToolsError(err, 'Provider AI belum siap.');
        void openSettingsDialog(uploadError);
        return;
      }
      uploadError = pdfToolsError(err, 'PDF gagal diunggah.');
    } finally {
      uploading = false;
    }
  }

  function handleMarkdownInput(event: Event): void {
    markdownDraft = (event.currentTarget as HTMLTextAreaElement).value;
    if (saveNotice) saveNotice = '';
    if (saveError) saveError = '';
    if (actionError) actionError = '';
  }

  async function saveMarkdown(): Promise<void> {
    if (!detail || detail.status !== 'succeeded' || saving) return;
    saveError = '';
    saveNotice = '';
    actionError = '';
    if (!markdownDirty) {
      saveNotice = 'Tidak ada perubahan Markdown.';
      return;
    }
    const bytes = pdfMarkdownByteLength(markdownDraft);
    if (bytes > PDF_MARKDOWN_MAX_BYTES) {
      saveError = `Markdown ${bytes.toLocaleString('id-ID')} byte UTF-8; maksimum ${MAX_BYTES_LABEL} byte.`;
      return;
    }
    const id = detail.id;
    const submitted = markdownDraft;
    saving = true;
    try {
      const updated = await updatePdfJobMarkdown(id, submitted);
      if (destroyed || selectedId !== id) return;
      const savedMarkdown = updated.markdown ?? '';
      detail = updated;
      markdownBase = savedMarkdown;
      // Bila admin mengetik lagi saat request berjalan, draf terbaru tetap dipertahankan.
      if (markdownDraft === submitted) markdownDraft = savedMarkdown;
      syncSummary(updated);
      saveNotice = 'Markdown tersimpan.';
    } catch (error) {
      if (destroyed || selectedId !== id) return;
      if (error instanceof ApiError && error.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(error.message);
        return;
      }
      saveError = pdfToolsError(error, 'Markdown belum tersimpan.');
      if (error instanceof ApiError && error.code === 'JOB_NOT_EDITABLE') {
        void loadDetail(id, { resetDraft: true });
      }
    } finally {
      saving = false;
    }
  }

  function saveBlob(blob: Blob, filename: string): void {
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = filename;
    link.rel = 'noopener';
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  async function downloadZip(): Promise<void> {
    if (!detail || downloadDisabled) return;
    const id = detail.id;
    downloadBusy = true;
    actionError = '';
    saveNotice = '';
    try {
      const blob = await downloadPdfJobZip(id);
      if (destroyed) return;
      saveBlob(blob, `pdf-soal-${id}.zip`);
      saveNotice = 'ZIP impor berhasil diunduh.';
    } catch (error) {
      if (destroyed) return;
      if (error instanceof ApiError && error.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(error.message);
        return;
      }
      actionError = pdfToolsError(error, 'ZIP impor gagal diunduh.');
    } finally {
      downloadBusy = false;
    }
  }

  function downloadMarkdownFile(): void {
    if (!detail || downloadDisabled) return;
    actionError = '';
    saveNotice = '';
    saveBlob(
      new Blob([markdownBase], { type: 'text/markdown;charset=utf-8' }),
      `pdf-soal-${detail.id}.md`
    );
    saveNotice = 'Markdown berhasil diunduh.';
  }

  async function copyAssetRef(name: string): Promise<void> {
    try {
      if (!navigator.clipboard?.writeText) return;
      await navigator.clipboard.writeText(`assets/${name}`);
      copiedAssetName = name;
      if (copiedTimer !== null) clearTimeout(copiedTimer);
      copiedTimer = setTimeout(() => {
        copiedTimer = null;
        copiedAssetName = '';
      }, 1800);
    } catch {
      // Clipboard bisa ditolak browser; nama file tetap terlihat untuk disalin manual.
    }
  }

  async function deleteJob(job: Pick<PdfJobDetail, 'id' | 'status' | 'original_filename'>): Promise<void> {
    if (!isPdfJobTerminal(job.status) || deletingJobId !== null) return;
    const label = job.original_filename.trim() || `Job #${job.id}`;
    if (!window.confirm(`Hapus job "${label}"? Job dan seluruh asetnya akan dihapus permanen.`)) return;
    deletingJobId = job.id;
    actionError = '';
    saveNotice = '';
    try {
      await deletePdfJob(job.id);
      if (destroyed) return;
      removeJobLocally(job.id);
    } catch (error) {
      if (destroyed) return;
      if (error instanceof ApiError && error.code === 'PDF_TOOLS_UNAVAILABLE') {
        handleUnavailable(error.message);
        return;
      }
      if (error instanceof ApiError && error.status === 404) {
        removeJobLocally(job.id);
        return;
      }
      actionError = pdfToolsError(error, 'Job gagal dihapus.');
    } finally {
      deletingJobId = null;
    }
  }

  onMount(() => {
    destroyed = false;
    void initialLoad();
    void fetchSettings('initial');
  });

  onDestroy(() => {
    destroyed = true;
    clearPollTimer();
    if (copiedTimer !== null) {
      clearTimeout(copiedTimer);
      copiedTimer = null;
    }
    detailSeq += 1;
    settingsSeq += 1;
    settingsTestSeq += 1;
    validationSeq += 1;
  });
</script>

<svelte:head>
  <title>Alat PDF | Admin Mahasigma</title>
  <meta
    name="description"
    content="Unggah PDF soal, pantau konversi, sunting Markdown, dan unduh ZIP impor."
  />
</svelte:head>

{#snippet assetCard(asset: PdfJobAsset, jobId: number)}
  <article class="min-w-0 overflow-hidden rounded-2xl border border-border bg-background">
    <div class="grid h-28 place-items-center border-b border-border bg-surface/40">
      <PdfAssetThumbnail jobId={jobId} name={asset.name} alt={`Gambar ${asset.name}`} />
    </div>
    <div class="flex items-center justify-between gap-2 p-2.5">
      <div class="min-w-0">
        <p class="truncate font-mono text-[11px] font-semibold" title={`assets/${asset.name}`}>
          assets/{asset.name}
        </p>
        <p class="mt-0.5 text-[11px] text-muted-foreground">{pdfFormatBytes(asset.bytes)}</p>
      </div>
      <button
        type="button"
        onclick={() => void copyAssetRef(asset.name)}
        aria-label={`Salin referensi assets/${asset.name}`}
        title="Salin referensi"
        class="grid size-9 shrink-0 place-items-center rounded-lg border border-border bg-card text-muted-foreground transition-colors hover:bg-surface hover:text-foreground"
      >
        {#if copiedAssetName === asset.name}
          <Check size={14} class="text-emerald-700" aria-hidden="true" />
        {:else}
          <Copy size={14} aria-hidden="true" />
        {/if}
      </button>
    </div>
  </article>
{/snippet}

<div class="space-y-6">
  <header>
    <p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Utilitas admin</p>
    <h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Alat PDF</h1>
    <p class="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground sm:text-base">
      Unggah PDF soal, pantau konversi di latar belakang, sunting Markdown, lalu unduh ZIP impor
      untuk dipakai di <a
        href="/admin/tryouts"
        class="font-semibold text-primary underline decoration-primary/30 underline-offset-2 hover:decoration-primary">halaman tryout</a
      >.
    </p>
  </header>

  {#if unavailable}
    <EmptyState
      title="Alat PDF tidak tersedia"
      description={unavailableMessage ||
        'Fitur Alat PDF sedang tidak tersedia. Coba lagi nanti atau hubungi pengelola server.'}
    >
      {#snippet action()}
        <Button variant="outline" size="sm" loading={listRefreshing} onclick={() => void manualRefresh()}>
          {#if !listRefreshing}<RefreshCw size={15} aria-hidden="true" />{/if} Coba lagi
        </Button>
      {/snippet}
    </EmptyState>
  {:else}
    <section class="rounded-3xl border border-border bg-card p-4 sm:p-5" aria-labelledby="pdf-settings-title">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex min-w-0 items-start gap-3">
          <span class={`grid size-10 shrink-0 place-items-center rounded-xl ${settings?.configured ? 'bg-emerald-50 text-emerald-800' : 'bg-surface text-primary'}`}>
            <Settings size={19} aria-hidden="true" />
          </span>
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h2 id="pdf-settings-title" class="text-base font-bold sm:text-lg">Pengaturan AI</h2>
              {#if settings}
                <span class={`rounded-full px-2.5 py-1 text-[11px] font-bold ${settings.configured ? 'bg-emerald-50 text-emerald-800' : 'bg-amber-50 text-amber-800'}`}>
                  {pdfSettingsStatusLabel(settings)}
                </span>
                {#if settings.source !== 'none'}
                  <span class="rounded-full bg-surface px-2.5 py-1 text-[11px] font-semibold text-muted-foreground">
                    Sumber: {pdfSettingsSourceLabel(settings.source)}
                  </span>
                {/if}
              {:else if settingsLoading}
                <span class="inline-flex items-center gap-1 rounded-full bg-surface px-2.5 py-1 text-[11px] font-bold text-muted-foreground">
                  <LoaderCircle size={12} class="motion-safe:animate-spin" aria-hidden="true" /> Memuat…
                </span>
              {:else if settingsError}
                <span class="rounded-full bg-rose-50 px-2.5 py-1 text-[11px] font-bold text-rose-800">Gagal dimuat</span>
              {/if}
            </div>
            {#if settings}
              <p class="mt-1 break-words text-sm text-muted-foreground">
                {#if settings.model_name || settings.base_url}
                  <span class="font-semibold text-foreground">{settings.model_name || 'Model belum diisi'}</span>{#if settings.base_url}{' · '}<span class="break-all font-mono text-xs">{settings.base_url}</span>{/if}
                {:else}
                  Belum ada provider AI yang dikonfigurasi.
                {/if}
              </p>
              {#if pdfSettingsSourceNote(settings)}
                <p class="mt-1 text-xs leading-relaxed text-muted-foreground">{pdfSettingsSourceNote(settings)}</p>
              {/if}
              {#if pdfSettingsKeyWarning(settings)}
                <p class="mt-1 text-xs font-medium leading-relaxed text-amber-800">{pdfSettingsKeyWarning(settings)}</p>
              {/if}
            {:else if settingsError}
              <p class="mt-1 text-sm leading-relaxed text-destructive">{settingsError}</p>
            {:else if settingsLoading}
              <p class="mt-1 text-sm text-muted-foreground">Memuat konfigurasi provider…</p>
            {/if}
          </div>
        </div>
        <div class="flex shrink-0 flex-wrap items-center gap-2">
          {#if settingsError && !settings && !settingsLoading}
            <button
              type="button"
              onclick={() => void fetchSettings('initial')}
              class="inline-flex min-h-11 items-center gap-2 rounded-full border border-border bg-card px-4 text-sm font-semibold transition-colors hover:bg-surface"
            >
              <RefreshCw size={15} aria-hidden="true" /> Muat ulang
            </button>
          {/if}
          <Button
            variant={settings?.configured ? 'outline' : 'primary'}
            size="sm"
            disabled={settingsLoading && !settings}
            onclick={() => void openSettingsDialog()}
          >
            <Settings size={15} aria-hidden="true" /> Atur
          </Button>
        </div>
      </div>
      {#if settingsSavedNotice}
        <NoticeBanner tone="success" message={settingsSavedNotice} class="mt-3" />
      {/if}
    </section>

    <section class="rounded-3xl border border-border bg-card p-4 sm:p-6" aria-labelledby="pdf-upload-title">
      <div class="flex items-start gap-3">
        <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-surface text-primary">
          <FileUp size={19} aria-hidden="true" />
        </span>
        <div class="min-w-0">
          <h2 id="pdf-upload-title" class="text-lg font-bold">Unggah PDF</h2>
          <p class="mt-1 text-sm leading-relaxed text-muted-foreground">
            PDF maksimal 32 MiB. Konversi berjalan di latar belakang; Anda bisa lanjut memilih job lain.
          </p>
        </div>
      </div>
      <form onsubmit={submitUpload} class="mt-4 flex flex-col gap-3 sm:flex-row sm:items-center">
        <label class="min-w-0 flex-1">
          <span class="sr-only">File PDF</span>
          <input
            bind:this={fileInput}
            type="file"
            accept=".pdf,application/pdf"
            onchange={handleFileChange}
            disabled={uploading}
            class="block min-h-11 w-full min-w-0 cursor-pointer rounded-xl border border-border bg-background text-sm text-muted-foreground file:mr-3 file:min-h-11 file:cursor-pointer file:border-0 file:border-r file:border-border file:bg-surface file:px-4 file:text-sm file:font-semibold file:text-foreground disabled:cursor-wait disabled:opacity-60"
          />
        </label>
        <Button type="submit" loading={uploading} disabled={!uploadFile || uploading} class="shrink-0">
          {#if !uploading}<FileUp size={16} aria-hidden="true" />{/if}
          {uploading ? 'Mengunggah…' : 'Unggah & proses'}
        </Button>
      </form>
      {#if uploadFile}
        <p class="mt-2 break-all text-xs text-muted-foreground">
          Dipilih: <span class="font-semibold text-foreground">{uploadFile.name}</span> · {pdfFormatBytes(uploadFile.size)}
        </p>
      {/if}
      {#if uploadError}
        <ErrorBanner title="Unggah gagal" message={uploadError} class="mt-3" />
      {/if}
    </section>

    <div class="grid items-start gap-6 xl:grid-cols-[minmax(0,340px)_minmax(0,1fr)]">
      <section class="rounded-3xl border border-border bg-card" aria-labelledby="pdf-jobs-title">
        <div class="flex items-center justify-between gap-3 border-b border-border p-4 sm:p-5">
          <div class="min-w-0">
            <h2 id="pdf-jobs-title" class="text-lg font-bold">Riwayat job</h2>
            <p class="mt-0.5 text-xs text-muted-foreground">
              {jobs.length} job · terbaru dulu
            </p>
          </div>
          <button
            type="button"
            onclick={() => void manualRefresh()}
            disabled={listRefreshing}
            aria-label="Muat ulang daftar job"
            class="inline-flex min-h-10 shrink-0 items-center justify-center gap-2 rounded-xl border border-border bg-card px-3 text-sm font-semibold transition-colors hover:bg-surface disabled:cursor-wait disabled:opacity-60"
          >
            <RefreshCw size={15} class={listRefreshing ? 'motion-safe:animate-spin' : ''} aria-hidden="true" />
            <span class="hidden sm:inline">Muat ulang</span>
          </button>
        </div>

        {#if listError}
          <div class="p-4 sm:p-5">
            <ErrorBanner title="Daftar job belum dapat dimuat" message={listError} />
          </div>
        {/if}

        {#if listLoading && jobs.length === 0}
          <p role="status" class="flex items-center gap-2 p-4 text-sm font-medium text-muted-foreground sm:p-5">
            <LoaderCircle size={16} class="motion-safe:animate-spin" aria-hidden="true" /> Memuat job…
          </p>
        {:else if jobs.length === 0}
          {#if !listError}
            <div class="p-4 sm:p-5">
              <p class="rounded-2xl border border-dashed border-border bg-background px-4 py-6 text-center text-sm leading-relaxed text-muted-foreground">
                Belum ada job. Unggah PDF untuk memulai.
              </p>
            </div>
          {/if}
        {:else}
          <ul class="max-h-[420px] divide-y divide-border overflow-y-auto xl:max-h-[600px]">
            {#each jobs as job (job.id)}
              {@const active = isPdfJobActive(job.status)}
              {@const jobPercent = pdfJobProgressPercent(job.current, job.total)}
              {@const jobProgress = pdfJobProgressLabel(job.current, job.total)}
              <li>
                <button
                  type="button"
                  onclick={() => selectJob(job.id)}
                  aria-current={selectedId === job.id ? 'true' : undefined}
                  class={`flex w-full min-w-0 items-start gap-3 px-4 py-3 text-left transition-colors sm:px-5 ${selectedId === job.id ? 'bg-surface' : 'hover:bg-background'}`}
                >
                  <span class="min-w-0 flex-1">
                    <span class="block truncate text-sm font-semibold" title={job.original_filename}>
                      {job.original_filename}
                    </span>
                    <span class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                      <span class={`rounded-full px-2 py-0.5 text-[11px] font-bold ${statusBadgeClass(job.status)}`}>
                        {pdfJobStatusLabel(job.status)}
                      </span>
                      <span>#{job.id}</span>
                      <span aria-hidden="true">·</span>
                      <span>{formatDateTimeWIB(job.created_at)}</span>
                    </span>
                    {#if active}
                      <span class="mt-1 block truncate text-xs font-medium text-primary">
                        {pdfJobStageLabel(job.stage)}{#if jobProgress}{' · '}{jobProgress}{#if jobPercent !== null}{' · '}{jobPercent}%{/if}{/if}
                      </span>
                    {:else if job.status === 'failed' && job.error_message}
                      <span class="mt-1 block truncate text-xs text-destructive" title={job.error_message}>
                        {job.error_message}
                      </span>
                    {/if}
                  </span>
                </button>
              </li>
            {/each}
          </ul>
        {/if}
      </section>

      <section class="min-w-0 rounded-3xl border border-border bg-card p-4 sm:p-6" aria-label="Detail job">
        {#if detailLoading && !detail}
          <p role="status" class="flex items-center gap-2 text-sm font-medium text-muted-foreground">
            <LoaderCircle size={16} class="motion-safe:animate-spin" aria-hidden="true" /> Memuat detail job…
          </p>
        {:else if detailError && !detail}
          <div class="space-y-3">
            <ErrorBanner title="Detail job belum dapat dimuat" message={detailError} />
            {#if selectedId !== null}
              <button
                type="button"
                onclick={() => {
                  if (selectedId !== null) void loadDetail(selectedId, { resetDraft: true });
                }}
                class="inline-flex min-h-11 items-center gap-2 rounded-xl border border-border px-3 text-sm font-semibold hover:bg-surface"
              >
                <RefreshCw size={15} aria-hidden="true" /> Coba lagi
              </button>
            {/if}
          </div>
        {:else if detail}
          <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <h2 class="break-words text-lg font-bold sm:text-xl">{detail.original_filename}</h2>
                <span class={`rounded-full px-2.5 py-1 text-xs font-bold ${statusBadgeClass(detail.status)}`}>
                  {pdfJobStatusLabel(detail.status)}
                </span>
              </div>
              <p class="mt-1 text-xs text-muted-foreground">
                Job #{detail.id} · Dibuat {formatDateTimeWIB(detail.created_at)}{#if detail.finished_at}{' · '}Selesai {formatDateTimeWIB(detail.finished_at)}{/if}
              </p>
            </div>
            <div class="flex shrink-0 flex-wrap items-center gap-2">
              {#if detail.status === 'succeeded'}
                <Button
                  size="sm"
                  loading={downloadBusy}
                  disabled={downloadDisabled}
                  title={markdownDirty
                    ? 'Simpan dulu sebelum mengunduh ZIP'
                    : markdownTooLarge
                      ? 'Markdown melebihi batas ukuran'
                      : undefined}
                  onclick={() => void downloadZip()}
                >
                  {#if !downloadBusy}<Download size={15} aria-hidden="true" />{/if} Unduh ZIP
                </Button>
                <button
                  type="button"
                  onclick={downloadMarkdownFile}
                  disabled={downloadDisabled}
                  title={markdownDirty ? 'Simpan dulu sebelum mengunduh Markdown' : undefined}
                  class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-input bg-card px-4 text-sm font-medium text-foreground transition-colors hover:bg-surface disabled:cursor-not-allowed disabled:opacity-60"
                >
                  <Download size={15} aria-hidden="true" /> Unduh .md
                </button>
              {/if}
              {#if isPdfJobTerminal(detail.status)}
                <button
                  type="button"
                  onclick={() => {
                    if (detail) void deleteJob(detail);
                  }}
                  disabled={deletingJobId === detail.id}
                  class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-destructive/30 px-4 text-sm font-semibold text-destructive transition-colors hover:bg-destructive/5 disabled:cursor-wait disabled:opacity-60"
                >
                  {#if deletingJobId === detail.id}
                    <LoaderCircle size={15} class="motion-safe:animate-spin" aria-hidden="true" />
                  {:else}
                    <Trash2 size={15} aria-hidden="true" />
                  {/if} Hapus
                </button>
              {/if}
            </div>
          </div>

          {#if detail.status === 'succeeded' && markdownDirty}
            <p class="mt-2 text-xs font-medium text-amber-800 lg:text-right">
              Simpan dulu sebelum mengunduh ZIP.
            </p>
          {/if}
          {#if actionError}
            <ErrorBanner title="Tindakan belum berhasil" message={actionError} class="mt-4" />
          {/if}

          {#if isPdfJobActive(detail.status)}
            <div class="mt-5 rounded-2xl border border-border bg-background p-4" role="status" aria-live="polite">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <p class="flex items-center gap-2 text-sm font-bold text-primary">
                  <LoaderCircle size={15} class="motion-safe:animate-spin" aria-hidden="true" />
                  {stageLabel}
                </p>
                <p class="text-xs font-medium text-muted-foreground">
                  {#if progressLabel}
                    <span class="font-bold text-foreground">{progressLabel}</span>{#if progressPercent !== null}{' · '}{progressPercent}%{/if}{' · '}
                  {/if}{#if activeElapsed}{activeElapsed}{' · '}{/if}Diperbarui {formatDateTimeWIB(detail.updated_at)}
                </p>
              </div>
              {#if progressPercent !== null}
                <div
                  class="mt-3 h-2 overflow-hidden rounded-full bg-surface"
                  role="progressbar"
                  aria-label="Progres konversi"
                  aria-valuemin="0"
                  aria-valuemax="100"
                  aria-valuenow={progressPercent}
                >
                  <div
                    class="h-full rounded-full bg-primary transition-[width] duration-500 motion-reduce:transition-none"
                    style={`width: ${progressPercent}%`}
                  ></div>
                </div>
              {/if}
              {#if detail.progress_message}
                <p class="mt-2 break-words text-xs leading-relaxed text-muted-foreground">
                  {detail.progress_message}
                </p>
              {/if}
              <p class="mt-2 text-xs text-muted-foreground">
                Diperbarui otomatis tiap 2 detik; job aktif belum dapat dihapus.
              </p>
            </div>
          {:else if detail.status === 'failed'}
            <ErrorBanner
              title="Konversi PDF gagal"
              message={[detail.error_code, detail.error_message]
                .filter((part): part is string => typeof part === 'string' && part.trim().length > 0)
                .join(' · ') || 'Job gagal tanpa detail dari server.'}
              class="mt-5"
            />
          {:else if detail.status === 'succeeded'}
            {#if resultMetrics.length > 0 || resultNotes.length > 0}
              <div class="mt-5 rounded-2xl border border-border bg-background p-4">
                {#if resultMetrics.length > 0}
                  <dl class="flex flex-wrap gap-x-6 gap-y-3">
                    {#each resultMetrics as metric (metric.label)}
                      <div class="min-w-0">
                        <dt class="text-[11px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
                          {metric.label}
                        </dt>
                        <dd class="mt-0.5 text-sm font-bold text-foreground">{metric.value}</dd>
                      </div>
                    {/each}
                  </dl>
                {/if}
                {#if resultNotes.length > 0}
                  <p class={`break-words text-xs leading-relaxed text-muted-foreground ${resultMetrics.length > 0 ? 'mt-3 border-t border-border pt-3' : ''}`}>
                    {resultNotes.join(' · ')}
                  </p>
                {/if}
              </div>
            {/if}

            <div class="mt-5 space-y-3">
              <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="min-w-0">
                  <h3 class="text-sm font-bold">Markdown</h3>
                  <p class="mt-0.5 text-xs text-muted-foreground">
                    {markdownBytes.toLocaleString('id-ID')} / {MAX_BYTES_LABEL} byte UTF-8{#if markdownDirty}<span class="font-semibold text-amber-800"> · Belum disimpan</span>{:else}<span> · Tersimpan</span>{/if}
                  </p>
                </div>
                <Button size="sm" loading={saving} disabled={saveDisabled} onclick={() => void saveMarkdown()}>
                  {#if !saving}<Save size={15} aria-hidden="true" />{/if} Simpan
                </Button>
              </div>

              {#if markdownTooLarge}
                <ErrorBanner
                  message={`Markdown ${markdownBytes.toLocaleString('id-ID')} byte UTF-8; maksimum ${MAX_BYTES_LABEL} byte. Perkecil sebelum menyimpan.`}
                />
              {/if}
              {#if saveError}
                <ErrorBanner title="Markdown belum tersimpan" message={saveError} />
              {/if}
              {#if saveNotice}
                <NoticeBanner tone="success" message={saveNotice} />
              {/if}

              <div aria-live="polite" class="min-h-5">
                {#if validationRunning}
                  <p class="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                    <LoaderCircle size={13} class="motion-safe:animate-spin" aria-hidden="true" /> Memeriksa sintaks Markdown…
                  </p>
                {:else if validationResult}
                  <p class={`text-xs font-semibold ${validationResult.tone === 'ok' ? 'text-emerald-800' : 'text-destructive'}`}>
                    {validationResult.label}
                  </p>
                  {#if validationResult.details.length > 0}
                    <ul class="mt-1 list-disc space-y-0.5 pl-4 text-xs leading-relaxed text-muted-foreground">
                      {#each validationResult.details as issue}
                        <li class="break-words">{issue}</li>
                      {/each}
                    </ul>
                    {#if validationResult.moreCount > 0}
                      <p class="mt-0.5 text-xs text-muted-foreground">
                        +{validationResult.moreCount} masalah lain.
                      </p>
                    {/if}
                  {/if}
                {/if}
              </div>

              <label class="block">
                <span class="sr-only">Editor Markdown</span>
                <textarea
                  value={markdownDraft}
                  oninput={handleMarkdownInput}
                  spellcheck={false}
                  autocomplete="off"
                  autocapitalize="off"
                  aria-describedby="pdf-markdown-hint"
                  class="block min-h-[420px] w-full resize-y rounded-2xl border border-border bg-background p-3 font-mono text-xs leading-relaxed text-foreground outline-none focus:border-primary focus:ring-2 focus:ring-primary/15 sm:text-[13px]"
                ></textarea>
              </label>
              <p id="pdf-markdown-hint" class="text-xs leading-relaxed text-muted-foreground">
                Rujuk gambar dengan <code class="rounded bg-surface px-1 py-0.5 font-mono text-[11px]">![keterangan](assets/&lt;nama-file&gt;)</code>. Setelah selesai, unduh ZIP lalu impor di halaman detail tryout.
              </p>
            </div>

            {#if detail.assets.length > 0}
              <div class="mt-6 border-t border-border pt-5">
                <div class="flex flex-wrap items-start justify-between gap-2">
                  <div class="min-w-0">
                    <h3 class="text-sm font-bold">Aset gambar</h3>
                    <p class="mt-0.5 text-xs leading-relaxed text-muted-foreground">
                      {figures.length} gambar · {previews.length} preview halaman{#if otherAssets.length > 0}{' · '}{otherAssets.length} lainnya{/if} · rujuk sebagai <code class="rounded bg-surface px-1 font-mono text-[11px]">assets/nama-file</code>
                    </p>
                  </div>
                  <p class="text-xs leading-relaxed text-muted-foreground">
                    Gambar yang dirujuk Markdown ikut masuk ZIP impor.
                  </p>
                </div>

                {#if figures.length > 0}
                  <div class="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                    {#each figures as asset (asset.name)}
                      {@render assetCard(asset, detail.id)}
                    {/each}
                  </div>
                {/if}

                {#if otherAssets.length > 0}
                  <ul class="mt-3 divide-y divide-border overflow-hidden rounded-2xl border border-border bg-background">
                    {#each otherAssets as asset (asset.name)}
                      <li class="flex items-center justify-between gap-3 px-3.5 py-2.5">
                        <div class="min-w-0">
                          <p class="truncate font-mono text-[11px] font-semibold" title={`assets/${asset.name}`}>
                            assets/{asset.name}
                          </p>
                          <p class="mt-0.5 text-[11px] text-muted-foreground">
                            {asset.mime} · {pdfFormatBytes(asset.bytes)}
                          </p>
                        </div>
                        <button
                          type="button"
                          onclick={() => void copyAssetRef(asset.name)}
                          aria-label={`Salin referensi assets/${asset.name}`}
                          title="Salin referensi"
                          class="grid size-9 shrink-0 place-items-center rounded-lg border border-border bg-card text-muted-foreground transition-colors hover:bg-surface hover:text-foreground"
                        >
                          {#if copiedAssetName === asset.name}
                            <Check size={14} class="text-emerald-700" aria-hidden="true" />
                          {:else}
                            <Copy size={14} aria-hidden="true" />
                          {/if}
                        </button>
                      </li>
                    {/each}
                  </ul>
                {/if}

                {#if copiedAssetName}
                  <p role="status" class="mt-2 text-xs font-medium text-emerald-800">
                    Referensi assets/{copiedAssetName} disalin.
                  </p>
                {/if}

                {#if previews.length > 0}
                  <details bind:open={previewsOpen} class="group mt-4 rounded-2xl border border-border bg-background">
                    <summary class="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 px-3.5 py-2.5 text-sm font-semibold marker:hidden [&::-webkit-details-marker]:hidden">
                      <span>Preview halaman ({previews.length})</span>
                      <ChevronDown size={16} class="shrink-0 text-muted-foreground transition-transform group-open:rotate-180" aria-hidden="true" />
                    </summary>
                    {#if previewsOpen}
                      <div class="grid gap-3 border-t border-border p-3 sm:grid-cols-2 lg:grid-cols-3">
                        {#each previews as asset (asset.name)}
                          {@render assetCard(asset, detail.id)}
                        {/each}
                      </div>
                    {/if}
                  </details>
                {/if}
              </div>
            {/if}
          {/if}
        {:else}
          <div class="py-10 text-center">
            <span class="mx-auto grid size-11 place-items-center rounded-2xl bg-surface text-primary">
              <FileText size={20} aria-hidden="true" />
            </span>
            <h2 class="mt-3 text-lg font-bold">Belum ada job dipilih</h2>
            <p class="mx-auto mt-1 max-w-md text-sm leading-relaxed text-muted-foreground">
              Unggah PDF baru atau pilih job dari daftar untuk melihat status, Markdown, dan asetnya.
            </p>
          </div>
        {/if}
      </section>
    </div>
  {/if}

  {#if settingsDialogOpen && !unavailable}
    <AssessmentDialog
      title="Pengaturan AI"
      eyebrow="Alat PDF"
      panelClass="assessment-dialog-panel-compact"
      busy={settingsSaving || settingsTesting}
      onclose={closeSettingsDialog}
    >
      <form onsubmit={submitSettings} novalidate class="mx-auto max-w-xl space-y-4">
        {#if settingsDialogNotice}
          <NoticeBanner message={settingsDialogNotice} />
        {/if}
        {#if settingsLoadBusy}
          <p role="status" class="flex items-center gap-2 text-sm text-muted-foreground">
            <LoaderCircle size={15} class="motion-safe:animate-spin" aria-hidden="true" /> Memuat pengaturan…
          </p>
        {/if}
        {#if settings}
          {#if pdfSettingsSourceNote(settings)}
            <NoticeBanner message={pdfSettingsSourceNote(settings)} />
          {/if}
          {#if pdfSettingsKeyWarning(settings)}
            <p class="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm font-medium leading-relaxed text-amber-900">
              {pdfSettingsKeyWarning(settings)}
            </p>
          {/if}
        {/if}

        <p class="text-sm leading-relaxed text-muted-foreground">
          Atur provider vision untuk konversi PDF. Tes koneksi tidak menyimpan pengaturan; pengaturan dipakai saat job diunggah.
        </p>

        <div>
          <label for="pdf-settings-base-url" class="as-label">
            Base URL <span class="text-destructive" aria-hidden="true">*</span>
          </label>
          <input
            id="pdf-settings-base-url"
            type="url"
            inputmode="url"
            autocomplete="off"
            spellcheck="false"
            placeholder="https://..."
            value={settingsForm.base_url}
            oninput={(event) => setSettingsField('base_url', event.currentTarget.value)}
            disabled={settingsSaving || settingsTesting || settingsLoadBusy}
            aria-invalid={settingsFieldErrors.base_url ? 'true' : 'false'}
            aria-describedby={settingsFieldErrors.base_url ? 'pdf-settings-base-url-error' : undefined}
            class="as-input"
          />
          {#if settingsFieldErrors.base_url}
            <p id="pdf-settings-base-url-error" class="as-error">{settingsFieldErrors.base_url}</p>
          {/if}
        </div>

        <div>
          <label for="pdf-settings-model" class="as-label">
            Model <span class="text-destructive" aria-hidden="true">*</span>
          </label>
          <input
            id="pdf-settings-model"
            type="text"
            autocomplete="off"
            spellcheck="false"
            placeholder="provider/model-vision"
            value={settingsForm.model_name}
            oninput={(event) => setSettingsField('model_name', event.currentTarget.value)}
            disabled={settingsSaving || settingsTesting || settingsLoadBusy}
            aria-invalid={settingsFieldErrors.model_name ? 'true' : 'false'}
            aria-describedby={settingsFieldErrors.model_name ? 'pdf-settings-model-error' : undefined}
            class="as-input"
          />
          {#if settingsFieldErrors.model_name}
            <p id="pdf-settings-model-error" class="as-error">{settingsFieldErrors.model_name}</p>
          {/if}
        </div>

        <div>
          <label for="pdf-settings-api-key" class="as-label">
            API Key {#if !settings?.api_key_set}<span class="text-destructive" aria-hidden="true">*</span>{/if}
          </label>
          <input
            id="pdf-settings-api-key"
            type="password"
            autocomplete="new-password"
            autocapitalize="off"
            spellcheck="false"
            placeholder={settings?.api_key_set
              ? 'Sudah tersimpan, kosongkan untuk mempertahankan'
              : 'Belum ada API key'}
            value={settingsForm.api_key}
            oninput={(event) => setSettingsField('api_key', event.currentTarget.value)}
            disabled={settingsSaving || settingsTesting || settingsLoadBusy}
            aria-invalid={settingsFieldErrors.api_key ? 'true' : 'false'}
            aria-describedby={settingsFieldErrors.api_key
              ? 'pdf-settings-api-key-error pdf-settings-api-key-hint'
              : 'pdf-settings-api-key-hint'}
            class="as-input"
          />
          {#if settingsFieldErrors.api_key}
            <p id="pdf-settings-api-key-error" class="as-error">{settingsFieldErrors.api_key}</p>
          {/if}
          <p id="pdf-settings-api-key-hint" class="as-hint">{pdfSettingsApiKeyHint(settings)}</p>
        </div>

        {#if settingsTestResult}
          <div
            role={settingsTestResult.tone === 'error' ? 'alert' : 'status'}
            aria-live="polite"
            class={`flex items-start gap-2.5 rounded-xl border px-4 py-3 text-sm leading-relaxed ${
              settingsTestResult.tone === 'success'
                ? 'border-emerald-200 bg-emerald-50 text-emerald-900'
                : 'border-destructive/30 bg-destructive/5 text-destructive'
            }`}
          >
            {#if settingsTestResult.tone === 'success'}
              <Check size={18} class="mt-0.5 shrink-0" aria-hidden="true" />
            {:else}
              <CircleAlert size={18} class="mt-0.5 shrink-0" aria-hidden="true" />
            {/if}
            <p class="min-w-0 break-words font-medium">{settingsTestResult.message}</p>
          </div>
        {/if}

        {#if settingsFormError}
          <ErrorBanner message={settingsFormError} />
        {/if}

        <div class="flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:flex-wrap sm:justify-end">
          <Button
            variant="outline"
            disabled={settingsSaving || settingsTesting}
            onclick={closeSettingsDialog}
          >
            Batal
          </Button>
          <Button
            variant="outline"
            loading={settingsTesting}
            disabled={settingsSaving || settingsLoadBusy || settingsTesting}
            onclick={() => void testConnection()}
          >
            {#if !settingsTesting}<Activity size={16} aria-hidden="true" />{/if}
            {settingsTesting ? 'Menguji...' : 'Tes koneksi'}
          </Button>
          <Button type="submit" loading={settingsSaving} disabled={settingsLoadBusy || settingsTesting}>
            {#if !settingsSaving}<Save size={16} aria-hidden="true" />{/if} Simpan pengaturan
          </Button>
        </div>
      </form>
    </AssessmentDialog>
  {/if}
</div>
