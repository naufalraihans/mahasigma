<script lang="ts">
  import { LoaderCircle, RefreshCw, Upload } from 'lucide-svelte';
  import { createAdminQuestion, uploadAdminFile } from '#lib/api/endpoints/admin.ts';
  import { API_BASE_URL } from '#lib/api/env.ts';
  import { adminErrorMessage } from '#lib/admin/helpers.ts';
  import {
    markdownSourceAssetReset,
    markdownSourceFileError,
    questionParseFailureMessage,
    takeSelectedFile,
    takeSelectedFiles,
    zipPackageFileError
  } from '#lib/admin/question-import-ui.ts';
  import { questionCreateInputForTryout } from '#lib/admin/assessments/helpers.ts';
  import { losesQuestionRichContent, resolveQuestionImageUrl } from '#lib/question/content.ts';
  import { extractQuestionZipPackage } from '#lib/question/zip-package.ts';
  import {
    parseQuestionMarkdown,
    planQuestionMarkdownAssets,
    questionMarkdownAssetReferences,
    questionMarkdownAssetSelectionErrors,
    questionMarkdownImportReadiness,
    questionMarkdownPreviewWithPendingAssets,
    questionMarkdownSourceFingerprint,
    questionMarkdownSizeError,
    questionMarkdownUploadConfirmed,
    runQuestionMarkdownImportGuarded,
    uploadQuestionMarkdownAssets,
    type MarkdownImportOutcome,
    type MarkdownImportQuestion,
    type MarkdownImportResult
  } from '#lib/question/markdown-import.ts';
  import EdraQuestionContent from '#lib/question/EdraQuestionContent.svelte';

  type SourceImportSnapshot = {
    outcome: MarkdownImportOutcome;
    createdByKey: Record<string, { id: number; status: 'draft' | 'ready'; richContentLost: boolean }>;
    unknownByKey: Record<string, string>;
    blocked: boolean;
  };
  type SessionUpload = { ref: string; url: string; confirmed: boolean };
  type Props = { tryoutId: number; onImported: () => Promise<void>; importing?: boolean; allowedSubtests?: string[] };
  let { tryoutId, onImported, importing = $bindable(false), allowedSubtests = [] }: Props = $props();
  const sourceGuardCopy = 'Source yang sama sudah diimpor atau statusnya belum diketahui di sesi ini; impor ulang identik diblokir. Periksa daftar soal tryout terlebih dahulu.';
  let sourceText = $state('');
  let parsedSource = $state('');
  let filename = $state('');
  let parsed = $state<MarkdownImportResult | null>(null);
  let outcome = $state<MarkdownImportOutcome | null>(null);
  let createdByKey = $state<Record<string, { id: number; status: 'draft' | 'ready'; richContentLost: boolean }>>({});
  let unknownByKey = $state<Record<string, string>>({});
  let sourceImportHistory = $state<Record<string, SourceImportSnapshot>>({});
  let sourceFingerprint = $state('');
  let sourceGuardMessage = $state('');
  const attemptedSourceFingerprints = new Set<string>();
  let fileError = $state('');
  let refreshError = $state('');
  let selectedAssets = $state.raw<File[]>([]);
  let assetUrls = $state<Record<string, string>>({});
  let assetErrors = $state<Record<string, string>>({});
  let sessionUploads = $state<SessionUpload[]>([]);
  let assetPersistenceNotice = $state('');
  let assetFileInput = $state<HTMLInputElement | null>(null);
  let assetFolderInput = $state<HTMLInputElement | null>(null);
  let zipInput = $state<HTMLInputElement | null>(null);
  let zipBusy = $state(false);
  let selectionGeneration = 0;

  $effect(() => {
    if (!importing) return;
    const warnBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = '';
    };
    window.addEventListener('beforeunload', warnBeforeUnload);
    return () => window.removeEventListener('beforeunload', warnBeforeUnload);
  });

  const hasUnparsedChanges = $derived(sourceText !== parsedSource);
  const differsFromPreviouslyImportedSource = $derived(
    Object.keys(sourceImportHistory).length > 0 && Boolean(sourceFingerprint) && !sourceImportHistory[sourceFingerprint]
  );
  const sourceSizeError = $derived(questionMarkdownSizeError(sourceText));
  const referencedAssets = $derived(questionMarkdownAssetReferences(parsedSource));
  const assetPlan = $derived(planQuestionMarkdownAssets(referencedAssets, selectedAssets));
  const pendingAssets = $derived(assetPlan.items.filter((item) => item.status === 'ready' && item.file && !assetUrls[item.ref]));
  const blockingAssetErrors = $derived(questionMarkdownAssetSelectionErrors(assetPlan));
  const hasBlockingAssetErrors = $derived(Object.keys(blockingAssetErrors).length > 0);
  const assetsEligibleForUpload = $derived(
    !hasBlockingAssetErrors && assetPlan.allReferencedReady && assetPlan.missingRefs.length === 0
  );
  const eligiblePendingAssets = $derived(assetsEligibleForUpload ? pendingAssets : []);
  const readiness = $derived(
    parsed && parsedSource === sourceText
      ? questionMarkdownImportReadiness({
          source: parsedSource,
          imageUrls: assetUrls,
          pendingRefs: eligiblePendingAssets.map((item) => item.ref),
          handledKeys: [...Object.keys(createdByKey), ...Object.keys(unknownByKey)],
          blockingAssetErrors,
          allowedSubtests
        })
      : null
  );
  const importableCount = $derived(readiness?.importableCount ?? 0);
  const pendingUploadRefs = $derived(readiness?.pendingUploadRefs ?? []);
  const pendingUploadCount = $derived(pendingUploadRefs.length);
  const pendingPreviewRefs = $derived(eligiblePendingAssets.map((item) => item.ref));
  const displayParsed = $derived.by(() => {
    if (!parsed) return null;
    if (!pendingPreviewRefs.length || parsedSource !== sourceText) return parsed;
    return questionMarkdownPreviewWithPendingAssets(
      parsedSource,
      assetUrls,
      pendingPreviewRefs,
      allowedSubtests
    );
  });
  const canAttemptImport = $derived(Boolean(readiness?.canImport));
  const importBlockedReason = $derived.by(() => {
    if (!parsed || hasUnparsedChanges || sourceSizeError || sourceGuardMessage || canAttemptImport) return '';
    if (hasBlockingAssetErrors) {
      return readiness?.blockedReason || 'Pilihan aset gambar tidak valid atau ambigu; perbaiki pilihan aset sebelum impor.';
    }
    if (assetPlan.missingRefs.length > 0) {
      return 'Tidak ada soal yang dapat diimpor; lengkapi gambar yang dirujuk yang belum dipilih. Tidak ada gambar yang diunggah.';
    }
    return readiness?.blockedReason || 'Tidak ada soal yang dapat diimpor; tidak ada gambar yang diunggah.';
  });
  let lastAllowedSubtestsKey = '';
  $effect(() => {
    const key = JSON.stringify(allowedSubtests ?? []);
    if (key === lastAllowedSubtestsKey) return;
    lastAllowedSubtestsKey = key;
    if (parsed && parsedSource === sourceText) void parseSourceSafely({ preserveAssetErrors: true });
  });

  const unconfirmedSessionUploads = $derived(sessionUploads.filter((item) => !item.confirmed));

  function assetPreviewSrc(url: string): string {
    try {
      return resolveQuestionImageUrl(url, API_BASE_URL);
    } catch {
      return '';
    }
  }

  function clearStaleErrors(): void {
    fileError = '';
    assetErrors = {};
  }

  function recordSessionUploads(uploaded: Array<{ ref: string; url: string }>): void {
    const knownUrls = new Set(sessionUploads.map((item) => item.url));
    const additions = uploaded
      .filter((item) => !knownUrls.has(item.url))
      .map((item) => ({ ref: item.ref, url: item.url, confirmed: false }));
    if (additions.length) sessionUploads = [...sessionUploads, ...additions];
  }

  function confirmSessionUploads(questions: MarkdownImportQuestion[], created: typeof createdByKey): void {
    if (!sessionUploads.some((item) => !item.confirmed)) return;
    sessionUploads = sessionUploads.map((item) =>
      !item.confirmed && questionMarkdownUploadConfirmed(item.url, questions, created)
        ? { ...item, confirmed: true }
        : item
    );
  }

  async function parseCurrentSource(options: { preserveAssetErrors?: boolean } = {}): Promise<void> {
    if (!options.preserveAssetErrors) clearStaleErrors();
    const source = sourceText;
    if (sourceSizeError) {
      parsed = null;
      parsedSource = sourceText;
      outcome = null;
      sourceGuardMessage = '';
      return;
    }
    const fingerprint = await questionMarkdownSourceFingerprint(source);
    if (sourceText !== source) return;
    sourceFingerprint = fingerprint;
    parsed = parseQuestionMarkdown(source, { imageUrls: assetUrls, allowedSubtests });
    parsedSource = source;
    const previous = sourceImportHistory[sourceFingerprint];
    outcome = previous?.outcome ?? null;
    createdByKey = previous?.createdByKey ?? {};
    unknownByKey = previous?.unknownByKey ?? {};
    sourceGuardMessage = (previous?.blocked || attemptedSourceFingerprints.has(sourceFingerprint))
      ? sourceGuardCopy
      : '';
    refreshError = '';
  }

  async function parseSourceSafely(options: { preserveAssetErrors?: boolean } = {}): Promise<void> {
    if (importing) return;
    try {
      await parseCurrentSource(options);
    } catch (error) {
      fileError = questionParseFailureMessage(error);
    }
  }

  async function chooseFile(event: Event): Promise<void> {
    if (importing) return;
    const input = event.currentTarget as HTMLInputElement;
    const file = takeSelectedFile(input);
    if (!file) return;
    const generation = ++selectionGeneration;
    zipBusy = false;
    fileError = '';
    refreshError = '';
    assetErrors = {};
    const validationError = markdownSourceFileError(file);
    if (validationError) {
      fileError = validationError;
      return;
    }
    let text: string;
    try {
      const bytes = await file.arrayBuffer();
      if (generation !== selectionGeneration) return;
      try {
        text = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
      } catch {
        if (generation === selectionGeneration) fileError = 'File tidak dapat dibaca sebagai UTF-8 yang valid.';
        return;
      }
    } catch {
      if (generation === selectionGeneration) fileError = 'File Markdown tidak dapat dibaca dari perangkat.';
      return;
    }
    if (generation !== selectionGeneration) return;
    const assetReset = markdownSourceAssetReset({
      selectedAssetCount: selectedAssets.length,
      uploadedUrlCount: Object.keys(assetUrls).length
    });
    if (assetReset.clearSelectedAssets) selectedAssets = [];
    if (assetReset.clearUploadedUrls) assetUrls = {};
    assetPersistenceNotice = assetReset.notice;
    sourceText = text;
    filename = file.name;
    await parseSourceSafely();
  }

  async function chooseZip(event: Event): Promise<void> {
    if (importing) return;
    const input = event.currentTarget as HTMLInputElement;
    const file = takeSelectedFile(input);
    if (!file) return;
    const generation = ++selectionGeneration;
    zipBusy = false;
    fileError = '';
    refreshError = '';
    assetErrors = {};
    const validationError = zipPackageFileError(file);
    if (validationError) {
      fileError = validationError;
      return;
    }
    zipBusy = true;
    try {
      const bytes = new Uint8Array(await file.arrayBuffer());
      if (generation !== selectionGeneration) return;
      // Extraction happens entirely in memory before any form state changes.
      const extracted = await extractQuestionZipPackage(bytes);
      if (generation !== selectionGeneration) return;
      const hadUploads = Object.keys(assetUrls).length > 0;
      assetUrls = {};
      assetPersistenceNotice = hadUploads
        ? 'Paket ZIP baru dipilih; URL unggahan sebelumnya tidak dipakai lagi. File terunggah tetap tersimpan di server (tidak dihapus otomatis).'
        : '';
      selectedAssets = extracted.assets;
      sourceText = extracted.markdown;
      filename = `${file.name} (questions.md)`;
      await parseSourceSafely();
    } catch (error) {
      if (generation !== selectionGeneration) return;
      fileError = error instanceof Error ? error.message : 'Paket ZIP tidak dapat diekstrak.';
    } finally {
      if (generation === selectionGeneration) zipBusy = false;
    }
  }

  async function chooseAssets(event: Event): Promise<void> {
    if (importing) return;
    const input = event.currentTarget as HTMLInputElement;
    const files = takeSelectedFiles(input);
    if (!files.length) return;
    const generation = ++selectionGeneration;
    zipBusy = false;
    const hadUploads = Object.keys(assetUrls).length > 0;
    clearStaleErrors();
    selectedAssets = files;
    assetUrls = {};
    assetPersistenceNotice = hadUploads
      ? 'Pilihan aset berubah; URL unggahan sebelumnya tidak dipakai lagi. File terunggah tetap tersimpan di server (tidak dihapus otomatis).'
      : '';
    if (sourceText && parsedSource === sourceText && generation === selectionGeneration) await parseSourceSafely();
  }

  async function clearAssets(): Promise<void> {
    if (importing) return;
    const hadUploads = Object.keys(assetUrls).length > 0;
    clearStaleErrors();
    selectedAssets = [];
    assetUrls = {};
    assetPersistenceNotice = hadUploads
      ? 'Pilihan aset dihapus; gambar terunggah tetap tersimpan di server (tidak dihapus otomatis).'
      : '';
    if (assetFileInput) assetFileInput.value = '';
    if (assetFolderInput) assetFolderInput.value = '';
    if (zipInput) zipInput.value = '';
    if (sourceText && parsedSource === sourceText) await parseSourceSafely();
  }

  async function importReadyQuestions(): Promise<void> {
    if (importing || zipBusy || !parsed || hasUnparsedChanges || sourceSizeError || sourceGuardMessage) return;
    const targetTryoutId = tryoutId;
    if (!Number.isSafeInteger(targetTryoutId) || targetTryoutId < 1) {
      fileError = 'Tryout tujuan tidak valid; impor dibatalkan dan tidak ada soal yang dikirim.';
      return;
    }
    const previousOutcome = outcome;
    importing = true;
    fileError = '';
    refreshError = '';
    assetErrors = {};
    assetPersistenceNotice = '';
    try {
      const source = sourceText;
      const fingerprintBeforeUpload = await questionMarkdownSourceFingerprint(source);
      if (sourceText !== source || sourceSizeError) return;
      if (attemptedSourceFingerprints.has(fingerprintBeforeUpload)
        || sourceImportHistory[fingerprintBeforeUpload]?.blocked
        || sourceGuardMessage) {
        sourceGuardMessage = sourceGuardCopy;
        return;
      }

      const plan = planQuestionMarkdownAssets(questionMarkdownAssetReferences(source), selectedAssets);
      const blockingErrors = questionMarkdownAssetSelectionErrors(plan);
      if (Object.keys(blockingErrors).length) {
        assetErrors = blockingErrors;
        return;
      }

      const pendingPlanItems = plan.items.filter((item) => item.status === 'ready' && item.file && !assetUrls[item.ref]);
      const assetsEligible = plan.allReferencedReady && plan.missingRefs.length === 0;
      const importReadiness = questionMarkdownImportReadiness({
        source,
        imageUrls: assetUrls,
        pendingRefs: assetsEligible ? pendingPlanItems.map((item) => item.ref) : [],
        handledKeys: [...Object.keys(createdByKey), ...Object.keys(unknownByKey)],
        blockingAssetErrors: blockingErrors,
        allowedSubtests
      });
      if (!importReadiness.canImport) return;
      const uploadRefs = new Set(importReadiness.pendingUploadRefs);
      const pending = pendingPlanItems
        .filter((item) => uploadRefs.has(item.ref))
        .map((item) => ({ ref: item.ref, file: item.file as File }));
      if (pending.length > 0) {
        const uploadResult = await uploadQuestionMarkdownAssets(
          pending,
          (file) => {
            const form = new FormData();
            form.append('file', file);
            return uploadAdminFile(form);
          },
          (error) => adminErrorMessage(error)
        );
        assetErrors = { ...uploadResult.errors };
        if (uploadResult.uploaded.length) {
          assetUrls = { ...assetUrls, ...uploadResult.urls };
          recordSessionUploads(uploadResult.uploaded);
          await parseCurrentSource({ preserveAssetErrors: true });
          if (sourceGuardMessage) return;
        }
      }

      if (!parsed || parsedSource !== sourceText) return;
      const remainingQuestions = parsed.questions.filter((question) => question.importable && !createdByKey[question.key] && !unknownByKey[question.key]);
      if (!remainingQuestions.length) return;

      const guarded = await runQuestionMarkdownImportGuarded(
        sourceText,
        attemptedSourceFingerprints,
        remainingQuestions,
        (input) => createAdminQuestion(questionCreateInputForTryout(targetTryoutId, input)),
        losesQuestionRichContent
      );
      if (guarded.blocked) {
        sourceGuardMessage = sourceGuardCopy;
        return;
      }
      const imported = guarded.outcome;
      createdByKey = {
        ...createdByKey,
        ...Object.fromEntries(imported.created.map((item) => [item.key, { id: item.id, status: item.status, richContentLost: item.richContentLost }]))
      };
      unknownByKey = {
        ...unknownByKey,
        ...Object.fromEntries(imported.unknown.map((item) => [item.key, item.message]))
      };
      outcome = {
        created: [...(previousOutcome?.created ?? []), ...imported.created],
        rejected: [
          ...(previousOutcome?.rejected.filter((item) => ![
            ...imported.created.map((next) => next.key),
            ...imported.rejected.map((next) => next.key),
            ...imported.unknown.map((next) => next.key)
          ].includes(item.key)) ?? []),
          ...imported.rejected
        ],
        unknown: [...(previousOutcome?.unknown ?? []), ...imported.unknown],
        notAttempted: [...new Set([...(previousOutcome?.notAttempted ?? []), ...imported.notAttempted])]
      };
      const blocked = Boolean(imported.created.length || imported.unknown.length || sourceImportHistory[sourceFingerprint]?.blocked);
      sourceImportHistory = {
        ...sourceImportHistory,
        [sourceFingerprint]: { outcome, createdByKey, unknownByKey, blocked }
      };
      if (blocked) sourceGuardMessage = sourceGuardCopy;
      parsed = { ...parsed, questions: [...parsed.questions] };
      confirmSessionUploads(parsed.questions, createdByKey);
      if (imported.created.length) {
        try {
          await onImported();
        } catch (error) {
          refreshError = `Soal berhasil dibuat, tetapi daftar belum diperbarui: ${adminErrorMessage(error)}`;
        }
      }
    } catch (error) {
      fileError = `Impor berhenti: ${adminErrorMessage(error)}`;
    } finally {
      importing = false;
    }
  }

  function typeLabel(type: string): string {
    return ({ single_choice: 'Pilihan tunggal', multi_choice: 'Pilihan jamak', true_false: 'Benar / salah', short_text: 'Jawaban singkat' } as Record<string, string>)[type] ?? 'Tipe belum valid';
  }

  function questionTitle(key: string, index: number): string {
    return `Question ${index + 1} · ${key}`;
  }

  function savedQuestionId(key: string): number | undefined {
    return createdByKey[key]?.id;
  }
