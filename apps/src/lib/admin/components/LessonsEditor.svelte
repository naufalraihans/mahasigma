<script lang="ts">
  import { onMount } from 'svelte';
  import { Check, LoaderCircle, X } from 'lucide-svelte';
  import {
    createAdminChapter, createAdminLessonCategory, createAdminSubtest,
    deleteAdminChapter, deleteAdminLessonCategory, deleteAdminSubtest, getAdminChapter, getAdminLessonCategory, getAdminSubtest,
    listAllAdminLessonCategories, listAllAdminSubtests,
    updateAdminChapter, updateAdminLessonCategory, updateAdminSubtest
  } from '#lib/api/endpoints/admin-lessons.ts';
  import type { ChapterAdmin, LessonCategoryAdmin, LessonSubtestAdmin } from '#lib/api/types/admin-lessons.ts';
  import {
    LESSONS_BUTTON, LESSONS_INPUT, LESSONS_PRIMARY, lessonChanges, lessonDraft, lessonDraftErrors,
    lessonEditorError, lessonFieldErrors, lessonInput, type LessonDraft, type LessonErrors, type LessonKind
  } from '#lib/admin/lessons-editor-helpers.ts';
  import { contentModal, focusContentError } from '#lib/admin/content-helpers.ts';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';

  type SavedItem = LessonCategoryAdmin | LessonSubtestAdmin | ChapterAdmin;
  type Props = { kind: LessonKind; id: number | null; onclose: () => void; onsaved: (label: string) => void };
  let { kind, id, onclose, onsaved }: Props = $props();
  let item = $state<SavedItem | null>(null);
  let draft = $state<LessonDraft>(lessonDraft('category'));
  let baseline = $state<LessonDraft>(lessonDraft('category'));
  let categories = $state<LessonCategoryAdmin[]>([]);
  let subtests = $state<LessonSubtestAdmin[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let deleting = $state(false);
  let loadError = $state('');
  let errorMessage = $state('');
  let errors = $state<LessonErrors>({});
  let notice = $state('');
  let form: HTMLFormElement | undefined = $state();
  let heading: HTMLHeadingElement | undefined = $state();
  let disposed = false;
  const label = $derived(kind === 'category' ? 'kategori' : kind === 'subtest' ? 'subtes' : 'chapter');
  const changed = $derived(JSON.stringify(draft) !== JSON.stringify(baseline));
  const dialogTitle = $derived(item ? `Edit ${label}` : `Tambah ${label}`);
  const category = $derived.by(() => {
    const current = item;
    if (kind !== 'chapter' || !current || !('subtest_id' in current)) return null;
    return subtests.find((subtest) => subtest.id === current.subtest_id) ?? null;
  });
  const parentCategory = $derived(category ? categories.find((candidate) => candidate.id === category.category_id) : null);
  const publicHref = $derived(kind === 'chapter' && item && 'is_published' in item && item.is_published && parentCategory && category
    ? `/lessons/${encodeURIComponent(parentCategory.slug)}/${encodeURIComponent(category.slug)}/${encodeURIComponent(item.slug)}` : null);

  onMount(() => {
    void load();
    return () => { disposed = true; };
  });

  async function load(): Promise<void> {
    loading = true;
    loadError = '';
    try {
      const needsCategories = kind === 'subtest' || kind === 'chapter';
      const [loadedCategories, loadedSubtests] = await Promise.all([
        needsCategories ? listAllAdminLessonCategories() : Promise.resolve([]),
        kind === 'chapter' ? listAllAdminSubtests() : Promise.resolve([])
      ]);
      if (disposed) return;
      categories = loadedCategories;
      subtests = loadedSubtests;
      let loaded: SavedItem | null = null;
      if (id !== null) {
        if (kind === 'category') loaded = await getAdminLessonCategory(id);
        else if (kind === 'subtest') loaded = await getAdminSubtest(id);
        else loaded = await getAdminChapter(id);
      }
      if (disposed) return;
      item = loaded;
      draft = lessonDraft(kind, loaded ?? undefined);
      baseline = lessonDraft(kind, loaded ?? undefined);
      if ((kind === 'subtest' && !categories.length) || (kind === 'chapter' && !subtests.length)) {
        notice = kind === 'subtest' ? 'Belum ada kategori. Buat kategori terlebih dahulu.' : 'Belum ada subtes. Buat subtes terlebih dahulu.';
      }
    } catch (error) {
      if (!disposed) loadError = lessonEditorError(error, kind);
    } finally {
      if (!disposed) loading = false;
    }
  }

  function close(): void {
    if (busy || loading) return;
    if (changed && !window.confirm(`Tutup form dan buang perubahan ${label} yang belum disimpan?`)) return;
    onclose();
  }

  function validate(): boolean {
    errors = lessonDraftErrors(kind, draft);
    if (kind === 'subtest' && draft.category_id && !categories.some((category) => category.id === Number(draft.category_id))) errors.category_id = 'Kategori tidak lagi tersedia. Muat ulang pilihan.';
    if (kind === 'chapter' && draft.subtest_id && !subtests.some((subtest) => subtest.id === Number(draft.subtest_id))) errors.subtest_id = 'Subtes tidak lagi tersedia. Muat ulang pilihan.';
    if (Object.keys(errors).length) {
      errorMessage = 'Periksa isian yang ditandai sebelum menyimpan.';
      focusContentError(form);
      return false;
    }
    errorMessage = '';
    return true;
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy || loading || !validate()) return;
    errors = {};
    busy = true;
    try {
      let saved: SavedItem;
      if (kind === 'category') {
        const input = lessonInput('category', draft);
        if (item) {
          const previous = lessonInput('category', baseline);
          const patch = lessonChanges(input, previous);
          if (!Object.keys(patch).length) { notice = 'Tidak ada perubahan data.'; return; }
          saved = await updateAdminLessonCategory(item.id, patch);
        } else saved = await createAdminLessonCategory(input);
      } else if (kind === 'subtest') {
        const input = lessonInput('subtest', draft);
        if (item) {
          const previous = lessonInput('subtest', baseline);
          const patch = lessonChanges(input, previous);
          if (!Object.keys(patch).length) { notice = 'Tidak ada perubahan data.'; return; }
          saved = await updateAdminSubtest(item.id, patch);
        } else saved = await createAdminSubtest(input);
      } else {
        const input = lessonInput('chapter', draft);
        if (item) {
          const previous = lessonInput('chapter', baseline);
          const patch = lessonChanges(input, previous);
          if (!Object.keys(patch).length) { notice = 'Tidak ada perubahan data.'; return; }
          saved = await updateAdminChapter(item.id, patch);
        } else saved = await createAdminChapter(input);
      }
      item = saved;
      draft = lessonDraft(kind, saved);
      baseline = lessonDraft(kind, saved);
      errors = {};
      errorMessage = '';
      notice = 'Berhasil disimpan. Isian di bawah mengikuti respons server setelah sanitasi.';
      onsaved(kind === 'category' ? (saved as LessonCategoryAdmin).name : kind === 'subtest' ? (saved as LessonSubtestAdmin).name : (saved as ChapterAdmin).title);
    } catch (error) {
      errors = lessonFieldErrors(error);
      errorMessage = lessonEditorError(error, kind);
      focusContentError(form);
    } finally { busy = false; }
  }

  async function removeCurrent(): Promise<void> {
    if (!item || busy || !window.confirm(`Hapus ${label} ini? Penghapusan kategori/subtes ditolak jika masih memiliki data anak.`)) return;
    busy = true;
    deleting = true;
    try {
      if (kind === 'category') await deleteAdminLessonCategory(item.id);
      else if (kind === 'subtest') await deleteAdminSubtest(item.id);
      else await deleteAdminChapter(item.id);
      onsaved(`${label} dihapus`);
      onclose();
    } catch (error) {
      errorMessage = lessonEditorError(error, kind);
    } finally { busy = false; deleting = false; }
  }

  function fieldError(name: keyof LessonDraft): string | undefined { return errors[name]; }
