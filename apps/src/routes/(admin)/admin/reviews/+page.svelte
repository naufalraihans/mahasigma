<script lang="ts">
  import { goto, invalidate } from '$app/navigation';
  import { navigating } from '$app/state';
  import { Edit3, LoaderCircle, Plus, Star, Trash2, X } from 'lucide-svelte';
  import { deleteAdminReview } from '#lib/api/endpoints/admin-content.ts';
  import type { ReviewAdmin } from '#lib/api/types/admin-content.ts';
  import { CONTENT_BUTTON, CONTENT_INPUT, CONTENT_PRIMARY, contentError } from '#lib/admin/content-helpers.ts';
  import ReviewContentEditor from '#lib/admin/components/ReviewContentEditor.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import { buildListHref } from '#lib/shared/pagination.ts';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let editorOpen = $state(false);
  let selected = $state<ReviewAdmin | null>(null);
  let deletingId = $state<number | null>(null);
  let notice = $state('');
  let actionError = $state('');
  const pageHref = (page: number) => buildListHref('/admin/reviews', { page, perPage: data.query.per_page, filters: { is_published: data.query.is_published } });

  function edit(item: ReviewAdmin | null): void {
    selected = item;
    editorOpen = true;
  }

  async function refresh(): Promise<void> {
    try { await invalidate('admin-content:reviews'); }
    catch { actionError = 'Daftar testimoni belum diperbarui. Muat ulang daftar untuk melihat perubahan terakhir.'; }
  }

  function saved(item: ReviewAdmin): void {
    actionError = '';
    notice = `Testimoni dari ${item.author_name} berhasil disimpan.`;
    void refresh();
  }

  async function remove(item: ReviewAdmin): Promise<void> {
    if (deletingId !== null || !window.confirm(`Hapus testimoni dari ${item.author_name}? Testimoni akan hilang dari halaman publik dan tindakan ini tidak dapat dibatalkan.`)) return;
    deletingId = item.id;
    actionError = '';
    try {
      await deleteAdminReview(item.id);
      notice = `Testimoni dari ${item.author_name} berhasil dihapus.`;
      await refresh();
    } catch (error) { actionError = contentError(error); }
    finally { deletingId = null; }
  }

  function filter(event: SubmitEvent): void {
    event.preventDefault();
    const fields = new FormData(event.currentTarget as HTMLFormElement);
    const published = fields.get('is_published');
    void goto(buildListHref('/admin/reviews', {
      perPage: Number(fields.get('per_page')) || 20,
      filters: { is_published: published === 'true' ? true : published === 'false' ? false : undefined }
    }));
  }
</script>

<svelte:head><title>Testimoni | Admin Mahasigma</title><meta name="description" content="Kelola dan moderasi testimoni peserta Mahasigma." /></svelte:head>

