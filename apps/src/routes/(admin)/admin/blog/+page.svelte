<script lang="ts">
  import { goto, invalidate } from '$app/navigation';
  import { navigating } from '$app/state';
  import { Edit3, LoaderCircle, Plus, Search, Trash2 } from 'lucide-svelte';
  import { deleteAdminBlogPost } from '#lib/api/endpoints/admin-blog.ts';
  import type { AdminBlogPost, BlogStatus } from '#lib/api/types/admin-blog.ts';
  import { BLOG_BUTTON, BLOG_INPUT, BLOG_PRIMARY, blogEditorError, resolveBlogCoverUrl } from '#lib/admin/blog-editor-helpers.ts';
  import BlogEditor from '#lib/admin/components/BlogEditor.svelte';
  import { API_BASE_URL } from '#lib/api/env.ts';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import { buildListHref } from '#lib/shared/pagination.ts';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let editorOpen = $state(false);
  let selectedId = $state<number | null>(null);
  let deletingId = $state<number | null>(null);
  let notice = $state('');
  let actionError = $state('');
  let searchForm: HTMLFormElement | undefined = $state();
  const total = $derived(data.result?.meta.total ?? 0);
  const pageHref = (page: number) => buildListHref('/admin/blog', {
    page, perPage: data.query.per_page, filters: { q: data.query.q, status: data.query.status }
  });

  function edit(id: number | null): void { selectedId = id; editorOpen = true; }

  async function refresh(): Promise<void> {
    try { await invalidate('admin-blog:list'); }
    catch { actionError = 'Daftar blog belum diperbarui. Muat ulang untuk melihat perubahan terakhir.'; }
  }

  function saved(item: AdminBlogPost): void {
    actionError = '';
    notice = `Artikel “${item.title}” berhasil disimpan. Daftar diperbarui dari server.`;
    void refresh();
  }

  async function remove(item: AdminBlogPost): Promise<void> {
    if (deletingId !== null || !window.confirm(`Hapus artikel “${item.title}” (${item.slug})? Artikel akan dihapus permanen.`)) return;
    deletingId = item.id;
    actionError = '';
    try {
      await deleteAdminBlogPost(item.id);
      notice = `Artikel “${item.title}” berhasil dihapus.`;
      await refresh();
    } catch (error) { actionError = blogEditorError(error); }
    finally { deletingId = null; }
  }

  function search(event: SubmitEvent): void {
    event.preventDefault();
    const fields = new FormData(event.currentTarget as HTMLFormElement);
    const status = String(fields.get('status') ?? '');
    void goto(buildListHref('/admin/blog', {
      perPage: data.query.per_page,
      filters: { q: String(fields.get('q') ?? '').trim() || undefined, status: status === 'draft' || status === 'published' ? status as BlogStatus : undefined }
    }));
  }

  function retry(): void { void goto('/admin/blog', { invalidateAll: true, replaceState: true }); }
</script>

<svelte:head><title>Blog | Admin Mahasigma</title><meta name="description" content="Kelola artikel blog Mahasigma." /></svelte:head>

