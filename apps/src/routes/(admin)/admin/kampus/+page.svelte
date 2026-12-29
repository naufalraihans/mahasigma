<script lang="ts">
  import { goto, invalidate } from '$app/navigation';
  import { navigating } from '$app/state';
  import { Edit3, LoaderCircle, Plus, Search, Trash2, X } from 'lucide-svelte';
  import { deleteAdminUniversity } from '#lib/api/endpoints/admin-content.ts';
  import type { UniversityAdmin, UniversityAdminDetail } from '#lib/api/types/admin-content.ts';
  import { CONTENT_BUTTON, CONTENT_INPUT, CONTENT_PRIMARY, contentError } from '#lib/admin/content-helpers.ts';
  import UniversityContentEditor from '#lib/admin/components/UniversityContentEditor.svelte';
  import UniversityLogo from '#lib/public/components/UniversityLogo.svelte';
  import { resolveUniversityLocation } from '#lib/public/catalog-helpers.ts';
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
  const pageHref = (page: number) => buildListHref('/admin/kampus', { page, perPage: data.query.per_page, filters: { q: data.query.q } });

  function edit(id: number | null): void { selectedId = id; editorOpen = true; }

  async function refresh(): Promise<void> {
    try { await invalidate('admin-content:universities'); }
    catch { actionError = 'Daftar kampus belum diperbarui. Muat ulang daftar untuk melihat perubahan terakhir.'; }
  }

  function saved(item: UniversityAdminDetail): void {
    actionError = '';
    notice = `Data ${item.name} berhasil diperbarui.`;
    void refresh();
  }

  async function remove(item: UniversityAdmin): Promise<void> {
    if (deletingId !== null || !window.confirm(`Hapus kampus ${item.name} beserta SELURUH program studinya? Kampus dan program studi akan hilang dari halaman publik. Tindakan ini tidak dapat dibatalkan.`)) return;
    deletingId = item.id;
    actionError = '';
    try {
      await deleteAdminUniversity(item.id);
      notice = `Kampus ${item.name} beserta program studinya berhasil dihapus.`;
      await refresh();
    } catch (error) { actionError = contentError(error); }
    finally { deletingId = null; }
  }

  function search(event: SubmitEvent): void {
    event.preventDefault();
    const fields = new FormData(event.currentTarget as HTMLFormElement);
    void goto(buildListHref('/admin/kampus', { perPage: Number(fields.get('per_page')) || 20, filters: { q: String(fields.get('q') ?? '').trim() || undefined } }));
  }
</script>

<svelte:head><title>Kampus | Admin Mahasigma</title><meta name="description" content="Kelola profil kampus dan program studi Mahasigma." /></svelte:head>

