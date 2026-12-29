<script lang="ts">
  import { beforeNavigate, invalidateAll, goto } from '$app/navigation';
  import { untrack } from 'svelte';
  import { ArrowDown, ArrowLeft, ArrowUp, ChevronRight, Download, Edit3, FileUp, LoaderCircle, Lock, Plus, X } from 'lucide-svelte';
  import { createAdminQuestion, deleteAdminQuestion, getAdminQuestion, updateAdminQuestion, uploadAdminFile } from '#lib/api/endpoints/admin.ts';
  import { deleteAssessmentTryout, reorderAssessmentQuestions, replaceAssessmentSubtests, updateAssessmentTryout } from '#lib/api/endpoints/admin-assessments.ts';
  import type { AdminQuestion, AdminQuestionInput } from '#lib/api/types/admin.ts';
  import type { AssessmentTryoutQuestion } from '#lib/api/types/admin-assessments.ts';
  import { API_BASE_URL } from '#lib/api/env.ts';
  import { ApiError } from '#lib/api/errors.ts';
  import { adminErrorMessage } from '#lib/admin/helpers.ts';
  import {
    assessmentError,
    bulkQuestionStatusConfirm,
    bulkQuestionStatusNoopNotice,
    bulkQuestionStatusNotice,
    bulkQuestionStatusTargets,
    bulkUpdateQuestionStatus,
    canEditSubtestRows,
    moveQuestion,
    questionCreateInputForTryout,
    questionSaveFollowUp,
    reorderQuestionIds,
    sameQuestionOrder,
    subtestRowsEqual,
    subtestRowsFromDetail,
    subtestRowsTotalDuration,
    tryoutDurationLabel,
    tryoutForm,
    tryoutPublishBlockers,
    tryoutUpdatePayload,
    validateSubtestRows,
    validateTryoutForm,
    type BulkQuestionStatusTarget,
    type FormErrors,
    type SubtestDraftRow
  } from '#lib/admin/assessments/helpers.ts';
  import AssessmentDialog from '#lib/admin/assessments/AssessmentDialog.svelte';
  import QuestionEditor from '#lib/admin/components/QuestionEditor.svelte';
  import QuestionMarkdownImporter from '#lib/admin/components/QuestionMarkdownImporter.svelte';
  import '#lib/admin/assessments/assessments.css';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import { losesQuestionRichContent, questionContentValidationMessage, resolveQuestionImageUrl, validateQuestionImage } from '#lib/question/content.ts';
  import { tryoutQuestionTypeLabel } from '#lib/user/tryout.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const tryout = $derived(data.tryout);
  const serverQuestions = $derived(
    [...(tryout?.questions ?? [])].sort((a, b) => a.order_index - b.order_index || a.id - b.id)
  );
  const readyCount = $derived(serverQuestions.filter((question) => question.status === 'ready').length);
  const draftCount = $derived(serverQuestions.filter((question) => question.status === 'draft').length);
  const serverOrderIds = $derived(serverQuestions.map((question) => question.id));
  const orderedSubtests = $derived(
    [...(tryout?.subtests ?? [])].sort((a, b) => a.order_index - b.order_index || a.id - b.id)
  );
  const hasSubtests = $derived(orderedSubtests.length > 0);
  const configuredSubtestNames = $derived(orderedSubtests.map((subtest) => subtest.name));
  const totalSubtestDuration = $derived(
    orderedSubtests.reduce((sum, subtest) => sum + subtest.duration_minutes, 0)
  );
  const unknownQuestionSubtests = $derived([
    ...new Set(
      serverQuestions
        .filter((question) => !configuredSubtestNames.includes(question.subtest))
        .map((question) => question.subtest)
    )
  ]);
  const emptySubtests = $derived(
    orderedSubtests.filter((subtest) => subtest.question_count === 0).map((subtest) => subtest.name)
  );
  const publishBlockers = $derived(
    tryout ? tryoutPublishBlockers(serverQuestions, orderedSubtests) : []
  );
  const canPublish = $derived(publishBlockers.length === 0);
  const tryoutPublished = $derived(tryout?.status === 'published');

  let pendingOrderIds = $state<number[] | null>(null);
  const displayQuestions = $derived.by<AssessmentTryoutQuestion[]>(() => {
    if (!pendingOrderIds) return serverQuestions;
    const byId = new Map(serverQuestions.map((question) => [question.id, question]));
    const reordered = pendingOrderIds.map((id) => byId.get(id));
    if (reordered.some((question) => !question)) return serverQuestions;
    return reordered as AssessmentTryoutQuestion[];
  });
  const displayOrderIds = $derived(displayQuestions.map((question) => question.id));
  const questionsChanged = $derived(!sameQuestionOrder(displayOrderIds, serverOrderIds));

  let draft = $state(tryoutForm(untrack(() => data.tryout) ?? undefined));
  let activeDialog = $state<'subtests' | 'details' | null>(null);
  let metaErrors = $state<FormErrors>({});
  let metaError = $state('');
  let metaNotice = $state('');
  let savingMeta = $state(false);
  let errorSummary: HTMLDivElement | undefined = $state();
  let persistedMetaSignature = '';

  $effect(() => {
    const current = tryout;
    if (!current) return;
    const signature = JSON.stringify([
      current.id, current.slug, current.title, current.description,
      current.is_free, current.status, current.updated_at
    ]);
    if (signature !== persistedMetaSignature) {
      persistedMetaSignature = signature;
      draft = tryoutForm(current);
      metaErrors = {};
    }
  });

  let subtestRows = $state<SubtestDraftRow[]>([]);
  let subtestErrors = $state<Record<string, string>>({});
  let subtestError = $state('');
  let subtestNotice = $state('');
  let savingSubtests = $state(false);
  let persistedSubtestSignature = '';
  let subtestKeyCounter = 0;
  const subtestRowsTotal = $derived(subtestRowsTotalDuration(subtestRows));
  const subtestRowsDirty = $derived(!subtestRowsEqual(subtestRows, orderedSubtests));

  $effect(() => {
    const current = tryout;
    if (!current) return;
    const signature = JSON.stringify(
      [...(current.subtests ?? [])]
        .sort((a, b) => a.order_index - b.order_index || a.id - b.id)
        .map((subtest) => [subtest.id, subtest.name, subtest.duration_minutes, subtest.order_index])
    );
    if (signature !== persistedSubtestSignature) {
      persistedSubtestSignature = signature;
      subtestRows = subtestRowsFromDetail(current.subtests ?? []);
      subtestErrors = {};
    }
  });

  function newSubtestKey(): string {
    subtestKeyCounter += 1;
    return `new-subtest-${subtestKeyCounter}`;
  }

  function markSubtestsEdited(): void {
    subtestNotice = '';
    subtestError = '';
  }

  function canEditSubtestsNow(): boolean {
    return (
      Boolean(tryout) &&
      canEditSubtestRows({
        published: tryout?.status === 'published',
        savingSubtests,
        deletingTryout,
        importerImporting
      })
    );
  }

  function addSubtestRow(): void {
    if (!canEditSubtestsNow()) return;
    subtestRows = [...subtestRows, { key: newSubtestKey(), name: '', duration_minutes: '' }];
    markSubtestsEdited();
  }

  function moveSubtest(index: number, direction: -1 | 1): void {
    if (!canEditSubtestsNow()) return;
    subtestRows = moveQuestion(subtestRows, index, direction);
    markSubtestsEdited();
  }

  function removeSubtestRow(index: number): void {
    if (!canEditSubtestsNow()) return;
    subtestRows = subtestRows.filter((_, rowIndex) => rowIndex !== index);
    subtestErrors = {};
    markSubtestsEdited();
  }

  function editSubtestRow(index: number, field: 'name' | 'duration_minutes', value: string): void {
    if (!canEditSubtestsNow()) return;
    const row = subtestRows[index];
    if (!row) return;
    subtestRows = subtestRows.map((item, rowIndex) =>
      rowIndex === index ? { ...item, [field]: value } : item
    );
    if (subtestErrors[`row-${index}-${field === 'name' ? 'name' : 'duration'}`]) {
      const next = { ...subtestErrors };
      delete next[`row-${index}-${field === 'name' ? 'name' : 'duration'}`];
      subtestErrors = next;
    }
    markSubtestsEdited();
  }

  function subtestQuestionCount(name: string): number {
    const trimmed = name.trim();
    if (!trimmed) return 0;
    return orderedSubtests.find((subtest) => subtest.name === trimmed)?.question_count ?? 0;
  }

  async function saveSubtests(): Promise<void> {
    if (!tryout || savingSubtests || deletingTryout || importerImporting) return;
    subtestError = '';
    subtestNotice = '';
    orderError = '';
    errorMessage = '';
    if (tryout.status === 'published') {
      subtestError = 'Subtes tryout published tidak dapat diubah; kembalikan status ke draft terlebih dahulu.';
      return;
    }
    const validation = validateSubtestRows(subtestRows, { published: false });
    subtestErrors = validation.errors;
    if (!validation.payload) {
      subtestError = validation.errors.form ?? 'Perbaiki isian subtes terlebih dahulu sebelum menyimpan.';
      return;
    }
    if (!subtestRowsDirty) {
      subtestNotice = 'Tidak ada perubahan subtes.';
      return;
    }
    savingSubtests = true;
    try {
      const updated = await replaceAssessmentSubtests(tryout.id, validation.payload);
      const total = validation.totalDuration ?? updated.duration_minutes;
      persistedSubtestSignature = '';
      const successNotice = validation.payload.length
        ? `Subtes berhasil disimpan (${validation.payload.length} subtes, total ${total} menit).`
        : 'Konfigurasi subtes dihapus; total durasi belum diatur.';
      let reloadError = '';
      try {
        await invalidateAll();
      } catch (error) {
        reloadError = `Subtes tersimpan, tetapi data tryout belum dapat dimuat ulang: ${adminErrorMessage(error)}`;
      }
      subtestErrors = {};
      subtestError = '';
      subtestNotice = '';
      notice = successNotice;
      if (reloadError) errorMessage = reloadError;
      activeDialog = null;
    } catch (error) {
      if (error instanceof ApiError && error.code === 'TRYOUT_PUBLISHED') {
        subtestError = 'Subtes tryout published tidak dapat diubah; ubah status ke draft terlebih dahulu.';
      } else {
        subtestError = assessmentError(error);
      }
    } finally {
      savingSubtests = false;
    }
  }

  let notice = $state('');
  let errorMessage = $state('');
  let orderError = $state('');
  let reordering = $state(false);
  let deletingId = $state<number | null>(null);
  let deletingTryout = $state(false);
  let importerOpen = $state(false);
  let importerImporting = $state(false);
  let importerTryoutId = $state<number | null>(null);
  let bulkTarget = $state<BulkQuestionStatusTarget | null>(null);
  let bulkProgress = $state<{ completed: number; total: number } | null>(null);

  beforeNavigate((navigation) => {
    if ((!importerImporting && bulkTarget === null) || navigation.willUnload) return;
    navigation.cancel();
    errorMessage = importerImporting
      ? 'Impor sedang berjalan; tunggu sampai selesai sebelum meninggalkan halaman.'
      : 'Tandai semua sedang berjalan; tunggu sampai selesai sebelum meninggalkan halaman.';
  });

  let editorOpen = $state(false);
  let editorLoading = $state(false);
  let editorSaving = $state(false);
  let editingId = $state<number | null>(null);
  let selectedQuestion = $state<AdminQuestion | null>(null);
  let editorError = $state('');
  let returnFocus: HTMLElement | null = null;
  let openGeneration = 0;

  const metaDraftDirty = $derived(
    tryout ? Object.keys(tryoutUpdatePayload(draft, tryout)).length > 0 : false
  );
  const dialogOpenBlocked = $derived(
    activeDialog !== null ||
    savingSubtests || savingMeta || deletingTryout || importerImporting ||
    reordering || editorOpen || editorSaving || deletingId !== null || bulkTarget !== null
  );
  const subtestsDialogBusy = $derived(savingSubtests || deletingTryout || importerImporting);
  const detailsDialogBusy = $derived(savingMeta || deletingTryout || importerImporting);
  const bulkStatusBlocked = $derived(
    bulkTarget !== null ||
    savingMeta || savingSubtests || deletingTryout || reordering ||
    importerImporting || editorOpen || editorSaving || editorLoading ||
    deletingId !== null || activeDialog !== null || questionsChanged
  );
  const bulkBlockedTitle = $derived(
    bulkTarget !== null
      ? 'Tandai semua sedang diproses.'
      : 'Selesaikan tindakan lain yang sedang berjalan terlebih dahulu.'
  );
  const bulkReadyDisabled = $derived(bulkStatusBlocked || draftCount === 0);
  const bulkDraftDisabled = $derived(bulkStatusBlocked || tryoutPublished || readyCount === 0);
  const bulkReadyTitle = $derived(
    bulkStatusBlocked ? bulkBlockedTitle : draftCount === 0 ? 'Tidak ada soal draft.' : undefined
  );
  const bulkDraftTitle = $derived(
    tryoutPublished
      ? 'Tryout published: soal tidak dapat ditandai draft.'
      : bulkStatusBlocked
        ? bulkBlockedTitle
        : readyCount === 0
          ? 'Tidak ada soal ready.'
          : undefined
  );

  let activeRouteTryoutId = untrack(() => data.tryoutId);
  $effect(() => {
    const id = data.tryoutId;
    if (id === activeRouteTryoutId) return;
    activeRouteTryoutId = id;
    pendingOrderIds = null;
    editorOpen = false;
    activeDialog = null;
    if (!importerImporting) {
      importerOpen = false;
      importerTryoutId = null;
      notice = '';
      errorMessage = '';
      orderError = '';
      metaError = '';
      metaNotice = '';
      persistedMetaSignature = '';
      subtestError = '';
      subtestNotice = '';
      subtestErrors = {};
      persistedSubtestSignature = '';
      pendingOrderIds = null;
    }
  });

  function resetSubtestDraft(): void {
    subtestRows = subtestRowsFromDetail(tryout?.subtests ?? []);
    subtestErrors = {};
    subtestError = '';
    subtestNotice = '';
  }

  function resetMetaDraft(): void {
    draft = tryoutForm(tryout ?? undefined);
    metaErrors = {};
    metaError = '';
    metaNotice = '';
  }

  function openSubtestsDialog(): void {
    if (!tryout || dialogOpenBlocked) return;
    resetSubtestDraft();
    activeDialog = 'subtests';
  }

  function closeSubtestsDialog(): void {
    if (savingSubtests || deletingTryout || importerImporting) return;
    if (subtestRowsDirty && !window.confirm('Tutup panel Subtes & durasi? Perubahan subtes yang belum disimpan akan hilang.')) return;
    activeDialog = null;
    resetSubtestDraft();
  }

  function openDetailsDialog(): void {
    if (!tryout || dialogOpenBlocked) return;
    resetMetaDraft();
    activeDialog = 'details';
  }

  function closeDetailsDialog(): void {
    if (savingMeta || deletingTryout || importerImporting) return;
    if (metaDraftDirty && !window.confirm('Tutup panel Detail & publikasi tryout? Perubahan yang belum disimpan akan hilang.')) return;
    activeDialog = null;
    resetMetaDraft();
  }


  function statusLabel(status: string): string {
    return status === 'published' ? 'Published' : 'Draft';
  }

  async function reloadAfter(successNotice: string): Promise<void> {
    pendingOrderIds = null;
    notice = successNotice;
    try {
      await invalidateAll();
    } catch (error) {
      errorMessage = `Perubahan tersimpan, tetapi daftar tryout belum dapat dimuat ulang: ${adminErrorMessage(error)}`;
    }
  }

  async function retryLoad(): Promise<void> {
    await invalidateAll();
  }

  async function runBulkStatus(target: BulkQuestionStatusTarget): Promise<void> {
    if (!tryout || bulkTarget !== null || bulkStatusBlocked) return;
    const questions = serverQuestions;
    const targets = bulkQuestionStatusTargets(questions, target);
    errorMessage = ''; orderError = ''; notice = '';
    if (target === 'draft' && tryout.status === 'published') {
      errorMessage = 'Soal tryout published tidak dapat ditandai draft; kembalikan status tryout ke draft terlebih dahulu.';
      return;
    }
    if (targets.length === 0) {
      notice = bulkQuestionStatusNoopNotice(target);
      return;
    }
    if (!window.confirm(bulkQuestionStatusConfirm(target, targets.length))) return;
    bulkTarget = target;
    bulkProgress = { completed: 0, total: targets.length };
    try {
      const result = await bulkUpdateQuestionStatus(
        questions,
        target,
        (id, input) => updateAdminQuestion(id, input),
        {
          onProgress: ({ completed, total }) => {
            bulkProgress = { completed, total };
          }
        }
      );
      bulkProgress = null;
      await reloadAfter(bulkQuestionStatusNotice(result));
    } finally {
      bulkProgress = null;
      bulkTarget = null;
    }
  }

  function move(index: number, direction: -1 | 1): void {
    if (reordering || bulkTarget !== null) return;
    pendingOrderIds = moveQuestion(displayOrderIds, index, direction);
    orderError = '';
    notice = '';
  }

  function cancelOrder(): void {
    if (bulkTarget !== null) return;
    pendingOrderIds = null;
    orderError = '';
  }

  async function saveOrder(): Promise<void> {
    if (!tryout || reordering || bulkTarget !== null) return;
    orderError = ''; notice = '';
    const ids = reorderQuestionIds(serverOrderIds, displayOrderIds);
    if (!ids) {
      orderError = 'Urutan baru harus berisi seluruh soal milik tryout ini tanpa duplikat.';
      return;
    }
    if (sameQuestionOrder(ids, serverOrderIds)) {
      pendingOrderIds = null;
      return;
    }
    reordering = true;
    try {
      await reorderAssessmentQuestions(tryout.id, ids);
      await reloadAfter('Urutan soal berhasil disimpan.');
    } catch (error) {
      orderError = assessmentError(error);
    } finally {
      reordering = false;
    }
  }

  async function removeQuestion(question: AssessmentTryoutQuestion): Promise<void> {
    if (deletingId !== null || bulkTarget !== null) return;
    if (!window.confirm(`Hapus soal #${question.id} (${question.subtest}) dari tryout ini? Tindakan ini tidak bisa dibatalkan.`)) return;
    deletingId = question.id; errorMessage = ''; orderError = ''; notice = '';
    try {
      await deleteAdminQuestion(question.id);
      await reloadAfter(`Soal #${question.id} berhasil dihapus dari tryout.`);
    } catch (error) {
      errorMessage = error instanceof ApiError && error.status === 409
        ? `Soal tidak dapat dihapus: ${error.message || 'masih direferensi data lain.'}`
        : assessmentError(error);
    } finally {
      deletingId = null;
    }
  }

  async function saveDetails(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (!tryout || savingMeta || deletingTryout || importerImporting) return;
    metaError = ''; metaNotice = '';
    errorMessage = '';
    metaErrors = validateTryoutForm(draft, readyCount, false);
    if (Object.keys(metaErrors).length) { queueMicrotask(() => errorSummary?.focus()); return; }
    const input = tryoutUpdatePayload(draft, tryout);
    if (!Object.keys(input).length) { metaNotice = 'Tidak ada perubahan detail.'; return; }
    savingMeta = true;
    try {
      const previousStatus = tryout.status;
      const updated = await updateAssessmentTryout(tryout.id, input);
      persistedMetaSignature = '';
      draft = tryoutForm(updated);
      metaErrors = {};
      metaError = '';
      metaNotice = '';
      const successNotice = input.status === 'published' && previousStatus !== 'published'
        ? 'Tryout berhasil dipublikasikan.'
        : input.status === 'draft' && previousStatus === 'published'
          ? 'Tryout dikembalikan ke draft.'
          : 'Detail tryout berhasil disimpan.';
      try {
        await invalidateAll();
      } catch (error) {
        errorMessage = `Perubahan tersimpan, tetapi data tryout belum dapat dimuat ulang: ${adminErrorMessage(error)}`;
      }
      notice = successNotice;
      activeDialog = null;
    } catch (error) {
      metaError = assessmentError(error);
      queueMicrotask(() => errorSummary?.focus());
    } finally {
      savingMeta = false;
    }
  }

  async function removeTryout(): Promise<void> {
    if (!tryout || deletingTryout || bulkTarget !== null) return;
    if (!window.confirm(`Hapus tryout “${tryout.title}” (#${tryout.id})? Tindakan ini tidak bisa dibatalkan. Tryout dengan attempt atau order tidak dapat dihapus.`)) return;
    deletingTryout = true; errorMessage = '';
    try {
      await deleteAssessmentTryout(tryout.id);
      await goto('/admin/tryouts');
    } catch (error) {
      errorMessage = assessmentError(error, 'tryout');
    } finally {
      deletingTryout = false;
    }
  }

  function openEditor(question: AssessmentTryoutQuestion | null, event?: MouseEvent): void {
    if (editorSaving || dialogOpenBlocked) return;
    returnFocus = event?.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    const generation = ++openGeneration;
    editorError = ''; errorMessage = ''; notice = '';
    selectedQuestion = null;
    editingId = question?.id ?? null;
    editorOpen = true;
    editorLoading = Boolean(question);
    if (!question) return;
    getAdminQuestion(question.id)
      .then((loaded) => {
        if (generation !== openGeneration) return;
        selectedQuestion = loaded;
      })
      .catch((error) => {
        if (generation !== openGeneration) return;
        editorError = assessmentError(error);
      })
      .finally(() => {
        if (generation === openGeneration) editorLoading = false;
      });
  }

  function closeEditor(): void {
    if (editorSaving) return;
    if (!window.confirm('Tutup editor? Perubahan yang belum disimpan akan hilang.')) return;
    openGeneration += 1;
    editorOpen = false;
    queueMicrotask(() => returnFocus?.focus());
  }

  async function saveQuestion(input: AdminQuestionInput): Promise<void> {
    if (editorSaving || !tryout) return;
    const contentError = questionContentValidationMessage([
      { label: 'Stem soal', html: input.stem },
      ...(input.options ?? []).map((option, index) => ({ label: `Isi opsi ${option.label || index + 1}`, html: option.content })),
      { label: 'Pembahasan', html: input.explanation ?? '' }
    ]);
    if (contentError) { editorError = contentError; return; }
    editorSaving = true; editorError = '';
    try {
      const editingTarget = editingId;
      const creating = editingTarget === null;
      const saved = creating
        ? await createAdminQuestion(questionCreateInputForTryout(tryout.id, input))
        : await updateAdminQuestion(editingTarget, input);
      const losesContent = losesQuestionRichContent(input.stem, saved.stem)
        || losesQuestionRichContent(input.explanation ?? '', saved.explanation ?? '')
        || (input.options ?? []).some((option) => losesQuestionRichContent(option.content, saved.options.find((received) => received.label === option.label)?.content ?? ''));
      const followUp = questionSaveFollowUp({
        creating,
        savedId: saved.id,
        savedStatus: saved.status,
        richContentLost: losesContent
      });
      if (followUp.updateEditingId) editingId = saved.id;
      editorError = followUp.editorError;
      if (!followUp.closeEditor) return;
      editorOpen = false;
      queueMicrotask(() => returnFocus?.focus());
      await reloadAfter(followUp.notice);
    } catch (error) {
      editorError = error instanceof ApiError && error.status === 409
        ? `Konflik data: ${error.message || 'perubahan bertentangan dengan data yang sudah ada.'}`
        : assessmentError(error);
    } finally {
      editorSaving = false;
    }
  }

  async function uploadImage(file: File): Promise<string> {
    validateQuestionImage(file);
    const form = new FormData();
    form.append('file', file);
    try {
      const result = await uploadAdminFile(form);
      resolveQuestionImageUrl(result.url, API_BASE_URL);
      return result.url;
    } catch (error) {
      editorError = adminErrorMessage(error);
      throw error;
    }
  }

  async function handleImported(): Promise<void> {
    await reloadAfter('Soal dari Markdown/ZIP berhasil ditambahkan ke tryout ini.');
  }

  function toggleImporter(): void {
    if (importerImporting || bulkTarget !== null) return;
    if (importerOpen) {
      importerOpen = false;
      importerTryoutId = null;
      return;
    }
    if (!tryout) return;
    importerTryoutId = tryout.id;
    importerOpen = true;
  }

  function modal(node: HTMLDialogElement): { destroy(): void } {
    node.showModal();
    return { destroy: () => { if (node.open) node.close(); } };
  }