</script>

<section aria-labelledby="markdown-import-title" class="space-y-5 rounded-3xl border border-border bg-card p-4 sm:p-6">
  <header class="space-y-3">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <p class="text-xs font-bold uppercase tracking-[0.14em] text-secondary-strong">Impor lokal · format v1</p>
        <h2 id="markdown-import-title" class="mt-1 text-xl font-bold">Impor soal ke tryout #{tryoutId}</h2>
      </div>
      <div class="flex flex-wrap gap-2">
        <a href="/templates/template-soal.md" download="template-soal.md" class="inline-flex min-h-10 items-center rounded-xl border border-border px-3 text-xs font-bold hover:bg-surface">Unduh template (.md)</a>
      </div>
    </div>
    <p class="max-w-3xl text-sm leading-6 text-muted-foreground">Dibaca di browser. Soal valid ditambahkan ke <strong>tryout #{tryoutId}</strong> sebagai ready atau draft setelah tombol impor ditekan.</p>
    <div class="max-w-3xl rounded-xl border border-border bg-background px-4 py-3 text-sm leading-6 text-muted-foreground">
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="font-semibold text-foreground">Subtes tryout:</span>
        {#if allowedSubtests.length}
          {#each allowedSubtests as name (name)}<code class="rounded-full border border-border bg-surface px-2.5 py-0.5 text-xs font-semibold text-foreground">{name}</code>{/each}
        {:else}
          <strong class="text-destructive">belum ada subtes terkonfigurasi</strong>
        {/if}
      </div>
      {#if allowedSubtests.length}
        <p class="mt-1.5 text-xs">Nilai <code>subtest</code> wajib sama persis dengan salah satu nama di atas (case-sensitive).</p>
      {/if}
    </div>
  </header>

  <details class="rounded-2xl border border-border bg-background p-4">
    <summary class="cursor-pointer text-sm font-bold">Panduan format canonical</summary>
    <div class="mt-3 space-y-3 text-sm leading-6 text-muted-foreground">
      <p>Gunakan front matter <code>mahasigma-questions</code> versi <code>1</code>, lalu setiap soal diawali <code>## Question: key</code>. Section harus memakai heading persis <code>### Stem</code>, <code>### Options</code>, <code>### Answer</code>, atau <code>### Explanation</code>. Metadata <code>subtest</code> wajib diisi dan harus sama persis dengan subtes yang terkonfigurasi pada tryout ini. Metadata soal dapat memuat <code>status: draft</code> atau <code>status: ready</code>; jika status dihilangkan, soal yang masih kekurangan kunci/opsi otomatis ditawarkan sebagai draft, tanpa menebak jawaban.</p>
      <pre class="overflow-x-auto rounded-xl border border-border bg-card p-3 text-xs leading-5 text-foreground"><code>---
format: mahasigma-questions
version: 1
title: Contoh lokal
source: Arsip soal
---

## Question: q-001
subtest: Penalaran Umum
type: single_choice

### Stem
Hitung nilai $x^2$.

### Options
- [x] A. **4**
- [ ] B. 8

### Explanation
Jawaban benar adalah **4**.</code></pre>
      <p>Tipe: <code>single_choice</code>, <code>multi_choice</code>, <code>true_false</code>, <code>short_text</code>. Opsi pilihan wajib memakai label A–E dan marker eksplisit <code>[x]</code>/<code>[ ]</code>; jangan isi <code>### Answer</code> untuk pilihan ganda. Untuk true/false dan short text, isi <code>### Answer</code> dengan <code>true</code>/<code>false</code> atau jawaban maksimal 200 byte UTF-8; section ini wajib untuk record <code>ready</code>, sedangkan record <code>draft</code> boleh menghilangkannya dan akan ditandai belum lengkap. Metadata file <code>title</code>, <code>source</code>, <code>page</code> dan metadata soal <code>source</code>/<code>page</code> hanya untuk referensi lokal, tidak dikirim ke API.</p>
      <p>Stem/pembahasan/isi opsi mendukung format dasar Markdown, tabel, rumus <code>$...$</code>/<code>$$...$$</code> dan callout Edra <code>$callout 💡 ... $</code>. Code fence adalah konten opaque: heading atau <code>$HOME</code> di dalamnya tidak memulai question/section dan tidak dianggap rumus. Dollar di luar code fence harus berpasangan sebagai Math. Gambar hanya boleh memakai referensi relatif <code>assets/&lt;nama&gt;.png|.jpg|.jpeg|.webp</code> yang dipetakan ke aset terpilih dan diunggah saat tombol impor ditekan jika ada soal yang dapat diimpor yang merujuknya; URL eksternal, data URI, path traversal, tanpa aset terpetakan, Mermaid, style, task list, HTML mentah, serta embed/media ditolak, sedangkan marker gambar literal di dalam inline code bukan gambar. Heading <code>##</code> dicadangkan untuk batas question dan <code>###</code> untuk section.</p>
      <p>Paket ZIP: letakkan <code>questions.md</code> di root arsip dan gambar di folder <code>figure/</code> (misalnya <code>figure/gambar-1.png</code>) atau folder <code>assets/</code> sebagai alias; keduanya hanya satu level. Referensi di Markdown tetap ditulis <code>assets/gambar-1.png</code> karena gambar dicocokkan berdasarkan nama file. Satu folder pembungkus bersama (misalnya <code>paket/questions.md</code> + <code>paket/figure/gambar-1.png</code>) ditoleransi. Ekstraksi terjadi di browser tanpa dependensi tambahan: hanya metode stored/deflate, tanpa enkripsi, ZIP64, atau multi-disk; maksimal 32 MiB arsip, 500 entri, 200 gambar, 64 MiB total ekstrak, 5 MiB per gambar, dan <code>questions.md</code> 1.000.000 byte.</p>
      <p>Dalam sesi komponen ini fingerprint SHA-256 lokal memblokir kirim ulang source identik setelah ada create berhasil/status tidak diketahui. Fingerprint hanya mencakup Markdown, bukan isi gambar. Source tidak disimpan ke localStorage; gambar yang sudah diunggah tidak dihapus otomatis jika impor gagal/sebagian, dan URL yang belum terkonfirmasi terpasang pada soal berhasil tetap ditandai di sesi ini. Setelah reload penuh deduplikasi lintas sesi tidak tersedia (API belum mempunyai idempotency key), jadi periksa daftar soal tryout sebelum mencoba ulang.</p>
    </div>
  </details>

  <label class="block">
    <span class="mb-2 block text-sm font-semibold">File Markdown <span class="text-destructive">*</span></span>
    <input type="file" accept=".md,.markdown,text/markdown" disabled={importing || zipBusy} onchange={chooseFile} class="block min-h-11 w-full rounded-xl border border-border bg-background p-2 text-sm file:mr-3 file:min-h-8 file:rounded-lg file:border-0 file:bg-surface file:px-3 file:font-semibold file:text-foreground" />
    <span class="mt-1 block text-xs text-muted-foreground">UTF-8, .md/.markdown, maks. 1 MB. Memilih file baru mengganti source dan menghapus pilihan aset gambar.</span>
  </label>

  <label class="block rounded-2xl border border-border bg-background p-4">
    <span class="mb-2 block text-sm font-semibold">Paket ZIP (opsional)</span>
    <input bind:this={zipInput} type="file" accept=".zip,application/zip" disabled={importing || zipBusy} onchange={chooseZip} class="block min-h-11 w-full rounded-xl border border-border bg-card p-2 text-sm file:mr-3 file:min-h-8 file:rounded-lg file:border-0 file:bg-surface file:px-3 file:font-semibold file:text-foreground" />
    <span class="mt-1 block text-xs leading-5 text-muted-foreground">Root: <code>questions.md</code> + folder <code>figure/</code> atau <code>assets/</code> (maks. 32 MiB); diekstrak di browser. Referensi Markdown tetap <code>assets/gambar-1.png</code>.</span>
    {#if zipBusy}<span role="status" class="mt-2 flex items-center gap-2 text-xs font-semibold text-secondary-strong"><LoaderCircle size={15} class="animate-spin" aria-hidden="true" />Membaca dan mengekstrak paket ZIP…</span>{/if}
  </label>

  <div class="grid gap-3 sm:grid-cols-2">
    <label class="block">
      <span class="mb-2 block text-sm font-semibold">Gambar aset (opsional)</span>
      <input bind:this={assetFileInput} type="file" accept="image/png,image/jpeg,image/webp,.png,.jpg,.jpeg,.webp" multiple disabled={importing || zipBusy} onchange={chooseAssets} class="block min-h-11 w-full rounded-xl border border-border bg-background p-2 text-sm file:mr-3 file:min-h-8 file:rounded-lg file:border-0 file:bg-surface file:px-3 file:font-semibold file:text-foreground" />
      <span class="mt-1 block text-xs text-muted-foreground">PNG/JPEG/WebP yang dirujuk Markdown, maks. 5 MiB per file; diunggah saat impor.</span>
    </label>
    <label class="block">
      <span class="mb-2 block text-sm font-semibold">Folder hasil converter (opsional)</span>
      <input bind:this={assetFolderInput} type="file" accept="image/png,image/jpeg,image/webp,.png,.jpg,.jpeg,.webp" multiple webkitdirectory disabled={importing || zipBusy} onchange={chooseAssets} class="block min-h-11 w-full rounded-xl border border-border bg-background p-2 text-sm file:mr-3 file:min-h-8 file:rounded-lg file:border-0 file:bg-surface file:px-3 file:font-semibold file:text-foreground" />
      <span class="mt-1 block text-xs text-muted-foreground">Folder berisi <code>assets/figure-*.png</code>; preview <code>page-*.png</code> yang tidak dirujuk diabaikan.</span>
    </label>
  </div>

  {#if fileError}<p role="alert" class="rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm font-semibold text-destructive">{fileError}</p>{/if}
  {#if sourceSizeError}<p role="alert" class="rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm font-semibold text-destructive">{sourceSizeError} Kurangi isi Markdown atau pilih file yang lebih kecil sebelum parse/import.</p>{/if}
  {#if unconfirmedSessionUploads.length && !importing}
    <div role="alert" class="rounded-xl border border-amber-500/30 bg-amber-500/5 px-4 py-3 text-xs leading-5 text-amber-800">
      <p class="font-semibold">Peringatan unggahan</p>
      <p>Gambar berikut sudah diunggah di sesi ini tetapi belum terkonfirmasi terpasang pada soal yang berhasil dibuat.</p>
      <ul class="mt-1 break-all font-mono">{#each unconfirmedSessionUploads as item (item.url)}<li>{item.ref} → {item.url}</li>{/each}</ul>
      <p class="mt-1">File tetap tersimpan di server (tidak dihapus otomatis). Periksa daftar soal tryout sebelum mengunggah ulang.</p>
    </div>
  {/if}
  {#if filename}<p class="text-xs text-muted-foreground">File: <span class="font-semibold text-foreground">{filename}</span></p>{/if}

  {#if sourceText}
    <div class="space-y-2">
      <label for="question-markdown-source" class="block text-sm font-semibold">Markdown yang diparse</label>
      <textarea id="question-markdown-source" bind:value={sourceText} oninput={clearStaleErrors} disabled={importing || zipBusy} spellcheck="false" class="min-h-52 w-full rounded-xl border border-border bg-background p-3 font-mono text-xs leading-5 outline-none focus:border-primary focus:ring-2 focus:ring-primary/15"></textarea>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-xs text-muted-foreground">Edit lokal lalu parse ulang; belum ada yang dikirim sebelum impor.</p>
        <button type="button" onclick={() => parseSourceSafely()} disabled={importing || zipBusy || !hasUnparsedChanges} class="inline-flex min-h-10 items-center gap-2 rounded-xl border border-border px-3 text-sm font-semibold hover:bg-surface disabled:cursor-not-allowed disabled:opacity-50"><RefreshCw size={15} aria-hidden="true" />Parse ulang</button>
      </div>
    </div>
  {/if}

  {#if referencedAssets.length > 0 || selectedAssets.length > 0}
    <section aria-label="Aset gambar Markdown" class="space-y-3 rounded-2xl border border-border bg-background p-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h3 class="text-sm font-bold">Aset gambar</h3>
          <p class="mt-1 text-xs leading-5 text-muted-foreground">Hanya gambar yang dirujuk soal siap impor yang diunggah saat impor. Preview <code>page-*.png</code> diabaikan kecuali dirujuk.</p>
        </div>
        {#if selectedAssets.length}<button type="button" onclick={clearAssets} disabled={importing || zipBusy} class="inline-flex min-h-10 items-center rounded-xl border border-border px-3 text-xs font-semibold hover:bg-surface disabled:cursor-not-allowed disabled:opacity-50">Hapus pilihan</button>{/if}
      </div>
      {#if selectedAssets.length}
        <p class="text-xs text-muted-foreground">{selectedAssets.length} file dipilih; {assetPlan.unreferencedFiles.length} tidak dirujuk dan tidak akan diunggah.</p>
      {/if}
      {#if assetPlan.items.length}
        <ul class="space-y-2">
          {#each assetPlan.items as item (item.ref)}
            {@const uploadedUrl = assetUrls[item.ref]}
            {@const previewSrc = uploadedUrl ? assetPreviewSrc(uploadedUrl) : ''}
            <li class="rounded-xl border border-border bg-card p-3 text-sm">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <code class="break-all text-xs">{item.ref}</code>
                {#if uploadedUrl}
                  <span class="rounded-full border border-secondary/30 bg-surface px-3 py-1 text-xs font-bold">Terunggah</span>
                {:else if item.status === 'ready'}
                  {#if assetPlan.missingRefs.length > 0}
                    <span class="rounded-full border border-amber-500/30 bg-amber-500/10 px-3 py-1 text-xs font-bold text-amber-700">Menunggu gambar lain dipilih</span>
                  {:else if pendingUploadRefs.includes(item.ref)}
                    <span class="rounded-full border border-amber-500/30 bg-amber-500/10 px-3 py-1 text-xs font-bold text-amber-700">Siap diunggah saat impor</span>
                  {:else}
                    <span class="rounded-full border border-border bg-background px-3 py-1 text-xs font-bold text-muted-foreground">Tidak dijadwalkan diunggah</span>
                  {/if}
                {:else if item.status === 'ambiguous' || item.status === 'invalid'}
                  <span class="rounded-full border border-destructive/30 bg-destructive/5 px-3 py-1 text-xs font-bold text-destructive">Ditolak</span>
                {:else}
                  <span class="rounded-full border border-destructive/30 bg-destructive/5 px-3 py-1 text-xs font-bold text-destructive">Belum dipilih</span>
                {/if}
              </div>
              {#if item.file}<p class="mt-1 text-xs text-muted-foreground">File: {item.file.name} · {item.file.size.toLocaleString('id-ID')} byte</p>{/if}
              {#if assetErrors[item.ref]}
                <p role="alert" class="mt-1 text-xs font-semibold text-destructive">{assetErrors[item.ref]}</p>
              {:else if item.status === 'ready' && !uploadedUrl && assetPlan.missingRefs.length > 0}
                <p class="mt-1 text-xs text-muted-foreground">Lengkapi gambar lain agar aset ini ikut diunggah.</p>
              {:else if item.status === 'ready' && !uploadedUrl && !hasUnparsedChanges && !hasBlockingAssetErrors && !pendingUploadRefs.includes(item.ref)}
                <p class="mt-1 text-xs text-muted-foreground">Tidak dirujuk soal yang dapat diimpor; tidak diunggah.</p>
              {:else if item.status !== 'ready'}
                <p class="mt-1 text-xs text-destructive">{item.message}</p>
              {/if}
              {#if uploadedUrl && previewSrc}
                <img src={previewSrc} alt={`Preview ${item.ref}`} class="mt-2 max-h-32 max-w-full rounded-lg border border-border object-contain" />
                <p class="mt-1 break-all text-xs text-muted-foreground">URL: {uploadedUrl}</p>
              {/if}
            </li>
          {/each}
        </ul>
      {:else}
        <p class="text-xs text-muted-foreground">Markdown ini tidak merujuk gambar lokal <code>assets/...</code>; pilihan aset tidak akan diunggah.</p>
      {/if}
      {#if assetPersistenceNotice}<p role="status" class="rounded-xl border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-xs text-amber-800">{assetPersistenceNotice}</p>{/if}
    </section>
  {/if}

  {#if displayParsed}
    <div class="flex flex-wrap gap-3" aria-live="polite">
      <p class="rounded-xl border border-secondary/30 bg-surface px-3 py-2 text-sm font-semibold">Siap: {displayParsed.readyCount}</p>
      <p class="rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm font-semibold text-amber-700">Draft: {displayParsed.draftCount}</p>
      <p class="rounded-xl border border-border bg-background px-3 py-2 text-sm font-semibold">Perlu ditinjau: {displayParsed.reviewCount}</p>
    </div>
    {#if displayParsed.title || displayParsed.source}<p class="text-xs text-muted-foreground">{displayParsed.title ? `Judul: ${displayParsed.title}` : ''}{displayParsed.title && displayParsed.source ? ' · ' : ''}{displayParsed.source ? `Sumber lokal: ${displayParsed.source}` : ''}</p>{/if}

    {#if displayParsed.diagnostics.length}
      <ul class="space-y-1 rounded-xl border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
        {#each displayParsed.diagnostics as diagnostic, index (`${diagnostic.line}-${index}`)}<li>Baris {diagnostic.line}: {diagnostic.message}</li>{/each}
      </ul>
    {/if}

    <div class="space-y-3">
      {#each displayParsed.questions as question, index (`${question.key}-${question.sourceIndex}`)}
        <article class="min-w-0 space-y-3 rounded-2xl border border-border bg-background p-4">
          <header class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0"><h3 class="break-words font-bold">{questionTitle(question.key, index)}</h3><p class="mt-1 text-xs text-muted-foreground">Baris {question.line} · {question.subtest || 'Subtes belum diisi'} · {typeLabel(question.type)}</p></div>
            {#if savedQuestionId(question.key)}<span class="rounded-full border border-secondary/30 bg-surface px-3 py-1 text-xs font-bold">Dibuat · #{savedQuestionId(question.key)}</span>
            {:else if unknownByKey[question.key]}<span class="rounded-full border border-destructive/30 bg-destructive/5 px-3 py-1 text-xs font-bold text-destructive">Status belum diketahui</span>
             {:else if question.importable && question.status === 'draft'}<span class="rounded-full border border-amber-500/30 bg-amber-500/10 px-3 py-1 text-xs font-bold text-amber-700">Siap impor sebagai draft</span>
             {:else if question.ready}<span class="rounded-full border border-secondary/30 bg-surface px-3 py-1 text-xs font-bold">Siap impor</span>
            {:else}<span class="rounded-full border border-destructive/30 bg-destructive/5 px-3 py-1 text-xs font-bold text-destructive">Perlu ditinjau</span>{/if}
          </header>
          <div class="space-y-2"><h4 class="text-xs font-bold uppercase tracking-wide text-muted-foreground">Stem</h4>{#if question.stem}<EdraQuestionContent html={question.stem} label={`Preview stem ${question.key}`} />{:else}<p class="text-sm text-muted-foreground">Belum ada stem yang dapat dipreview.</p>{/if}</div>
          {#if question.options.length}<div class="space-y-2"><h4 class="text-xs font-bold uppercase tracking-wide text-muted-foreground">Opsi dan kunci</h4><ul class="space-y-2">{#each question.options as option (option.label)}<li class="flex min-w-0 gap-2 rounded-xl border border-border bg-card p-3"><span class="shrink-0 text-sm font-bold">{option.label}{option.is_correct ? ' · Kunci' : ''}</span><div class="min-w-0"><EdraQuestionContent html={option.content} label={`Preview opsi ${option.label} question ${question.key}`} /></div></li>{/each}</ul></div>{/if}
          {#if question.short_answer}<p class="text-sm"><span class="font-semibold">Jawaban:</span> {question.short_answer === 'true' ? 'Benar (true)' : question.short_answer === 'false' ? 'Salah (false)' : question.short_answer}</p>{/if}
           {#if question.explanation}<div class="space-y-2"><h4 class="text-xs font-bold uppercase tracking-wide text-muted-foreground">Pembahasan</h4><EdraQuestionContent html={question.explanation} label={`Preview pembahasan ${question.key}`} /></div>{/if}
           {#if question.incomplete.length}<ul class="space-y-1 rounded-xl border border-amber-500/30 bg-amber-500/5 p-3 text-sm text-amber-800">{#each question.incomplete as note}<li>Draft: {note}</li>{/each}</ul>{/if}
          {#if question.errors.length}<ul class="space-y-1 rounded-xl border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">{#each question.errors as diagnostic, errorIndex (`${diagnostic.line}-${errorIndex}`)}<li>Baris {diagnostic.line}: {diagnostic.message}</li>{/each}</ul>{/if}
          {#if question.warnings.length}<ul class="space-y-1 rounded-xl border border-border bg-card p-3 text-sm text-muted-foreground">{#each question.warnings as warning}<li>Perhatian: {warning}</li>{/each}</ul>{/if}
        </article>
      {/each}
    </div>

    {#if hasUnparsedChanges}<p role="status" class="text-sm font-semibold text-destructive">Markdown berubah sejak preview terakhir. Parse ulang sebelum impor.</p>{/if}
    {#if sourceGuardMessage && !hasUnparsedChanges}<p role="alert" class="rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm font-semibold text-destructive">{sourceGuardMessage}</p>{/if}
    {#if differsFromPreviouslyImportedSource && !hasUnparsedChanges}<p role="status" class="rounded-xl border border-border bg-background px-4 py-3 text-sm">Source ini berbeda dari source yang sebelumnya diimpor. Periksa soal terdahulu dan preview sebelum impor.</p>{/if}
    {#if importBlockedReason}<p role="status" class="rounded-xl border border-border bg-background px-4 py-3 text-sm text-muted-foreground">{importBlockedReason}</p>{/if}
    <button type="button" onclick={importReadyQuestions} disabled={importing || zipBusy || hasUnparsedChanges || Boolean(sourceSizeError) || Boolean(sourceGuardMessage) || !canAttemptImport} class="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-primary px-4 text-sm font-bold text-primary-foreground hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60">
      {#if importing}<LoaderCircle size={17} class="animate-spin" aria-hidden="true" />Mengimpor satu per satu…{:else}<Upload size={17} aria-hidden="true" />{#if pendingUploadCount > 0}Import + unggah {pendingUploadCount} gambar ({importableCount} soal siap){:else}Import siap + draft ({importableCount}){/if}{/if}
    </button>
  {/if}

  {#if outcome}
    <section role="status" aria-label="Hasil impor" class="space-y-3 rounded-2xl border border-border bg-background p-4">
      <div><h3 class="font-bold">Hasil impor</h3><p class="mt-1 text-sm text-muted-foreground">Dikirim satu per satu; soal yang sudah dibuat tetap tersimpan jika permintaan berikutnya gagal.</p></div>
      <p class="text-sm">Dibuat: <strong>{outcome.created.length}</strong> · Ditolak API: <strong>{outcome.rejected.length}</strong> · Status belum diketahui: <strong>{outcome.unknown.length}</strong> · Tidak dikirim setelah status tidak diketahui: <strong>{outcome.notAttempted.length}</strong></p>
       {#if outcome.created.length}<ul class="space-y-1 text-sm text-secondary-strong">{#each outcome.created as item (item.key)}<li>Question {item.key} dibuat sebagai {item.status === 'draft' ? 'draft' : 'siap digunakan'} #{item.id}.{#if item.richContentLost} API tidak mengembalikan sebagian konten kaya yang dikirim; buka soal melalui tombol Edit di daftar tryout dan periksa sebelum digunakan.{/if}</li>{/each}</ul>{/if}
      {#if outcome.rejected.length}<ul class="space-y-1 text-sm text-destructive">{#each outcome.rejected as item (item.key)}<li>Question {item.key} ditolak: {item.message}</li>{/each}</ul>{/if}
      {#if outcome.unknown.length}<ul class="space-y-1 rounded-xl border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">{#each outcome.unknown as item (item.key)}<li>Question {item.key}: {item.message}</li>{/each}</ul>{/if}
      {#if outcome.notAttempted.length}<p class="text-sm text-muted-foreground">Tidak dikirim: {outcome.notAttempted.join(', ')}.</p>{/if}
      {#if !outcome.created.length && !outcome.rejected.length && !outcome.unknown.length}<p class="text-sm text-muted-foreground">Tidak ada soal siap impor yang dikirim.</p>{/if}
      {#if refreshError}<p role="alert" class="text-sm text-destructive">{refreshError}</p>{/if}
      <p class="text-xs text-muted-foreground">Periksa daftar soal sebelum mengirim ulang soal berstatus belum diketahui. Tidak ada retry otomatis.</p>
    </section>
  {/if}
</section>
