<script lang="ts">
  import { Plus, Save, Trash2, X } from 'lucide-svelte';
  import EdraContent from '#lib/question/EdraContent.svelte';
  import type {
    AdminQuestion,
    AdminQuestionInput,
    AdminQuestionOptionInput,
    QuestionStatus
  } from '#lib/api/types/admin.ts';
  import type { QuestionType } from '#lib/api/types.ts';
  import {
    mergeQuestionContentIssues,
    questionContentValidationMessage,
    questionRichContentIssuesMessage,
    submitQuestionContentIfSafe,
    type QuestionContentField,
    type QuestionContentIssue
  } from '#lib/question/content.ts';
  import { questionEditorOptionPayload } from '#lib/admin/question-editor-helpers.ts';

  interface DraftOption extends AdminQuestionOptionInput { key: string; id?: number; }
  interface Draft {
    subtest: string;
    type: QuestionType;
    stem: string;
    explanation: string;
    short_answer: string;
    status: QuestionStatus;
    options: DraftOption[];
  }

  interface Props {
    question: AdminQuestion | null;
    busy?: boolean;
    error?: string;
    subtestOptions?: string[];
    onSave: (input: AdminQuestionInput) => void;
    onCancel: () => void;
    onFileUpload: (file: File) => Promise<string>;
  }

  let {
    question,
    busy = false,
    error = '',
    subtestOptions = [],
    onSave,
    onCancel,
    onFileUpload
  }: Props = $props();
  let loadedId = $state<number | null | undefined>(undefined);
  let draft = $state<Draft>(newDraft(null));
  let validationError = $state('');
  let richContentIssues = $state<Record<string, QuestionContentIssue[]>>({});
  const optionList = $derived([...new Set(subtestOptions.map((name) => name.trim()).filter((name) => name.length > 0))]);
  const hasSubtestOptions = $derived(optionList.length > 0);
  const invalidSubtest = $derived(draft.subtest.trim().length > 0 && !optionList.includes(draft.subtest.trim()));

  function newOption(): DraftOption {
    return { key: crypto.randomUUID(), label: '', content: '', is_correct: false, order_index: 0 };
  }

  function newDraft(item: AdminQuestion | null): Draft {
    return {
      subtest: item?.subtest ?? '',
      type: item?.type ?? 'single_choice',
      stem: item?.stem ?? '',
      explanation: item?.explanation ?? '',
      short_answer: item?.short_answer ?? '',
      status: item?.status ?? 'ready',
      options: item?.options.map((option) => ({
        id: option.id,
        key: `existing-${option.id}`,
        label: option.label,
        content: option.content,
        is_correct: option.is_correct,
        order_index: option.order_index
      })) ?? []
    };
  }

  $effect(() => {
    const id = question?.id ?? null;
    if (id !== loadedId) {
      draft = newDraft(question);
      loadedId = id;
      validationError = '';
      richContentIssues = {};
    }
  });

  function plainContent(value: string): string {
    if (typeof DOMParser === 'undefined') return value.replace(/<[^>]*>/g, '').trim();
    return new DOMParser().parseFromString(value, 'text/html').body.textContent?.trim() ?? '';
  }

  function requiredContent(value: string): boolean {
    if (plainContent(value).length > 0) return true;
    return typeof DOMParser !== 'undefined' && Boolean(new DOMParser().parseFromString(value, 'text/html').querySelector('img[src], [data-type="inline-math"][data-latex], [data-type="block-math"][data-latex]'));
  }

  function prepareInput(): AdminQuestionInput | null {
    if (!hasSubtestOptions) {
      validationError = 'Belum ada subtes terkonfigurasi pada tryout ini. Atur daftar Subtes & durasi terlebih dahulu.';
      return null;
    }
    const subtest = draft.subtest.trim();
    if (!subtest) { validationError = 'Subtes wajib dipilih.'; return null; }
    if (!optionList.includes(subtest)) {
      validationError = `Subtes “${subtest}” tidak terdaftar pada konfigurasi tryout ini. Pilih subtes yang tersedia.`;
      return null;
    }
    if (!requiredContent(draft.stem)) { validationError = 'Stem soal wajib diisi dengan Edra.'; return null; }
    if (draft.type === 'single_choice' || draft.type === 'multi_choice') {
      if (draft.status === 'ready' && draft.options.length < 2) { validationError = 'Tambahkan minimal dua opsi jawaban sebelum menandai soal siap.'; return null; }
      const labels = new Set<string>();
      let correct = 0;
      for (const option of draft.options) {
        const label = option.label.trim();
        if (!label || !requiredContent(option.content)) { validationError = 'Setiap opsi harus memiliki label dan isi.'; return null; }
        if (labels.has(label)) { validationError = 'Label opsi tidak boleh duplikat.'; return null; }
        labels.add(label);
        if (option.is_correct) correct += 1;
      }
      if (draft.type === 'single_choice' && correct > 1) { validationError = 'Pilihan tunggal tidak boleh memiliki lebih dari satu kunci.'; return null; }
      if (draft.status === 'ready' && (correct === 0 || (draft.type === 'single_choice' && correct !== 1))) {
        validationError = draft.type === 'single_choice' ? 'Pilih tepat satu kunci jawaban.' : 'Pilih minimal satu kunci jawaban.';
        return null;
      }
    } else if (draft.status === 'ready' && !draft.short_answer.trim()) {
      validationError = draft.type === 'true_false' ? 'Pilih jawaban Benar atau Salah.' : 'Jawaban singkat wajib diisi.';
      return null;
    }

    return {
      subtest,
      type: draft.type,
      status: draft.status,
      stem: draft.stem,
      explanation: requiredContent(draft.explanation) ? draft.explanation : null,
      short_answer: draft.type === 'single_choice' || draft.type === 'multi_choice' || !draft.short_answer.trim() ? null : draft.short_answer.trim(),
      options: draft.type === 'single_choice' || draft.type === 'multi_choice'
        ? questionEditorOptionPayload(draft.options)
        : []
    };
  }

  function contentFields(): QuestionContentField[] {
    const hasOptions = draft.type === 'single_choice' || draft.type === 'multi_choice';
    return [
      { label: 'Stem soal', html: draft.stem },
      ...(hasOptions ? draft.options.map((option, index) => ({ label: `Isi opsi ${option.label.trim() || index + 1}`, html: option.content })) : []),
      { label: 'Pembahasan', html: draft.explanation }
    ];
  }

  function saveDraft(): void {
    if (busy) return;
    const input = prepareInput();
    if (!input) return;
    let submitted = false;
    const safe = submitQuestionContentIfSafe(contentFields(), () => {
      submitted = true;
      onSave(input);
    });
    if (!safe) {
      validationError = questionContentValidationMessage(contentFields());
      return;
    }
    if (!submitted) return;
    validationError = '';
  }

  function setType(value: QuestionType): void {
    draft.type = value;
    draft.short_answer = '';
  }

  function setContentIssues(field: string, issues: QuestionContentIssue[]): void {
    const next = mergeQuestionContentIssues(richContentIssues, field, issues);
    if (next !== richContentIssues) richContentIssues = next;
    const contentMessage = questionRichContentIssuesMessage(next);
    if (contentMessage) {
      if (validationError !== contentMessage) validationError = contentMessage;
    } else if (validationError.startsWith('Konten ')) {
      validationError = '';
    }
  }