</script>

<svelte:head>
  <title>{tryout ? `${tryout.title} | Tryout Admin Mahasigma` : 'Tryout | Admin Mahasigma'}</title>
  <meta name="description" content="Kelola detail, publikasi, dan soal milik satu tryout Mahasigma." />
</svelte:head>

{#snippet fieldError(field: string)}
  {#if metaErrors[field]}<p id={`tryout-${field}-error`} class="as-error">{metaErrors[field]}</p>{/if}
{/snippet}

<div class="assessment-page space-y-6 sm:space-y-8">
  <nav aria-label="Breadcrumb">
    <ol class="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
      <li>
        <a href="/admin/tryouts" class="inline-flex min-h-11 items-center gap-1.5 rounded-md font-semibold text-secondary-strong hover:underline">
          <ArrowLeft size={16} aria-hidden="true" />Tryout
        </a>
      </li>
      <li aria-hidden="true" class="text-border">/</li>
      <li aria-current="page" class="min-w-0 font-medium text-foreground [overflow-wrap:anywhere]">{tryout?.title ?? `Tryout #${data.tryoutId}`}</li>
    </ol>
  </nav>

  {#if !tryout}
    <ErrorBanner title="Detail tryout belum dapat dimuat" message={data.errorMessage ?? 'Data tryout tidak tersedia.'} />
    <button type="button" class="as-secondary" onclick={retryLoad}>Coba lagi</button>
  {:else}
    <header class="flex flex-wrap items-start justify-between gap-4">
      <div class="min-w-0">
        <p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Kelola tryout</p>
        <div class="mt-2 flex flex-wrap items-center gap-3">
          <h1 class="text-3xl font-bold tracking-tight [overflow-wrap:anywhere] sm:text-4xl">{tryout.title}</h1>
          <span class={`rounded-full border px-3 py-1 text-xs font-bold ${tryout.status === 'published' ? 'border-secondary/40 bg-surface text-secondary-strong' : 'border-amber-500/30 bg-amber-500/10 text-amber-700'}`}>{statusLabel(tryout.status)}</span>
        </div>
        <p class="mt-2 text-sm text-muted-foreground [overflow-wrap:anywhere]">#{tryout.id} · {tryout.slug} · {hasSubtests ? `${totalSubtestDuration} menit (${orderedSubtests.length} subtes)` : 'Durasi belum diatur'} · {tryout.is_free ? 'Gratis' : 'Berbayar'}</p>
        {#if tryout.description}<p class="mt-2 max-w-3xl whitespace-pre-line text-sm leading-relaxed text-muted-foreground [overflow-wrap:anywhere]">{tryout.description}</p>{/if}
      </div>
      <div class="flex flex-wrap gap-2">
        <a href="/admin/tryouts" class="as-secondary">Daftar tryout</a>
        <button type="button" class="as-danger" disabled={deletingTryout || savingMeta || reordering || importerImporting || bulkTarget !== null} onclick={removeTryout}>{deletingTryout ? 'Menghapus…' : 'Hapus tryout'}</button>
      </div>
    </header>

    {#if notice}<p role="status" class="as-card border-secondary/40 bg-surface text-sm font-semibold">{notice}</p>{/if}
    {#if errorMessage}<ErrorBanner title="Tindakan belum berhasil" message={errorMessage} />{/if}
    {#if data.errorMessage}<ErrorBanner title="Data tryout mungkin belum terbaru" message={data.errorMessage} />{/if}

    <section class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4" aria-label="Ringkasan tryout">
      <article class="as-card min-w-0">
        <p class="text-xs font-bold uppercase tracking-wide text-muted-foreground">Status tryout</p>
        <p class="mt-2 text-2xl font-bold">{statusLabel(tryout.status)}</p>
      </article>
      <article class="as-card min-w-0">
        <p class="text-xs font-bold uppercase tracking-wide text-muted-foreground">Durasi total</p>
        <p class="mt-2 text-2xl font-bold">{hasSubtests ? tryoutDurationLabel(totalSubtestDuration) : 'Belum diatur'}</p>
        {#if hasSubtests}<p class="as-hint">Dihitung otomatis dari jumlah durasi subtes.</p>{/if}
      </article>
      <article class="as-card min-w-0">
        <p class="text-xs font-bold uppercase tracking-wide text-muted-foreground">Jumlah soal</p>
        <p class="mt-2 text-2xl font-bold">{serverQuestions.length} soal</p>
      </article>
      <article class="as-card min-w-0">
        <p class="text-xs font-bold uppercase tracking-wide text-muted-foreground">Kesiapan publikasi</p>
        <p class="mt-2 text-2xl font-bold">{readyCount} ready · {draftCount} draft</p>
        {#if tryout.status === 'draft'}
          {#if publishBlockers.length}
            <ul class="mt-2 flex flex-wrap gap-1.5" aria-label="Penghalang publikasi">
              {#each publishBlockers as blocker}
                <li class="rounded-full border border-amber-500/30 bg-amber-500/10 px-2.5 py-1 text-xs font-semibold text-amber-800">{blocker}</li>
              {/each}
            </ul>
          {:else}
            <p class="mt-2"><span class="as-badge border border-secondary/30 text-secondary-strong">Siap dipublikasikan</span></p>
          {/if}
        {/if}
      </article>
    </section>

    <article
      class={`as-card relative min-w-0 transition-colors focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring ${dialogOpenBlocked ? 'opacity-70' : 'hover:border-secondary/60'}`}
      aria-labelledby="tryout-subtests-heading"
    >
      <div class="flex items-start justify-between gap-3">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h2 id="tryout-subtests-heading" class="text-xl font-bold">Subtes &amp; durasi</h2>
            {#if tryout.status === 'published'}
              <span class="inline-flex items-center gap-1 rounded-full border border-amber-500/30 bg-amber-500/10 px-2.5 py-1 text-xs font-bold text-amber-800"><Lock size={12} aria-hidden="true" />Terkunci</span>
            {/if}
          </div>
          <p class="mt-1 text-sm font-semibold text-foreground">
            {hasSubtests ? `${orderedSubtests.length} subtes · total ${totalSubtestDuration} menit` : 'Belum ada subtes'}
          </p>
        </div>
        <span class="pointer-events-none inline-flex shrink-0 items-center gap-1 rounded-xl border border-border bg-card px-3 py-2 text-sm font-bold text-secondary-strong" aria-hidden="true">
          {tryout.status === 'published' ? 'Lihat' : 'Atur'}<ChevronRight size={16} aria-hidden="true" />
        </span>
      </div>

      {#if hasSubtests}
        <ol class="mt-3 flex flex-wrap gap-1.5" aria-label="Ringkasan subtes">
          {#each orderedSubtests as subtest (subtest.id)}
            <li class="rounded-full border border-border bg-background px-2.5 py-1 text-xs font-semibold text-foreground [overflow-wrap:anywhere]">
              {subtest.name}<span class="font-normal text-muted-foreground"> · {subtest.duration_minutes} mnt</span>
            </li>
          {/each}
        </ol>
      {:else}
        <p class="mt-3 text-sm text-muted-foreground">Buka untuk menambahkan subtes pertama.</p>
      {/if}

      {#if unknownQuestionSubtests.length > 0 || (emptySubtests.length > 0 && tryout.status === 'draft')}
        <div class="mt-3 flex flex-wrap gap-1.5">
          {#if unknownQuestionSubtests.length > 0}
            <span class="rounded-full border border-destructive/30 bg-destructive/5 px-2.5 py-1 text-xs font-semibold text-destructive">{unknownQuestionSubtests.length} label subtes tidak terdaftar</span>
          {/if}
          {#if emptySubtests.length > 0 && tryout.status === 'draft'}
            <span class="rounded-full border border-amber-500/30 bg-amber-500/10 px-2.5 py-1 text-xs font-semibold text-amber-800">{emptySubtests.length} subtes belum ada soal</span>
          {/if}
        </div>
      {/if}

      <button
        type="button"
        class="absolute inset-0 z-10 cursor-pointer rounded-[inherit] focus-visible:outline-none"
        aria-label={`${tryout.status === 'published' ? 'Lihat' : 'Atur'} subtes & durasi${hasSubtests ? `, ${orderedSubtests.length} subtes total ${totalSubtestDuration} menit` : ', belum ada subtes'}`}
        aria-haspopup="dialog"
        disabled={dialogOpenBlocked}
        onclick={openSubtestsDialog}
      ></button>
    </article>

    <section class="as-card space-y-5" aria-labelledby="tryout-questions-heading">
      <div class="flex flex-wrap items-start justify-between gap-4">
        <div class="min-w-0">
          <h2 id="tryout-questions-heading" class="text-xl font-bold">Soal tryout</h2>
          <p role="status" aria-live="polite" aria-atomic="true" class="mt-1 text-sm font-semibold text-secondary-strong">
            {#if bulkProgress}
              <LoaderCircle size={14} class="mr-1 inline animate-spin" aria-hidden="true" />Memproses {bulkProgress.completed}/{bulkProgress.total}…
            {/if}
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button type="button" class="as-primary" disabled={editorSaving || deletingId !== null || !hasSubtests || bulkTarget !== null} title={hasSubtests ? undefined : 'Atur subtes terlebih dahulu sebelum menambah soal.'} onclick={(event) => openEditor(null, event)}><Plus size={18} aria-hidden="true" />Tambah soal</button>
          <button type="button" class="as-secondary" aria-expanded={importerOpen} aria-controls="tryout-importer" disabled={editorSaving || importerImporting || !hasSubtests || bulkTarget !== null} title={!hasSubtests ? 'Atur subtes terlebih dahulu sebelum mengimpor soal.' : importerImporting ? 'Impor sedang berjalan; panel tidak dapat ditutup sampai selesai.' : undefined} onclick={toggleImporter}><FileUp size={18} aria-hidden="true" />{importerOpen ? 'Tutup impor' : 'Impor Markdown/ZIP'}</button>
          <button type="button" class="as-secondary" disabled={bulkReadyDisabled} title={bulkReadyTitle} onclick={() => void runBulkStatus('ready')}>Tandai semua siap</button>
          <button type="button" class="as-secondary" disabled={bulkDraftDisabled} title={bulkDraftTitle} onclick={() => void runBulkStatus('draft')}>Tandai semua draft</button>
        </div>
      </div>

      {#if !hasSubtests}
        <p role="status" class="rounded-2xl border border-amber-500/30 bg-amber-500/5 px-4 py-3 text-sm leading-relaxed text-amber-800">
          Atur <strong>Subtes &amp; durasi</strong> terlebih dahulu sebelum menambah atau mengimpor soal.
        </p>
      {:else}
        <div class="flex flex-wrap items-center gap-1.5 text-xs leading-5 text-muted-foreground">
          <span class="font-semibold text-foreground">Subtes terkonfigurasi:</span>
          {#each configuredSubtestNames as name (name)}
            <code class="rounded-full border border-border bg-surface px-2.5 py-0.5 font-semibold text-foreground">{name}</code>
          {/each}
          <span>Label subtes soal wajib sama persis dengan salah satu nama di atas.</span>
        </div>
      {/if}

      <div class="space-y-2 rounded-2xl border border-border bg-background p-3 text-sm">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <Download size={16} class="shrink-0 text-secondary-strong" aria-hidden="true" />
          <span class="font-semibold">Unduh template:</span>
          <a href="/templates/template-soal.md" download="template-soal.md" class="font-semibold text-secondary-strong underline underline-offset-4 hover:text-primary">Template soal (.md)</a>
        </div>
        <p class="text-xs leading-5 text-muted-foreground">Untuk ZIP: simpan file Markdown sebagai <code>questions.md</code> di root + gambar di <code>figure/</code> atau <code>assets/</code>; referensi tetap <code>assets/gambar-1.png</code>.</p>
      </div>

      {#if orderError}<ErrorBanner title="Urutan soal belum tersimpan" message={orderError} />{/if}

      <div>
        <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
          <h3 class="font-bold">Urutan soal ({displayQuestions.length}){#if questionsChanged} <span class="as-hint font-normal">· belum disimpan</span>{/if}</h3>
          {#if questionsChanged}
            <div class="flex flex-wrap gap-2">
              <button type="button" class="as-secondary" disabled={reordering} onclick={cancelOrder}>Batalkan</button>
              <button type="button" class="as-primary" disabled={reordering} onclick={saveOrder}>{reordering ? 'Menyimpan…' : 'Simpan urutan'}</button>
            </div>
          {/if}
        </div>

        {#if !displayQuestions.length}
          <div class="rounded-2xl border border-dashed border-border bg-background p-5 text-sm leading-relaxed text-muted-foreground">
            <p class="font-semibold text-foreground">Belum ada soal di tryout ini.</p>
            <p class="mt-1">Draft boleh kosong; tambahkan lewat <strong>Tambah soal</strong> atau <strong>Impor Markdown/ZIP</strong>.</p>
          </div>
        {:else}
          <ol class="space-y-2" aria-label="Daftar soal tryout sesuai urutan">
            {#each displayQuestions as question, index (question.id)}
              {@const subtestOrder = orderedSubtests.findIndex((subtest) => subtest.name === question.subtest)}
              <li class="flex min-w-0 flex-col gap-3 rounded-2xl border border-border bg-background p-3 sm:flex-row sm:items-center sm:justify-between">
                <div class="flex min-w-0 items-start gap-3">
                  <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-surface text-sm font-bold" aria-hidden="true">{index + 1}</span>
                  <div class="min-w-0">
                    <div class="flex flex-wrap items-center gap-2">
                      <p class="text-sm font-bold [overflow-wrap:anywhere]">Soal #{question.id}</p>
                      <span class={`rounded-full border px-2.5 py-1 text-xs font-bold ${subtestOrder >= 0 ? 'border-secondary/30 bg-surface text-secondary-strong' : 'border-destructive/40 bg-destructive/5 text-destructive'}`}>
                        {subtestOrder >= 0 ? `Subtes ${subtestOrder + 1}: ${question.subtest}` : `Subtes tidak terdaftar: ${question.subtest}`}
                      </span>
                      <span class={`rounded-full border px-2.5 py-1 text-xs font-bold ${question.status === 'draft' ? 'border-amber-500/30 bg-amber-500/10 text-amber-700' : 'border-secondary/30 bg-surface text-secondary-strong'}`}>{question.status === 'draft' ? 'Draft' : 'Ready'}</span>
                    </div>
                    <p class="mt-1 text-xs text-muted-foreground">{tryoutQuestionTypeLabel(question.type)}</p>
                  </div>
                </div>
                <div class="flex flex-wrap gap-2">
                  <button type="button" class="as-secondary" aria-label={`Naikkan soal #${question.id}`} disabled={index === 0 || reordering || bulkTarget !== null} onclick={() => move(index, -1)}><ArrowUp size={16} aria-hidden="true" /><span class="sr-only">Naik</span></button>
                  <button type="button" class="as-secondary" aria-label={`Turunkan soal #${question.id}`} disabled={index === displayQuestions.length - 1 || reordering || bulkTarget !== null} onclick={() => move(index, 1)}><ArrowDown size={16} aria-hidden="true" /><span class="sr-only">Turun</span></button>
                  <button type="button" class="as-secondary" aria-label={`Edit soal #${question.id}`} disabled={editorSaving || deletingId !== null || bulkTarget !== null} onclick={(event) => openEditor(question, event)}><Edit3 size={16} aria-hidden="true" />Edit</button>
                  <button type="button" class="as-danger" aria-label={`Hapus soal #${question.id}`} disabled={deletingId !== null || editorSaving || bulkTarget !== null} onclick={() => removeQuestion(question)}>{deletingId === question.id ? 'Menghapus…' : 'Hapus'}</button>
                </div>
              </li>
            {/each}
          </ol>
        {/if}
      </div>
    </section>
  {/if}

  {#if importerOpen && importerTryoutId !== null}
    <div id="tryout-importer">
      <QuestionMarkdownImporter bind:importing={importerImporting} tryoutId={importerTryoutId} allowedSubtests={configuredSubtestNames} onImported={handleImported} />
    </div>
  {/if}

  {#if tryout}
    <article
      class={`as-card relative min-w-0 transition-colors focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-ring ${dialogOpenBlocked ? 'opacity-70' : 'hover:border-secondary/60'}`}
      aria-labelledby="tryout-detail-heading"
    >
      <div class="flex items-start justify-between gap-3">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h2 id="tryout-detail-heading" class="text-xl font-bold">Detail &amp; publikasi tryout</h2>
            <span class={`rounded-full border px-2.5 py-1 text-xs font-bold ${tryout.status === 'published' ? 'border-secondary/40 bg-surface text-secondary-strong' : 'border-amber-500/30 bg-amber-500/10 text-amber-700'}`}>{statusLabel(tryout.status)}</span>
          </div>
          <p class="mt-1 text-sm font-semibold text-foreground [overflow-wrap:anywhere]">{tryout.title}</p>
          <p class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
            <code class="rounded-md border border-border bg-background px-1.5 py-0.5 font-semibold text-foreground [overflow-wrap:anywhere]">{tryout.slug}</code>
            <span aria-hidden="true">·</span>
            <span>{tryout.is_free ? 'Gratis' : 'Berbayar'}</span>
            <span aria-hidden="true">·</span>
            <span>{tryout.description ? 'Ada deskripsi' : 'Tanpa deskripsi'}</span>
          </p>
          {#if tryout.description}
            <p class="mt-2 line-clamp-2 whitespace-pre-line text-sm text-muted-foreground [overflow-wrap:anywhere]">{tryout.description}</p>
          {/if}
          {#if tryout.status === 'draft'}
            {#if canPublish}
              <p class="mt-2 text-xs font-semibold text-secondary-strong">Siap dipublikasikan.</p>
            {:else}
              <p class="mt-2 text-xs font-semibold text-amber-800">{publishBlockers.length} penghalang publikasi — buka detail untuk melihat.</p>
            {/if}
          {/if}
        </div>
        <span class="pointer-events-none inline-flex shrink-0 items-center gap-1 rounded-xl border border-border bg-card px-3 py-2 text-sm font-bold text-secondary-strong" aria-hidden="true">
          Atur<ChevronRight size={16} aria-hidden="true" />
        </span>
      </div>

      <button
        type="button"
        class="absolute inset-0 z-10 cursor-pointer rounded-[inherit] focus-visible:outline-none"
        aria-label="Atur detail & publikasi tryout"
        aria-haspopup="dialog"
        disabled={dialogOpenBlocked}
        onclick={openDetailsDialog}
      ></button>
    </article>
  {/if}
</div>

{#if tryout && activeDialog === 'subtests'}
  <AssessmentDialog title="Subtes & durasi" busy={subtestsDialogBusy} onclose={closeSubtestsDialog}>
    {#if tryoutPublished}
      <div class="space-y-4">
        <p class="rounded-2xl border border-amber-500/30 bg-amber-500/5 px-4 py-3 text-sm leading-relaxed text-amber-800">
          Tryout <strong>published</strong>: subtes dan durasi terkunci. Kembalikan ke <strong>draft</strong> untuk mengubah.
        </p>
        {#if orderedSubtests.length === 0}
          <div class="rounded-2xl border border-dashed border-border bg-background p-5 text-sm text-muted-foreground">
            <p class="font-semibold text-foreground">Belum ada subtes terkonfigurasi.</p>
          </div>
        {:else}
          <ol class="space-y-2" aria-label="Daftar subtes (hanya baca)">
            {#each orderedSubtests as subtest (subtest.id)}
              <li class="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded-2xl border border-border bg-background p-3">
                <span class="min-w-0 font-semibold [overflow-wrap:anywhere]">{subtest.name}</span>
                <span class="flex flex-wrap items-center gap-1.5 text-xs">
                  <span class="rounded-full border border-border px-2.5 py-1 font-semibold">{subtest.duration_minutes} menit</span>
                  <span class={`rounded-full border px-2.5 py-1 font-bold ${subtest.question_count > 0 ? 'border-secondary/30 bg-surface text-secondary-strong' : 'border-amber-500/30 bg-amber-500/10 text-amber-700'}`}>
                    {subtest.question_count > 0 ? `${subtest.question_count} soal` : 'Belum ada soal'}
                  </span>
                </span>
              </li>
            {/each}
          </ol>
        {/if}
        <p class="border-t border-border pt-4 text-sm font-semibold">Total durasi: {orderedSubtests.length > 0 ? `${totalSubtestDuration} menit` : 'Belum diatur'}</p>
        {#if unknownQuestionSubtests.length > 0}
          <p role="alert" class="rounded-2xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm leading-relaxed text-destructive">
            Label subtes tidak terdaftar: <strong>{unknownQuestionSubtests.join(', ')}</strong>. Edit soal atau tambahkan subtes tersebut.
          </p>
        {/if}
      </div>
    {:else}
      <div class="space-y-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="text-xs leading-5 text-muted-foreground">Urutan dan durasi subtes; tiap subtes punya timer mandiri.</p>
          <button type="button" class="as-secondary" disabled={savingSubtests || deletingTryout || importerImporting || tryout.status === 'published'} onclick={addSubtestRow}><Plus size={18} aria-hidden="true" />Tambah subtes</button>
        </div>

        <details class="rounded-2xl border border-border bg-background px-4 py-3">
          <summary class="cursor-pointer text-xs font-semibold text-muted-foreground">Aturan subtes</summary>
          <ul class="mt-2 list-disc space-y-1 pl-5 text-xs leading-5 text-muted-foreground">
            <li>Daftar kosong diperbolehkan saat draft.</li>
            <li>Mengganti daftar subtes tidak mengubah label subtes soal yang sudah ada.</li>
          </ul>
        </details>

        {#if subtestError}<ErrorBanner title="Subtes belum tersimpan" message={subtestError} />{/if}
        {#if subtestNotice}<p role="status" class="rounded-2xl bg-surface p-3 text-sm font-semibold">{subtestNotice}</p>{/if}
        {#if unknownQuestionSubtests.length > 0}
          <p role="alert" class="rounded-2xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm leading-relaxed text-destructive">
            Label subtes tidak terdaftar: <strong>{unknownQuestionSubtests.join(', ')}</strong>. Edit soal atau tambahkan subtes tersebut.
          </p>
        {/if}
        {#if emptySubtests.length > 0}
          <p class="rounded-2xl border border-amber-500/30 bg-amber-500/5 px-4 py-3 text-sm leading-relaxed text-amber-800">
            Subtes belum memiliki soal: <strong>{emptySubtests.join(', ')}</strong>. Tambahkan minimal satu soal ready sebelum publikasi.
          </p>
        {/if}

        <fieldset disabled={savingSubtests || deletingTryout || importerImporting || tryout.status === 'published'} class="space-y-3">
          <legend class="sr-only">Daftar subtes terurut</legend>
          {#if subtestRows.length === 0}
            <div class="rounded-2xl border border-dashed border-border bg-background p-5 text-sm leading-relaxed text-muted-foreground">
              <p class="font-semibold text-foreground">Belum ada subtes terkonfigurasi.</p>
              <p class="mt-1">Tambahkan minimal satu subtes untuk mulai membuat soal.</p>
            </div>
          {:else}
            <ol class="space-y-2" aria-label="Daftar subtes sesuai urutan">
              {#each subtestRows as row, index (row.key)}
                {@const nameError = subtestErrors[`row-${index}-name`]}
                {@const durationError = subtestErrors[`row-${index}-duration`]}
                {@const questionCount = subtestQuestionCount(row.name)}
                <li class="flex min-w-0 flex-col gap-3 rounded-2xl border border-border bg-background p-3 lg:flex-row lg:items-start lg:justify-between">
                  <div class="grid min-w-0 flex-1 gap-3 sm:grid-cols-[minmax(0,1fr)_10rem]">
                    <label class="block min-w-0">
                      <span class="as-label">Nama subtes #{index + 1} *</span>
                      <input
                        class="as-input"
                        value={row.name}
                        maxlength="100"
                        placeholder="Contoh: Penalaran Umum"
                        aria-invalid={Boolean(nameError)}
                        aria-describedby={nameError ? `subtest-${index}-name-error` : undefined}
                        oninput={(event) => editSubtestRow(index, 'name', event.currentTarget.value)}
                      />
                      {#if nameError}<p id={`subtest-${index}-name-error`} class="as-error">{nameError}</p>{/if}
                    </label>
                    <label class="block min-w-0">
                      <span class="as-label">Durasi (menit) *</span>
                      <input
                        class="as-input"
                        type="text"
                        inputmode="numeric"
                        value={row.duration_minutes}
                        placeholder="15"
                        aria-invalid={Boolean(durationError)}
                        aria-describedby={durationError ? `subtest-${index}-duration-error` : undefined}
                        oninput={(event) => editSubtestRow(index, 'duration_minutes', event.currentTarget.value)}
                      />
                      {#if durationError}<p id={`subtest-${index}-duration-error`} class="as-error">{durationError}</p>{/if}
                    </label>
                  </div>
                  <div class="flex flex-wrap items-center gap-2 lg:pt-6">
                    <span class={`rounded-full border px-2.5 py-1 text-xs font-bold ${questionCount > 0 ? 'border-secondary/30 bg-surface text-secondary-strong' : 'border-amber-500/30 bg-amber-500/10 text-amber-700'}`}>
                      {questionCount > 0 ? `${questionCount} soal` : 'Belum ada soal'}
                    </span>
                    <button type="button" class="as-secondary" aria-label={`Naikkan subtes ${index + 1}`} disabled={index === 0 || savingSubtests || importerImporting} onclick={() => moveSubtest(index, -1)}><ArrowUp size={16} aria-hidden="true" /><span class="sr-only">Naik</span></button>
                    <button type="button" class="as-secondary" aria-label={`Turunkan subtes ${index + 1}`} disabled={index === subtestRows.length - 1 || savingSubtests || importerImporting} onclick={() => moveSubtest(index, 1)}><ArrowDown size={16} aria-hidden="true" /><span class="sr-only">Turun</span></button>
                    <button type="button" class="as-danger" aria-label={`Hapus subtes ${index + 1}`} disabled={savingSubtests || importerImporting} onclick={() => removeSubtestRow(index)}><X size={16} aria-hidden="true" />Hapus</button>
                  </div>
                </li>
              {/each}
            </ol>
          {/if}

          <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4">
            <div class="text-sm">
              <p class="font-semibold text-foreground">Total durasi: {subtestRowsTotal !== null ? `${subtestRowsTotal} menit` : 'belum valid'}</p>
              <p class="as-hint">{subtestRowsDirty ? 'Perubahan subtes belum disimpan.' : 'Subtes sesuai data tersimpan.'}</p>
            </div>
            <button type="button" class="as-primary" disabled={savingSubtests || deletingTryout || importerImporting || tryout.status === 'published'} onclick={() => void saveSubtests()}>{savingSubtests ? 'Menyimpan…' : 'Simpan subtes'}</button>
          </div>
        </fieldset>
      </div>
    {/if}
  </AssessmentDialog>
{:else if tryout && activeDialog === 'details'}
  <AssessmentDialog title="Detail & publikasi tryout" busy={detailsDialogBusy} onclose={closeDetailsDialog}>
    {#if metaNotice}<p role="status" class="mb-4 rounded-2xl bg-surface p-3 text-sm font-semibold">{metaNotice}</p>{/if}
    <form onsubmit={saveDetails} novalidate>
      {#if metaError || Object.keys(metaErrors).length}
        <div bind:this={errorSummary} tabindex="-1" role="alert" class="mb-5 rounded-2xl border border-destructive p-4">
          <p class="font-bold">Detail belum tersimpan</p>
          {#if metaError}<p class="mt-2 text-sm">{metaError}</p>{/if}
          <ul class="mt-2 text-sm">{#each Object.entries(metaErrors) as [field, message]}<li><a class="underline" href={`#tryout-${field}`}>{message}</a></li>{/each}</ul>
        </div>
      {/if}
      <fieldset disabled={savingMeta || deletingTryout} class="grid gap-4 sm:grid-cols-2">
        <legend class="mb-4 font-bold">Detail tryout</legend>
        <label><span class="as-label">Slug *</span><input id="tryout-slug" class="as-input" bind:value={draft.slug} aria-invalid={!!metaErrors.slug} aria-describedby={metaErrors.slug ? 'tryout-slug-error' : undefined} required />{@render fieldError('slug')}</label>
        <label><span class="as-label">Judul *</span><input id="tryout-title" class="as-input" bind:value={draft.title} aria-invalid={!!metaErrors.title} aria-describedby={metaErrors.title ? 'tryout-title-error' : undefined} required />{@render fieldError('title')}</label>
        <label class="sm:col-span-2"><span class="as-label">Deskripsi</span><textarea id="tryout-description" class="as-input min-h-24" bind:value={draft.description} rows="3"></textarea><span class="as-hint block">Teks biasa; kosongkan untuk menghapus deskripsi.</span></label>
        <label>
          <span class="as-label">Status *</span>
          <select id="tryout-status" class="as-input" bind:value={draft.status} aria-invalid={!!metaErrors.status} aria-describedby={`tryout-status-help${metaErrors.status ? ' tryout-status-error' : ''}`}>
            <option value="draft">Draft</option>
            <option value="published" disabled={!canPublish && draft.status !== 'published'}>Published</option>
          </select>
          <span id="tryout-status-help" class="as-hint block">{serverQuestions.length} soal · {readyCount} ready · {draftCount} draft{hasSubtests ? ` · ${orderedSubtests.length} subtes` : ''}.</span>
          {#if tryout.status === 'draft' && !canPublish}
            <span class="as-hint block text-amber-800">Belum bisa dipublikasikan: {publishBlockers.join(' ')}</span>
          {/if}
          {@render fieldError('status')}
        </label>
        <label class="flex min-h-11 items-center gap-3 sm:col-span-2"><input type="checkbox" bind:checked={draft.is_free} /><span class="text-sm font-semibold">Tryout gratis</span></label>
        <div class="flex flex-wrap justify-end gap-2 border-t border-border pt-4 sm:col-span-2"><button type="submit" class="as-primary">{savingMeta ? 'Menyimpan…' : 'Simpan detail'}</button></div>
      </fieldset>
    </form>
  </AssessmentDialog>
{/if}

{#if editorOpen}
  <dialog use:modal aria-labelledby="question-editor-title" oncancel={(event) => { event.preventDefault(); closeEditor(); }} class="fixed inset-0 z-50 m-auto h-[100dvh] max-h-none w-full max-w-none border-0 bg-card p-0 text-foreground backdrop:bg-primary/30 backdrop:backdrop-blur-sm sm:h-[94dvh] sm:w-[min(1100px,94vw)] sm:rounded-3xl sm:border sm:border-border">
    <div class="sticky top-0 z-20 flex items-start justify-between gap-4 border-b border-border bg-card px-5 py-4 sm:px-7">
      <div>
        <h2 id="question-editor-title" class="text-xl font-bold tracking-tight">{editingId ? `Edit soal #${editingId}` : 'Tambah soal baru'}</h2>
        <p class="mt-1 text-xs text-muted-foreground">{editingId ? `Bagian dari tryout #${tryout?.id}` : `Akan ditambahkan ke tryout #${tryout?.id} · Ketik / untuk menyisipkan blok.`}</p>
      </div>
      <button type="button" onclick={closeEditor} disabled={editorSaving} aria-label="Tutup editor soal" class="grid size-11 shrink-0 place-items-center rounded-xl border border-border hover:bg-surface disabled:opacity-60"><X size={18} aria-hidden="true" /></button>
    </div>
    <div class="p-5 sm:p-7">
      {#if editorLoading}
        <p role="status" class="flex min-h-32 items-center gap-3 text-sm text-muted-foreground"><LoaderCircle size={20} class="animate-spin" aria-hidden="true" />Memuat editor…</p>
      {:else if editingId !== null && !selectedQuestion}
        <ErrorBanner title="Soal belum dapat dimuat" message={editorError || 'Data soal tidak tersedia.'} />
      {:else}
        <QuestionEditor question={selectedQuestion} busy={editorSaving} error={editorError} subtestOptions={configuredSubtestNames} onSave={saveQuestion} onCancel={closeEditor} onFileUpload={uploadImage} />
      {/if}
    </div>
  </dialog>
{/if}