<div class="min-w-0 space-y-6 sm:space-y-8">
  <header class="flex min-w-0 flex-col gap-5 sm:flex-row sm:items-end sm:justify-between"><div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Konten publik</p><h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Blog</h1><p class="mt-2 max-w-2xl text-base leading-relaxed text-muted-foreground">Kelola artikel draft dan terbit, jadwal publikasi, serta gambar sampul. Konten HTML disanitasi server.</p></div><button type="button" onclick={() => edit(null)} class={`${BLOG_PRIMARY} shrink-0`}><Plus size={18} aria-hidden="true" />Tulis artikel</button></header>

  {#if notice}<p role="status" class="break-words rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold">{notice}</p>{/if}
  {#if actionError}<ErrorBanner title="Tindakan belum berhasil" message={actionError} />{/if}

  <form bind:this={searchForm} onsubmit={search} class="grid min-w-0 gap-4 rounded-3xl border border-border bg-card p-4 sm:grid-cols-[minmax(0,1fr)_180px_auto] sm:items-end sm:p-5">
    <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Cari artikel</span><input name="q" type="search" value={data.query.q ?? ''} placeholder="Judul, slug, ringkasan, atau isi" class={BLOG_INPUT} /></label>
    <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Status</span><select name="status" value={data.query.status ?? ''} class={BLOG_INPUT}><option value="">Semua status</option><option value="draft">Draft</option><option value="published">Terbit</option></select></label>
    <button type="submit" class={BLOG_BUTTON}><Search size={17} aria-hidden="true" />Terapkan</button>
  </form>

  <section aria-label="Daftar artikel blog" aria-busy={Boolean(navigating.to)} class="min-w-0 space-y-4">
    {#if navigating.to}<p role="status" class="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle size={17} class="animate-spin" aria-hidden="true" />Memuat artikel…</p>{/if}
    {#if data.errorMessage}
      <ErrorBanner title="Daftar artikel belum dapat dimuat" message={data.errorMessage} /><button type="button" onclick={retry} class={BLOG_BUTTON}>Coba lagi</button>
    {:else if data.result}
      <p class="text-sm text-muted-foreground">{total.toLocaleString('id-ID')} artikel ditemukan</p>
      {#if data.result.data.length === 0}
        <EmptyState title={data.query.page > 1 ? 'Halaman ini kosong' : data.query.q || data.query.status ? 'Tidak ada artikel yang cocok' : 'Belum ada artikel'} description="Coba ubah pencarian atau status, atau mulai dengan membuat artikel baru.">{#snippet action()}<button type="button" onclick={() => edit(null)} class={BLOG_BUTTON}><Plus size={16} aria-hidden="true" />Tulis artikel</button>{/snippet}</EmptyState>
      {:else}
        <div class="divide-y divide-border overflow-hidden rounded-3xl border border-border bg-card">
          {#each data.result.data as item (item.id)}
            {@const cover = resolveBlogCoverUrl(item.cover_image_url, API_BASE_URL)}
            <article class="flex min-w-0 flex-col gap-4 p-4 sm:p-6 xl:flex-row xl:items-start xl:justify-between">
              {#if cover}<img src={cover} alt={`Sampul artikel ${item.title}`} loading="lazy" class="aspect-[16/9] w-full max-w-56 shrink-0 rounded-2xl border border-border object-cover" />{/if}
              <div class="min-w-0 flex-1"><div class="flex flex-wrap items-center gap-2"><h2 class="break-words text-lg font-bold [overflow-wrap:anywhere]">{item.title}</h2><span class={`rounded-full px-2.5 py-1 text-xs font-semibold ${item.status === 'published' ? 'bg-secondary/15 text-secondary-strong' : 'bg-surface text-muted-foreground'}`}>{item.status === 'published' ? 'Terbit' : 'Draft'}</span></div><p class="mt-1 break-words text-sm text-muted-foreground [overflow-wrap:anywhere]">/{item.slug}</p>{#if item.excerpt}<p class="mt-2 break-words text-sm leading-relaxed text-muted-foreground">{item.excerpt}</p>{/if}<p class="mt-3 line-clamp-3 break-words text-sm leading-relaxed text-muted-foreground">{item.content.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim() || 'Konten kosong setelah sanitasi.'}</p><dl class="mt-3 grid min-w-0 gap-x-5 gap-y-1 text-xs text-muted-foreground sm:grid-cols-2"><div class="min-w-0"><dt class="inline font-semibold">Penulis dari server: </dt><dd class="inline break-words">{item.author_name}</dd></div><div><dt class="inline font-semibold">Dibuat: </dt><dd class="inline">{formatDateTimeWIB(item.created_at)}</dd></div><div><dt class="inline font-semibold">Tanggal publikasi tersimpan: </dt><dd class="inline">{item.published_at ? formatDateTimeWIB(item.published_at) : 'Belum ditentukan'}</dd></div><div><dt class="inline font-semibold">Diperbarui: </dt><dd class="inline">{formatDateTimeWIB(item.updated_at)}</dd></div></dl></div>
              <div class="flex shrink-0 flex-wrap gap-2 xl:justify-end"><button type="button" onclick={() => edit(item.id)} disabled={deletingId !== null} aria-label={`Edit artikel ${item.title}`} class={BLOG_BUTTON}><Edit3 size={16} aria-hidden="true" />Edit</button><button type="button" onclick={() => void remove(item)} disabled={deletingId !== null} aria-label={`Hapus artikel ${item.title}`} class={`${BLOG_BUTTON} border-destructive/30 text-destructive hover:bg-destructive/5`}>{#if deletingId === item.id}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}<Trash2 size={16} aria-hidden="true" />{/if}Hapus</button></div>
            </article>
          {/each}
        </div>
      {/if}
      <Pagination page={data.result.meta.page} pageCount={data.result.meta.total_pages} hrefFor={pageHref} label="Paginasi artikel blog" />
    {/if}
  </section>
</div>

{#if editorOpen}<BlogEditor id={selectedId} onclose={() => (editorOpen = false)} onsaved={saved} />{/if}