</script>

<div role="group" inert={busy} aria-busy={busy} class="space-y-6" aria-label={question ? 'Edit soal' : 'Buat soal baru'}>
  <div class="grid gap-4 sm:grid-cols-2">
    <label class="block">
      <span class="mb-2 block text-sm font-semibold">Subtes <span class="text-destructive">*</span></span>
      <select
        bind:value={draft.subtest}
        disabled={busy || !hasSubtestOptions}
        aria-invalid={invalidSubtest || Boolean(validationError && !hasSubtestOptions)}
        aria-describedby={invalidSubtest || !hasSubtestOptions ? 'question-subtest-help' : undefined}
        class="min-h-11 w-full rounded-xl border border-border bg-background px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15 disabled:cursor-not-allowed disabled:opacity-60"
      >
        <option value="">{hasSubtestOptions ? 'Pilih subtes' : 'Belum ada subtes terkonfigurasi'}</option>
        {#if invalidSubtest}
          <option value={draft.subtest} disabled>{draft.subtest} (tidak terdaftar)</option>
        {/if}
        {#each optionList as option (option)}
          <option value={option}>{option}</option>
        {/each}
      </select>
      {#if !hasSubtestOptions}
        <span id="question-subtest-help" class="mt-1 block text-xs font-medium text-destructive">Belum ada subtes terkonfigurasi pada tryout ini. Tutup editor lalu atur daftar Subtes &amp; durasi terlebih dahulu.</span>
      {:else if invalidSubtest}
        <span id="question-subtest-help" role="alert" class="mt-1 block text-xs font-medium text-destructive">Subtes “{draft.subtest}” tidak terdaftar pada konfigurasi tryout ini. Pilih subtes yang tersedia sebelum menyimpan.</span>
      {:else}
        <span id="question-subtest-help" class="mt-1 block text-xs text-muted-foreground">Pilih subtes yang tersedia.</span>
      {/if}
    </label>
    <label class="block">
      <span class="mb-2 block text-sm font-semibold">Tipe soal <span class="text-destructive">*</span></span>
      <select value={draft.type} onchange={(event) => setType(event.currentTarget.value as QuestionType)} class="min-h-11 w-full rounded-xl border border-border bg-background px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15">
        <option value="single_choice">Pilihan tunggal</option>
        <option value="multi_choice">Pilihan jamak</option>
        <option value="true_false">Benar / salah</option>
        <option value="short_text">Jawaban singkat</option>
      </select>
    </label>
    <label class="block sm:col-span-2">
      <span class="mb-2 block text-sm font-semibold">Status soal</span>
      <select bind:value={draft.status} class="min-h-11 w-full rounded-xl border border-border bg-background px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15 sm:max-w-sm">
        <option value="draft">Draft — belum boleh dipakai tryout</option>
        <option value="ready">Siap digunakan</option>
      </select>
      <span class="mt-1 block text-xs text-muted-foreground">Draft boleh tanpa kunci/opsi; status siap divalidasi ketat saat disimpan.</span>
    </label>
  </div>

  <section>
    <div class="mb-2 flex flex-wrap items-baseline justify-between gap-2">
      <h3 class="text-sm font-semibold">Stem soal <span class="text-destructive">*</span></h3>
      <span class="text-xs text-muted-foreground">Mendukung LaTeX, callout, tabel, gambar, daftar, dan tautan.</span>
    </div>
    <div id="question-stem"><EdraContent html={draft.stem} label="Stem soal" editable onChange={(value) => (draft.stem = value)} onContentIssues={(issues) => setContentIssues('Stem soal', issues)} {onFileUpload} /></div>
  </section>

  {#if draft.type === 'single_choice' || draft.type === 'multi_choice'}
    <section>
      <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
         <div><h3 class="text-sm font-semibold">Opsi jawaban {#if draft.status === 'ready'}<span class="text-destructive">*</span>{/if}</h3><p class="mt-1 text-xs text-muted-foreground">{draft.status === 'draft' ? 'Opsi dan kunci boleh dilengkapi nanti.' : 'Tandai kunci jawaban.'}</p></div>
        <button type="button" onclick={() => draft.options.push(newOption())} class="inline-flex min-h-10 items-center gap-2 rounded-xl border border-border px-3 text-sm font-semibold hover:bg-surface"><Plus size={16} aria-hidden="true" />Tambah opsi</button>
      </div>
      <div class="space-y-4">
        {#each draft.options as option, index (option.key)}
          <article class="rounded-2xl border border-border bg-background p-4">
            <div class="mb-3 flex flex-wrap items-center gap-3">
              <label class="flex min-h-11 items-center gap-2 text-sm font-semibold"><span>Label opsi</span><input bind:value={option.label} class="min-h-10 w-24 rounded-lg border border-border bg-card px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15" placeholder="A" /></label>
              <label class="inline-flex min-h-11 cursor-pointer items-center gap-2 text-sm font-semibold"><input type="checkbox" bind:checked={option.is_correct} class="size-4 accent-primary" /> Kunci jawaban</label>
              <button type="button" onclick={() => draft.options.splice(index, 1)} aria-label={`Hapus opsi ${option.label || index + 1}`} class="ml-auto inline-flex min-h-10 items-center gap-2 rounded-xl px-3 text-sm font-semibold text-destructive hover:bg-destructive/5"><Trash2 size={16} aria-hidden="true" />Hapus</button>
            </div>
            <EdraContent html={option.content} label={`Isi opsi ${option.label || index + 1}`} editable onChange={(value) => (option.content = value)} onContentIssues={(issues) => setContentIssues(`Isi opsi ${option.label || index + 1}`, issues)} {onFileUpload} />
          </article>
        {/each}
      </div>
    </section>
  {:else if draft.type === 'true_false'}
     <label class="block"><span class="mb-2 block text-sm font-semibold">Kunci jawaban {#if draft.status === 'ready'}<span class="text-destructive">*</span>{/if}</span><select bind:value={draft.short_answer} class="min-h-11 w-full rounded-xl border border-border bg-background px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15 sm:max-w-sm"><option value="">Belum diisi</option><option value="true">Benar</option><option value="false">Salah</option></select></label>
  {:else}
     <label class="block"><span class="mb-2 block text-sm font-semibold">Jawaban singkat yang benar {#if draft.status === 'ready'}<span class="text-destructive">*</span>{/if}</span><input bind:value={draft.short_answer} maxlength="200" class="min-h-11 w-full rounded-xl border border-border bg-background px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15" /></label>
  {/if}

  <section>
    <div class="mb-2 flex flex-wrap items-baseline justify-between gap-2"><h3 class="text-sm font-semibold">Pembahasan</h3><span class="text-xs text-muted-foreground">Opsional.</span></div>
    <div id="question-explanation"><EdraContent html={draft.explanation} label="Pembahasan soal" editable onChange={(value) => (draft.explanation = value)} onContentIssues={(issues) => setContentIssues('Pembahasan', issues)} {onFileUpload} /></div>
  </section>

  {#if validationError || error}<p role="alert" class="rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm font-semibold text-destructive">{validationError || error}</p>{/if}
  <div class="flex flex-col-reverse gap-2 border-t border-border pt-4 sm:flex-row sm:justify-end">
    <button type="button" onclick={onCancel} disabled={busy} class="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl border border-border px-4 text-sm font-semibold hover:bg-surface disabled:opacity-60"><X size={16} aria-hidden="true" />Batal</button>
    <button type="button" onclick={saveDraft} disabled={busy || !hasSubtestOptions} class="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-primary px-4 text-sm font-bold text-primary-foreground hover:bg-primary-hover disabled:cursor-wait disabled:opacity-60"><Save size={16} aria-hidden="true" />{busy ? 'Menyimpan…' : question ? 'Simpan perubahan' : 'Buat soal'}</button>
  </div>
</div>