<div class="space-y-6 sm:space-y-8">
  <header class="flex flex-col gap-5 sm:flex-row sm:items-end sm:justify-between"><div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Direktori pendidikan</p><h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Kampus</h1><p class="mt-2 max-w-2xl text-base leading-relaxed text-muted-foreground">Kelola profil kampus dan program studi yang dapat dijelajahi peserta.</p></div><button type="button" onclick={() => edit(null)} class={`${CONTENT_PRIMARY} shrink-0`}><Plus size={18} aria-hidden="true" />Tambah kampus</button></header>

  {#if notice}<div role="status" class="flex items-start justify-between gap-3 rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold"><span class="min-w-0 break-words self-center">{notice}</span><button type="button" onclick={() => (notice = '')} aria-label="Tutup pemberitahuan" class={`${CONTENT_BUTTON} size-11 shrink-0 p-0`}><X size={17} aria-hidden="true" /></button></div>{/if}
  {#if actionError}<ErrorBanner title="Tindakan belum berhasil" message={actionError} />{/if}

  <form onsubmit={search} class="grid gap-4 rounded-3xl border border-border bg-card p-4 sm:grid-cols-[minmax(0,1fr)_160px_auto] sm:items-end sm:p-5">
    <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Cari kampus</span><input name="q" type="search" value={data.query.q ?? ''} placeholder="Kata kunci kampus" class={CONTENT_INPUT} /></label>
    <label class="block min-w-0"><span class="mb-2 block text-sm font-semibold">Per halaman</span><select name="per_page" value={String(data.query.per_page)} class={CONTENT_INPUT}>{#each Array.from(new Set([data.query.per_page, 20, 50, 100])).sort((a, b) => a - b) as count}<option value={String(count)}>{count}</option>{/each}</select></label>
    <button type="submit" class={CONTENT_BUTTON}><Search size={17} aria-hidden="true" />Cari</button>
  </form>

  <section aria-label="Daftar kampus" aria-busy={Boolean(navigating.to)} class="space-y-4">
    {#if navigating.to}<p role="status" class="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle size={17} class="animate-spin" aria-hidden="true" />Memuat kampus…</p>{/if}
    {#if data.errorMessage}
      <ErrorBanner title="Daftar kampus belum dapat dimuat" message={data.errorMessage} /><button type="button" onclick={() => void refresh()} class={CONTENT_BUTTON}>Coba lagi</button>
    {:else if data.result}
      <p class="text-sm text-muted-foreground">{data.result.meta.total.toLocaleString('id-ID')} kampus ditemukan</p>
      {#if data.result.data.length === 0}
        <EmptyState title={data.query.page > 1 ? 'Halaman ini tidak memiliki kampus' : data.query.q ? 'Tidak ada kampus yang cocok' : 'Belum ada kampus'} description="Tambahkan kampus baru atau ubah kata kunci untuk melihat data yang tersedia.">{#snippet action()}<a href="/admin/kampus" class={CONTENT_BUTTON}>Reset daftar</a>{/snippet}</EmptyState>
      {:else}
        <div class="divide-y divide-border overflow-hidden rounded-3xl border border-border bg-card">
          {#each data.result.data as item (item.id)}
            <article class="flex min-w-0 flex-col gap-5 p-4 sm:p-6 xl:flex-row xl:items-center xl:justify-between">
              <div class="flex min-w-0 items-start gap-4"><div class="shrink-0"><UniversityLogo name={item.name} shortName={item.short_name} logoUrl={item.logo_url} size="md" /></div><div class="min-w-0"><h2 class="break-words text-lg font-bold [overflow-wrap:anywhere]">{item.name}</h2><p class="mt-1 break-words text-sm text-muted-foreground">{resolveUniversityLocation(item.city, item.province)}</p><p class="mt-1 break-words text-xs text-muted-foreground [overflow-wrap:anywhere]">{item.slug}{item.short_name ? ` · ${item.short_name}` : ''}</p><p class="mt-2 text-xs text-muted-foreground">Diperbarui {formatDateTimeWIB(item.updated_at)}</p></div></div>
              <div class="flex shrink-0 flex-wrap gap-2"><button type="button" onclick={() => edit(item.id)} disabled={deletingId !== null} aria-label={`Kelola kampus ${item.name}`} class={CONTENT_BUTTON}><Edit3 size={16} aria-hidden="true" />Kelola</button><button type="button" onclick={() => void remove(item)} disabled={deletingId !== null} aria-label={`Hapus kampus ${item.name}`} class={`${CONTENT_BUTTON} border-destructive/30 text-destructive hover:bg-destructive/5`}>{#if deletingId === item.id}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}<Trash2 size={16} aria-hidden="true" />{/if}Hapus</button></div>
            </article>
          {/each}
        </div>
      {/if}
      <Pagination page={data.result.meta.page} pageCount={data.result.meta.total_pages} hrefFor={pageHref} label="Paginasi kampus admin" />
    {/if}
  </section>
</div>

{#if editorOpen}<UniversityContentEditor id={selectedId} onclose={() => (editorOpen = false)} onsaved={saved} />{/if}