<div class="space-y-6 sm:space-y-8">
  <header class="flex flex-col gap-5 sm:flex-row sm:items-end sm:justify-between">
    <div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Konten & moderasi</p><h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Testimoni</h1><p class="mt-2 max-w-2xl text-base leading-relaxed text-muted-foreground">Kelola cerita peserta dan tentukan testimoni yang tampil di halaman publik.</p></div>
    <button type="button" onclick={() => edit(null)} class={`${CONTENT_PRIMARY} shrink-0`}><Plus size={18} aria-hidden="true" />Tambah testimoni</button>
  </header>

  {#if notice}<div role="status" class="flex items-start justify-between gap-3 rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold"><span class="min-w-0 break-words self-center">{notice}</span><button type="button" onclick={() => (notice = '')} aria-label="Tutup pemberitahuan" class={`${CONTENT_BUTTON} size-11 shrink-0 p-0`}><X size={17} aria-hidden="true" /></button></div>{/if}
  {#if actionError}<ErrorBanner title="Tindakan belum berhasil" message={actionError} />{/if}

  <form onsubmit={filter} class="grid gap-4 rounded-3xl border border-border bg-card p-4 sm:grid-cols-[minmax(0,1fr)_160px_auto] sm:items-end sm:p-5">
    <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Status publikasi</span><select name="is_published" value={data.query.is_published === undefined ? '' : String(data.query.is_published)} class={CONTENT_INPUT}><option value="">Semua status</option><option value="true">Dipublikasikan</option><option value="false">Belum dipublikasikan</option></select></label>
    <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Per halaman</span><select name="per_page" value={String(data.query.per_page)} class={CONTENT_INPUT}>{#each Array.from(new Set([data.query.per_page, 20, 50, 100])).sort((a, b) => a - b) as count}<option value={String(count)}>{count}</option>{/each}</select></label>
    <button type="submit" class={CONTENT_BUTTON}>Terapkan filter</button>
  </form>

  <section aria-label="Daftar testimoni" aria-busy={Boolean(navigating.to)} class="space-y-4">
    {#if navigating.to}<p role="status" class="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle size={17} class="animate-spin" aria-hidden="true" />Memuat testimoni…</p>{/if}
    {#if data.errorMessage}
      <ErrorBanner title="Daftar testimoni belum dapat dimuat" message={data.errorMessage} /><button type="button" onclick={() => void refresh()} class={CONTENT_BUTTON}>Coba lagi</button>
    {:else if data.result}
      <p class="text-sm text-muted-foreground">{data.result.meta.total.toLocaleString('id-ID')} testimoni ditemukan</p>
      {#if data.result.data.length === 0}
        <EmptyState title={data.query.page > 1 ? 'Halaman ini tidak memiliki testimoni' : data.query.is_published !== undefined ? 'Tidak ada testimoni yang cocok' : 'Belum ada testimoni'} description="Tambahkan testimoni baru atau ubah filter untuk melihat data yang tersedia.">
          {#snippet action()}<a href="/admin/reviews" class={CONTENT_BUTTON}>Reset daftar</a>{/snippet}
        </EmptyState>
      {:else}
        <div class="divide-y divide-border overflow-hidden rounded-3xl border border-border bg-card">
          {#each data.result.data as item (item.id)}
            <article class="min-w-0 p-4 sm:p-6">
              <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                <div class="min-w-0 flex-1"><h2 class="break-words text-lg font-bold">{item.author_name}</h2><p class="mt-1 break-words text-sm text-muted-foreground">{item.author_school || 'Sekolah belum diisi'} · {item.user_id === null ? 'Tanpa akun tertaut' : `Pengguna #${item.user_id}`}</p><p class="mt-2 flex items-center gap-1.5 text-sm font-semibold"><Star size={16} class="fill-accent text-primary" aria-hidden="true" />Rating {item.rating} dari 5</p></div>
                <span class={`w-fit shrink-0 rounded-full px-3 py-1.5 text-xs font-bold ${item.is_published ? 'bg-primary/10 text-primary' : 'bg-surface text-muted-foreground'}`}>{item.is_published ? 'Dipublikasikan' : 'Belum dipublikasikan'}</span>
              </div>
              <p class="mt-4 whitespace-pre-wrap break-words text-base leading-relaxed [overflow-wrap:anywhere]">{item.content}</p>
              <div class="mt-5 flex flex-col gap-4 border-t border-border pt-4 sm:flex-row sm:items-center sm:justify-between"><p class="min-w-0 text-xs leading-relaxed text-muted-foreground">Diperbarui {formatDateTimeWIB(item.updated_at)}</p><div class="flex shrink-0 flex-wrap gap-2"><button type="button" onclick={() => edit(item)} disabled={deletingId !== null} aria-label={`Edit testimoni ${item.author_name}`} class={CONTENT_BUTTON}><Edit3 size={16} aria-hidden="true" />Edit</button><button type="button" onclick={() => void remove(item)} disabled={deletingId !== null} aria-label={`Hapus testimoni ${item.author_name}`} class={`${CONTENT_BUTTON} border-destructive/30 text-destructive hover:bg-destructive/5`}>{#if deletingId === item.id}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}<Trash2 size={16} aria-hidden="true" />{/if}Hapus</button></div></div>
            </article>
          {/each}
        </div>
      {/if}
      <Pagination page={data.result.meta.page} pageCount={data.result.meta.total_pages} hrefFor={pageHref} label="Paginasi testimoni admin" />
    {/if}
  </section>
</div>

{#if editorOpen}<ReviewContentEditor item={selected} onclose={() => (editorOpen = false)} onsaved={saved} />{/if}
