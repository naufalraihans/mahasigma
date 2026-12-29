<script lang="ts">
  import { onMount } from 'svelte';
  import { Check, ImagePlus, LoaderCircle, X } from 'lucide-svelte';
  import { createAdminBlogPost, getAdminBlogPost, updateAdminBlogPost, uploadAdminBlogCover } from '#lib/api/endpoints/admin-blog.ts';
  import type { AdminBlogPost } from '#lib/api/types/admin-blog.ts';
  import {
    BLOG_BUTTON, BLOG_INPUT, BLOG_PRIMARY, blogChanges, blogDraft, blogDraftErrors,
    blogEditorError, blogFieldErrors, blogInput, resolveBlogCoverUrl, validateBlogCoverFile,
    type BlogDraft, type BlogErrors
  } from '#lib/admin/blog-editor-helpers.ts';
  import { API_BASE_URL } from '#lib/api/env.ts';
  import { contentModal, focusContentError } from '#lib/admin/content-helpers.ts';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';

  type Props = { id: number | null; onclose: () => void; onsaved: (item: AdminBlogPost) => void };
  let { id, onclose, onsaved }: Props = $props();
  let item = $state<AdminBlogPost | null>(null);
  let draft = $state<BlogDraft>(blogDraft());
  let baseline = $state<BlogDraft>(blogDraft());
  let loading = $state(false);
  let saving = $state(false);
  let uploading = $state(false);
  let loadError = $state('');
  let errorMessage = $state('');
  let errors = $state<BlogErrors>({});
  let notice = $state('');
  let form: HTMLFormElement | undefined = $state();
  let coverPicker: HTMLInputElement | undefined = $state();
  let heading: HTMLHeadingElement | undefined = $state();
  let disposed = false;
  const busy = $derived(saving || uploading);
  const dirty = $derived(JSON.stringify(draft) !== JSON.stringify(baseline));
  const coverPreview = $derived(resolveBlogCoverUrl(draft.cover_image_url, API_BASE_URL));

  onMount(() => {
    if (id !== null) void load();
    return () => { disposed = true; };
  });

  async function load(): Promise<void> {
    if (id === null) return;
    loading = true;
    loadError = '';
    try {
      const result = await getAdminBlogPost(id);
      if (disposed) return;
      item = result;
      draft = blogDraft(result);
      baseline = blogDraft(result);
    } catch (error) {
      if (!disposed) loadError = blogEditorError(error);
    } finally { if (!disposed) loading = false; }
  }

  function close(): void {
    if (busy || loading) return;
    if (dirty && !window.confirm('Tutup form dan buang perubahan artikel yang belum disimpan?')) return;
    onclose();
  }

  function validate(): boolean {
    errors = blogDraftErrors(draft);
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
    saving = true;
    errors = {};
    try {
      let saved: AdminBlogPost;
      if (item) {
        const patch = blogChanges(draft, baseline);
        if (!Object.keys(patch).length) { notice = 'Tidak ada perubahan data.'; return; }
        saved = await updateAdminBlogPost(item.id, patch);
      } else {
        saved = await createAdminBlogPost(blogInput(draft));
      }
      item = saved;
      draft = blogDraft(saved);
      baseline = blogDraft(saved);
      errors = {};
      errorMessage = '';
      notice = 'Berhasil disimpan. Isi dan tanggal di bawah mengikuti respons server.';
      onsaved(saved);
    } catch (error) {
      errors = blogFieldErrors(error);
      errorMessage = blogEditorError(error);
      focusContentError(form);
    } finally { saving = false; }
  }

  async function uploadCover(event: Event): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    const validation = validateBlogCoverFile(file);
    if (validation) {
      errors = { ...errors, cover_image_url: validation };
      errorMessage = validation;
      input.value = '';
      return;
    }
    uploading = true;
    errors = { ...errors, cover_image_url: undefined };
    errorMessage = '';
    notice = '';
    try {
      const result = await uploadAdminBlogCover(file);
      draft.cover_image_url = result.url;
      notice = `Sampul terunggah (${result.filename}, ${result.size.toLocaleString('id-ID')} byte). URL sudah dimasukkan ke form; tekan Simpan artikel untuk menyimpannya.`;
    } catch (error) {
      errorMessage = blogEditorError(error);
      errors = { ...errors, cover_image_url: errorMessage };
    } finally {
      uploading = false;
      input.value = '';
    }
  }

  function clearCover(): void {
    if (busy) return;
    draft.cover_image_url = '';
    errors = { ...errors, cover_image_url: undefined };
  }

  function fieldError(name: keyof BlogDraft): string | undefined { return errors[name]; }
</script>