</script>

<dialog use:contentModal aria-labelledby="lesson-editor-title" aria-busy={busy || loading} oncancel={(event) => { event.preventDefault(); close(); }} class="fixed inset-0 z-50 m-0 h-dvh max-h-none w-full max-w-none border-0 bg-transparent p-3 text-foreground backdrop:bg-primary/30 backdrop:backdrop-blur-sm sm:p-6">
  <div class="mx-auto flex max-h-full w-full max-w-3xl flex-col overflow-hidden rounded-3xl border border-border bg-card shadow-2xl">
    <header class="flex shrink-0 items-start justify-between gap-3 border-b border-border p-5 sm:p-6">
      <div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.15em] text-secondary-strong">Pengelolaan materi</p><h2 id="lesson-editor-title" bind:this={heading} data-dialog-heading tabindex="-1" class="mt-1 break-words text-2xl font-bold tracking-tight outline-none">{dialogTitle}</h2><p class="mt-1 text-sm text-muted-foreground">Data induk selalu dipilih dari daftar yang tersedia di server.</p></div>
      <button type="button" onclick={close} disabled={busy} aria-label={`Tutup form ${label}`} class={`${LESSONS_BUTTON} size-11 shrink-0 p-0`}><X size={18} aria-hidden="true" /></button>
    </header>
    <div class="min-h-0 overflow-y-auto p-5 sm:p-6">
      {#if loading}
        <p role="status" class="flex items-center gap-3 py-8 text-muted-foreground"><LoaderCircle size={20} class="animate-spin" aria-hidden="true" />Memuat data {label}…</p>
      {:else if loadError}
        <ErrorBanner title={`Data ${label} belum dapat dimuat`} message={loadError} /><button type="button" onclick={() => void load()} class={`${LESSONS_BUTTON} mt-4`}>Coba lagi</button>
      {:else}
        {#if notice}<p role="status" class="mb-5 break-words rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold">{notice}</p>{/if}
        {#if errorMessage}<ErrorBanner title={`Data ${label} belum tersimpan`} message={errorMessage} class="mb-5" />{/if}
        <form bind:this={form} onsubmit={save} novalidate>
          <fieldset disabled={busy} class="grid min-w-0 gap-5 sm:grid-cols-2">
            <legend class="sr-only">Isian {label}</legend>
            {#if kind === 'subtest'}
              <label class="block min-w-0 sm:col-span-2"><span class="mb-2 block text-sm font-semibold">Kategori induk <span aria-hidden="true" class="text-destructive">*</span></span><select bind:value={draft.category_id} class={LESSONS_INPUT} aria-invalid={Boolean(fieldError('category_id'))} aria-describedby={fieldError('category_id') ? 'lesson-category-error' : undefined}><option value="">Pilih kategori</option>{#each categories as parent (parent.id)}<option value={String(parent.id)}>{parent.name} · /{parent.slug}</option>{/each}</select>{#if fieldError('category_id')}<span id="lesson-category-error" class="mt-1 block text-sm font-medium text-destructive">{fieldError('category_id')}</span>{/if}</label>
            {:else if kind === 'chapter'}
              <label class="block min-w-0 sm:col-span-2"><span class="mb-2 block text-sm font-semibold">Subtes induk <span aria-hidden="true" class="text-destructive">*</span></span><select bind:value={draft.subtest_id} class={LESSONS_INPUT} aria-invalid={Boolean(fieldError('subtest_id'))} aria-describedby={fieldError('subtest_id') ? 'lesson-subtest-error' : undefined}><option value="">Pilih subtes</option>{#each subtests as parent (parent.id)}{@const parentCategory = categories.find((candidate) => candidate.id === parent.category_id)}<option value={String(parent.id)}>{parentCategory?.name ?? 'Kategori'} / {parent.name} · /{parent.slug}</option>{/each}</select>{#if fieldError('subtest_id')}<span id="lesson-subtest-error" class="mt-1 block text-sm font-medium text-destructive">{fieldError('subtest_id')}</span>{/if}</label>
            {/if}
            <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Slug URL <span aria-hidden="true" class="text-destructive">*</span></span><input bind:value={draft.slug} name="slug" autocomplete="off" spellcheck="false" class={LESSONS_INPUT} aria-invalid={Boolean(fieldError('slug'))} aria-describedby={fieldError('slug') ? 'lesson-slug-error' : 'lesson-slug-help'} /><span id="lesson-slug-help" class="mt-1 block text-xs leading-relaxed text-muted-foreground">Huruf kecil, angka, dan tanda hubung; tanpa spasi.</span>{#if fieldError('slug')}<span id="lesson-slug-error" class="mt-1 block text-sm font-medium text-destructive">{fieldError('slug')}</span>{/if}</label>
            <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Urutan tampilan <span aria-hidden="true" class="text-destructive">*</span></span><input bind:value={draft.order_index} name="order_index" inputmode="numeric" class={LESSONS_INPUT} aria-invalid={Boolean(fieldError('order_index'))} aria-describedby={fieldError('order_index') ? 'lesson-order-error' : undefined} />{#if fieldError('order_index')}<span id="lesson-order-error" class="mt-1 block text-sm font-medium text-destructive">{fieldError('order_index')}</span>{/if}</label>
            {#if kind === 'category' || kind === 'subtest'}
              <label class="block min-w-0 sm:col-span-2"><span class="mb-2 block text-sm font-semibold">Nama {label} <span aria-hidden="true" class="text-destructive">*</span></span><input bind:value={draft.name} name="name" class={LESSONS_INPUT} aria-invalid={Boolean(fieldError('name'))} aria-describedby={fieldError('name') ? 'lesson-name-error' : undefined} />{#if fieldError('name')}<span id="lesson-name-error" class="mt-1 block text-sm font-medium text-destructive">{fieldError('name')}</span>{/if}</label>
              <label class="block min-w-0 sm:col-span-2"><span class="mb-2 block text-sm font-semibold">Deskripsi <span class="font-normal text-muted-foreground">(opsional)</span></span><textarea bind:value={draft.description} name="description" rows="3" class={`${LESSONS_INPUT} resize-y`}></textarea></label>
            {:else}
              <label class="block min-w-0 sm:col-span-2"><span class="mb-2 block text-sm font-semibold">Judul chapter <span aria-hidden="true" class="text-destructive">*</span></span><input bind:value={draft.title} name="title" class={LESSONS_INPUT} aria-invalid={Boolean(fieldError('title'))} aria-describedby={fieldError('title') ? 'lesson-title-error' : undefined} />{#if fieldError('title')}<span id="lesson-title-error" class="mt-1 block text-sm font-medium text-destructive">{fieldError('title')}</span>{/if}</label>
              <label class="block min-w-0 sm:col-span-2"><span class="mb-2 block text-sm font-semibold">Konten HTML <span aria-hidden="true" class="text-destructive">*</span></span><textarea bind:value={draft.content} name="content" rows="15" spellcheck="true" class={`${LESSONS_INPUT} min-h-72 resize-y font-mono text-sm leading-relaxed`} aria-invalid={Boolean(fieldError('content'))} aria-describedby="lesson-content-help"></textarea><span id="lesson-content-help" class="mt-2 block text-xs leading-relaxed text-muted-foreground">Masukkan HTML yang sudah disiapkan; ini bukan editor visual. Server mempertahankan paragraf, heading, penekanan, daftar, kutipan, kode, garis pemisah, dan tautan HTTP(S). Tabel, gambar, class/style, matematika, dan callout akan dihapus. Jangan masukkan data rahasia.</span>{#if fieldError('content')}<span class="mt-1 block text-sm font-medium text-destructive">{fieldError('content')}</span>{/if}</label>
              <label class="flex min-w-0 items-start gap-3 rounded-2xl border border-border p-4 sm:col-span-2"><input bind:checked={draft.is_published} type="checkbox" class="mt-1 size-5 accent-primary focus-visible:outline-2 focus-visible:outline-ring" /><span><span class="block text-sm font-semibold">Terbitkan chapter</span><span class="mt-1 block text-xs leading-relaxed text-muted-foreground">Draft tidak memiliki tautan publik. Tautan hanya ditampilkan setelah tersimpan, jika slug kategori dan subtes ditemukan.</span></span></label>
            {/if}
          </fieldset>
          <div class="mt-6 flex flex-col-reverse gap-3 border-t border-border pt-5 sm:flex-row sm:items-center sm:justify-between">
            <div>{#if item}<button type="button" onclick={() => void removeCurrent()} disabled={busy} class={`${LESSONS_BUTTON} border-destructive/30 text-destructive hover:bg-destructive/5`}>{#if deleting}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}Hapus {label}{/if}</button>{/if}</div>
            <div class="flex flex-col-reverse gap-2 sm:flex-row"><button type="button" onclick={close} disabled={busy} class={LESSONS_BUTTON}>Tutup</button><button type="submit" disabled={busy || (kind === 'subtest' && !categories.length) || (kind === 'chapter' && !subtests.length)} class={LESSONS_PRIMARY}>{#if busy}<LoaderCircle size={17} class="animate-spin" aria-hidden="true" />Menyimpan…{:else}<Check size={17} aria-hidden="true" />Simpan {label}{/if}</button></div>
          </div>
        </form>
        {#if item}
          <section aria-label="Respons tersimpan dari server" class="mt-6 min-w-0 rounded-2xl border border-border bg-background p-4 sm:p-5">
            <h3 class="text-sm font-bold">Respons server tersimpan</h3>
            <p class="mt-1 break-words text-sm text-muted-foreground">ID {item.id} · Slug <code class="break-all">{item.slug}</code>{#if kind === 'chapter' && 'is_published' in item} · {item.is_published ? 'Terbit' : 'Draft'}{/if}</p>
            {#if kind === 'chapter' && 'content' in item}<pre class="mt-3 max-h-48 overflow-auto whitespace-pre-wrap break-words rounded-xl bg-surface p-3 text-xs leading-relaxed">{item.content || 'Konten kosong setelah sanitasi.'}</pre>{/if}
            {#if publicHref}<a href={publicHref} class="mt-3 inline-flex min-h-10 items-center font-semibold text-secondary-strong underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-ring">Buka chapter publik</a>{/if}
          </section>
        {/if}
      {/if}
    </div>
  </div>
</dialog>