<dialog use:contentModal aria-labelledby="blog-editor-title" aria-busy={busy || loading} oncancel={(event) => { event.preventDefault(); close(); }} class="fixed inset-0 z-50 m-0 h-dvh max-h-none w-full max-w-none border-0 bg-transparent p-3 text-foreground backdrop:bg-primary/30 backdrop:backdrop-blur-sm sm:p-6">
  <div class="mx-auto flex max-h-full w-full max-w-4xl flex-col overflow-hidden rounded-3xl border border-border bg-card shadow-2xl">
    <header class="flex shrink-0 items-start justify-between gap-3 border-b border-border p-5 sm:p-6"><div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.15em] text-secondary-strong">Pengelolaan blog</p><h2 id="blog-editor-title" bind:this={heading} data-dialog-heading tabindex="-1" class="mt-1 break-words text-2xl font-bold tracking-tight outline-none">{item ? 'Edit artikel' : 'Tulis artikel'}</h2><p class="mt-1 text-sm text-muted-foreground">Editor teks sederhana. HTML terbatas akan disanitasi server.</p></div><button type="button" onclick={close} disabled={busy} aria-label="Tutup form artikel" class={`${BLOG_BUTTON} size-11 shrink-0 p-0`}><X size={18} aria-hidden="true" /></button></header>
    <div class="min-h-0 overflow-y-auto p-5 sm:p-6">
      {#if loading}
        <p role="status" class="flex items-center gap-3 py-8 text-muted-foreground"><LoaderCircle size={20} class="animate-spin" aria-hidden="true" />Memuat detail artikel…</p>
      {:else if loadError}
        <ErrorBanner title="Detail artikel belum dapat dimuat" message={loadError} /><button type="button" onclick={() => void load()} class={`${BLOG_BUTTON} mt-4`}>Coba lagi</button>
      {:else}
        {#if notice}<p role="status" class="mb-5 break-words rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold">{notice}</p>{/if}
        {#if errorMessage}<ErrorBanner title="Artikel belum tersimpan" message={errorMessage} class="mb-5" />{/if}
        <form bind:this={form} onsubmit={save} novalidate>
          <fieldset disabled={busy} class="grid min-w-0 gap-5 sm:grid-cols-2">
            <legend class="sr-only">Isian artikel blog</legend>
            <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Judul <span aria-hidden="true" class="text-destructive">*</span></span><input bind:value={draft.title} name="title" class={BLOG_INPUT} aria-invalid={Boolean(fieldError('title'))} aria-describedby={fieldError('title') ? 'blog-title-error' : undefined} />{#if fieldError('title')}<span id="blog-title-error" class="mt-1 block text-sm font-medium text-destructive">{fieldError('title')}</span>{/if}</label>
            <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Slug URL <span aria-hidden="true" class="text-destructive">*</span></span><input bind:value={draft.slug} name="slug" autocomplete="off" spellcheck="false" class={BLOG_INPUT} aria-invalid={Boolean(fieldError('slug'))} aria-describedby={fieldError('slug') ? 'blog-slug-error' : 'blog-slug-help'} /><span id="blog-slug-help" class="mt-1 block text-xs leading-relaxed text-muted-foreground">Huruf kecil, angka, dan tanda hubung.</span>{#if fieldError('slug')}<span id="blog-slug-error" class="mt-1 block text-sm font-medium text-destructive">{fieldError('slug')}</span>{/if}</label>
            <label class="block min-w-0 sm:col-span-2"><span class="mb-2 block text-sm font-semibold">Ringkasan <span class="font-normal text-muted-foreground">(opsional)</span></span><textarea bind:value={draft.excerpt} name="excerpt" rows="3" class={`${BLOG_INPUT} resize-y`} aria-invalid={Boolean(fieldError('excerpt'))}></textarea></label>
            <fieldset class="grid min-w-0 gap-4 rounded-2xl border border-border p-4 sm:col-span-2 sm:grid-cols-2"><legend class="px-1 text-sm font-semibold">Status dan waktu publikasi</legend>
              <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Status artikel</span><select bind:value={draft.status} class={BLOG_INPUT} aria-invalid={Boolean(fieldError('status'))}><option value="draft">Draft</option><option value="published">Terbit</option></select>{#if fieldError('status')}<span class="mt-1 block text-sm font-medium text-destructive">{fieldError('status')}</span>{/if}</label>
              <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Tanggal dan waktu publikasi <span class="font-normal text-muted-foreground">(opsional)</span></span><input bind:value={draft.published_at} type="datetime-local" class={BLOG_INPUT} aria-invalid={Boolean(fieldError('published_at'))} aria-describedby="blog-publish-help" />{#if fieldError('published_at')}<span class="mt-1 block text-sm font-medium text-destructive">{fieldError('published_at')}</span>{/if}<span id="blog-publish-help" class="mt-1 block text-xs leading-relaxed text-muted-foreground">Zona waktu perangkat digunakan saat mengirim tanggal. Artikel terbit baru tanpa tanggal akan diberi waktu server. Pada edit, mengubah ke Terbit dengan tanggal tersimpan null tidak membuat artikel terbit; masukkan waktu, misalnya sekarang atau jadwal mendatang.</span></label>
              {#if item}<p class="text-xs leading-relaxed text-muted-foreground sm:col-span-2">Tanggal publikasi tersimpan saat ini: {item.published_at ? formatDateTimeWIB(item.published_at) : 'Belum ditentukan'}.</p>{/if}
            </fieldset>
            <label class="block min-w-0 sm:col-span-2"><span class="mb-2 block text-sm font-semibold">Konten HTML <span aria-hidden="true" class="text-destructive">*</span></span><textarea bind:value={draft.content} name="content" rows="16" spellcheck="true" class={`${BLOG_INPUT} min-h-80 resize-y font-mono text-sm leading-relaxed`} aria-invalid={Boolean(fieldError('content'))} aria-describedby="blog-content-help"></textarea><span id="blog-content-help" class="mt-2 block text-xs leading-relaxed text-muted-foreground">Masukkan HTML yang sudah disiapkan; ini bukan editor visual. Server mempertahankan paragraf, heading, penekanan, daftar, kutipan, kode, garis pemisah, dan tautan HTTP(S). Tabel, gambar inline, class/style, matematika, dan callout akan dihapus. Untuk gambar gunakan sampul di bawah.</span>{#if fieldError('content')}<span class="mt-1 block text-sm font-medium text-destructive">{fieldError('content')}</span>{/if}</label>
            <section aria-labelledby="blog-cover-heading" class="min-w-0 rounded-2xl border border-border p-4 sm:col-span-2"><h3 id="blog-cover-heading" class="text-sm font-semibold">Sampul artikel</h3><p class="mt-1 text-xs leading-relaxed text-muted-foreground">JPEG, PNG, atau WebP; maksimal 5 MiB. Server juga memeriksa isi file. Gambar hanya menjadi sampul, bukan konten inline.</p>
              {#if coverPreview}<img src={coverPreview} alt={`Pratinjau sampul untuk ${draft.title || 'artikel'}`} class="mt-4 aspect-[16/9] w-full max-w-xl rounded-2xl border border-border object-cover" />{/if}
              <p class="mt-3 break-words text-xs text-muted-foreground">URL sampul: {draft.cover_image_url || 'Belum ada'}</p>
              {#if fieldError('cover_image_url')}<p role="alert" class="mt-2 text-sm font-medium text-destructive">{fieldError('cover_image_url')}</p>{/if}
              <input bind:this={coverPicker} type="file" accept="image/jpeg,image/png,image/webp" onchange={uploadCover} disabled={busy} class="sr-only" aria-label="Pilih file sampul JPEG PNG atau WebP" />
              <div class="mt-4 flex flex-wrap gap-2"><button type="button" onclick={() => coverPicker?.click()} disabled={busy} class={BLOG_BUTTON}>{#if uploading}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />Mengunggah…{:else}<ImagePlus size={16} aria-hidden="true" />Unggah sampul{/if}</button>{#if draft.cover_image_url}<button type="button" onclick={clearCover} disabled={busy} class={BLOG_BUTTON}>Hapus sampul</button>{/if}</div>
              {#if uploading}<p role="status" class="mt-2 text-xs text-muted-foreground">Mengirim file dan menyimpan URL sampul… Jangan tutup form dahulu.</p>{/if}
            </section>
          </fieldset>
          <div class="mt-6 flex flex-col-reverse gap-2 border-t border-border pt-5 sm:flex-row sm:justify-end"><button type="button" onclick={close} disabled={busy} class={BLOG_BUTTON}>Tutup</button><button type="submit" disabled={busy} class={BLOG_PRIMARY}>{#if busy}<LoaderCircle size={17} class="animate-spin" aria-hidden="true" />Menyimpan…{:else}<Check size={17} aria-hidden="true" />Simpan artikel{/if}</button></div>
        </form>
        {#if item}<section aria-label="Respons tersimpan dari server" class="mt-6 min-w-0 rounded-2xl border border-border bg-background p-4 sm:p-5"><h3 class="text-sm font-bold">Respons server tersimpan</h3><p class="mt-1 break-words text-sm text-muted-foreground">ID {item.id} · {item.status === 'published' ? 'Terbit' : 'Draft'} · tanggal publikasi {item.published_at ? formatDateTimeWIB(item.published_at) : 'Belum ditentukan'}</p><p class="mt-2 break-words text-xs text-muted-foreground">{item.content || 'Konten kosong setelah sanitasi.'}</p></section>{/if}
      {/if}
    </div>
  </div>
</dialog>
