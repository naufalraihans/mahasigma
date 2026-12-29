<script lang="ts">
  import { goto, invalidateAll } from '$app/navigation';
  import { ArrowUpRight, ChevronDown, CircleDollarSign, Clock3, ExternalLink, LoaderCircle, Search, X } from 'lucide-svelte';
  import type { AdminOrderDetail, AdminOrderSummary } from '#lib/api/types/admin.ts';
  import { adminPaymentHref, adminQueryString, orderStatusLabel } from '#lib/admin/helpers.ts';
  import { formatRupiah } from '#lib/shared/format/currency.ts';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let searchInput: HTMLInputElement | undefined = $state();
  let pendingId = $state<number | null>(null);
  let detailErrorLocal = $state('');

  function modal(node: HTMLDialogElement): { destroy(): void } {
    if (!node.open) node.showModal();
    return {
      destroy() {
        if (node.open) node.close();
      }
    };
  }

  const statusStyles: Record<string, string> = {
    pending: 'bg-amber-50 text-amber-800',
    paid: 'bg-emerald-50 text-emerald-800',
    expired: 'bg-slate-100 text-slate-700',
    failed: 'bg-rose-50 text-rose-800',
    canceled: 'bg-slate-100 text-slate-700'
  };
  const queryBase = $derived({ q: data.query.q, status: data.query.status, per_page: data.query.perPage });
  const pageHref = (page: number) => `/admin/orders?${adminQueryString({ ...queryBase, page })}`;

  function statusClass(status: string): string {
    return statusStyles[status] ?? 'bg-slate-100 text-slate-700';
  }

  async function showOrder(order: AdminOrderSummary): Promise<void> {
    pendingId = order.id;
    detailErrorLocal = '';
    const params = new URLSearchParams(window.location.search);
    params.set('order', String(order.id));
    try {
      await goto(`/admin/orders?${params}`, { reset: false });
    } finally {
      pendingId = null;
    }
  }

  async function closeDetail(): Promise<void> {
    const params = new URLSearchParams(window.location.search);
    params.delete('order');
    detailErrorLocal = '';
    await goto(`/admin/orders${params.size ? `?${params}` : ''}`, { reset: false });
  }

  function submitSearch(event: SubmitEvent): void {
    event.preventDefault();
    const form = event.currentTarget as HTMLFormElement;
    const statusSelect = form.elements.namedItem('status') as HTMLSelectElement | null;
    const params = new URLSearchParams();
    const q = searchInput?.value.trim();
    if (q) params.set('q', q);
    if (statusSelect?.value) params.set('status', statusSelect.value);
    params.set('page', '1');
    params.set('per_page', String(data.query.perPage));
    void goto(`/admin/orders?${params}`);
  }

  async function retryDetails(): Promise<void> {
    if (!data.selectedOrderId) return;
    detailErrorLocal = '';
    await invalidateAll();
  }

  function displayStatus(order: Pick<AdminOrderDetail, 'status'> | Pick<AdminOrderSummary, 'status'>): string {
    return orderStatusLabel(order.status);
  }
</script>

<svelte:head>
  <title>Pesanan | Admin Mahasigma</title>
  <meta name="description" content="Daftar pesanan dan detail status pembayaran Mahasigma." />
</svelte:head>

<div class="space-y-6 sm:space-y-8">
  <header>
    <p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Operasional transaksi</p>
    <h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Pesanan</h1>
    <p class="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground sm:text-base">Pantau pesanan dan riwayat pembayaran. API tidak menyediakan identitas pembeli di daftar maupun detail.</p>
  </header>

  <form onsubmit={submitSearch} class="grid gap-3 rounded-3xl border border-border bg-card p-4 sm:grid-cols-[minmax(200px,1fr)_220px_auto] sm:items-end sm:p-5">
    <label class="block min-w-0">
      <span class="mb-2 block text-sm font-semibold">Cari kode pesanan</span>
      <span class="relative block"><Search size={17} class="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-muted-foreground" aria-hidden="true" /><input bind:this={searchInput} name="q" type="search" value={data.query.q ?? ''} placeholder="Contoh: MS-…" class="min-h-11 w-full min-w-0 rounded-xl border border-border bg-background pl-10 pr-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15" /></span>
    </label>
    <label class="block min-w-0">
      <span class="mb-2 block text-sm font-semibold">Status pesanan</span>
      <span class="relative block">
        <select name="status" value={data.query.status ?? ''} class="min-h-11 w-full appearance-none rounded-xl border border-border bg-background px-3 pr-9 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15">
          <option value="">Semua status</option><option value="pending">Menunggu pembayaran</option><option value="paid">Dibayar</option><option value="expired">Kedaluwarsa</option><option value="failed">Gagal</option><option value="canceled">Dibatalkan</option>
        </select><ChevronDown size={16} class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
      </span>
    </label>
    <button type="submit" class="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-primary px-4 text-sm font-bold text-primary-foreground hover:bg-primary-hover"><Search size={16} aria-hidden="true" /> Cari</button>
  </form>

  {#if data.errorMessage}
    <ErrorBanner title="Daftar pesanan belum dapat dimuat" message={data.errorMessage} />
  {:else if data.result}
    {#if data.result.data.length === 0}
      <EmptyState title={data.query.q || data.query.status ? 'Tidak ada pesanan yang cocok' : 'Belum ada pesanan'} description={data.query.q || data.query.status ? 'Ubah pencarian atau filter status untuk melihat hasil lain.' : 'Pesanan akan muncul setelah transaksi dibuat. Tidak ada pesanan contoh.'} />
    {:else}
      <section class="overflow-hidden rounded-3xl border border-border bg-card" aria-label="Daftar pesanan">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-4 sm:px-5"><h2 class="font-bold">Hasil pesanan</h2><p class="text-sm text-muted-foreground">{data.result.meta.total.toLocaleString('id-ID')} pesanan</p></div>
        <div class="divide-y divide-border">
          {#each data.result.data as order (order.id)}
            <article class="flex min-w-0 flex-col gap-4 px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-5">
              <div class="flex min-w-0 items-start gap-3">
                <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-surface text-primary"><CircleDollarSign size={19} aria-hidden="true" /></span>
                <div class="min-w-0">
                  <h3 class="break-all text-sm font-bold sm:text-base">{order.order_code}</h3>
                  <p class="mt-0.5 break-words text-sm text-muted-foreground">{order.package.name} · {formatRupiah(order.amount)}</p>
                  <p class="mt-1 text-xs text-muted-foreground">Dibuat {formatDateTimeWIB(order.created_at)}</p>
                  <p class="mt-1 text-xs text-muted-foreground">Identitas pembeli tidak tersedia melalui kontrak API ini.</p>
                </div>
              </div>
              <div class="flex flex-wrap items-center justify-between gap-2 pl-[52px] sm:justify-end sm:pl-0">
                <span class={`rounded-full px-2.5 py-1 text-xs font-bold ${statusClass(order.status)}`}>{displayStatus(order)}</span>
                <button type="button" disabled={pendingId === order.id} onclick={() => showOrder(order)} class="inline-flex min-h-10 items-center justify-center gap-2 rounded-xl border border-border px-3 text-sm font-semibold hover:bg-surface disabled:opacity-60">
                  {#if pendingId === order.id}<LoaderCircle size={15} class="animate-spin" aria-hidden="true" />{:else}<ArrowUpRight size={15} aria-hidden="true" />{/if} Detail
                </button>
              </div>
            </article>
          {/each}
        </div>
      </section>
      <Pagination page={data.result.meta.page} pageCount={data.result.meta.total_pages} hrefFor={pageHref} label="Paginasi pesanan" />
    {/if}
  {/if}
</div>

{#if data.selectedOrderId}
    <dialog use:modal aria-labelledby="order-detail-title" oncancel={(event) => { event.preventDefault(); void closeDetail(); }} onclick={(event) => { if (event.target === event.currentTarget) void closeDetail(); }} class="fixed inset-0 z-50 m-0 grid h-[100dvh] max-h-none w-full max-w-none place-items-end border-0 bg-transparent p-0 text-foreground backdrop:bg-primary/30 backdrop:backdrop-blur-sm sm:place-items-center sm:p-5">
    <div class="max-h-[92dvh] w-full max-w-2xl overflow-y-auto rounded-t-3xl border border-border bg-card p-5 shadow-2xl sm:rounded-3xl sm:p-7">
      <div class="flex items-start justify-between gap-4">
        <div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.15em] text-secondary-strong">Detail pesanan</p><h2 id="order-detail-title" class="mt-1 break-all text-2xl font-bold tracking-tight">{data.selectedOrder?.order_code ?? `Pesanan #${data.selectedOrderId}`}</h2></div>
        <button type="button" onclick={() => void closeDetail()} aria-label="Tutup detail pesanan" class="grid size-10 shrink-0 place-items-center rounded-xl border border-border hover:bg-surface"><X size={18} aria-hidden="true" /></button>
      </div>
      {#if data.detailError || detailErrorLocal}
        <ErrorBanner title="Detail tidak dapat dimuat" message={detailErrorLocal || data.detailError || ''} class="mt-5" />
        <button type="button" onclick={() => void retryDetails()} class="mt-4 min-h-11 rounded-xl bg-primary px-4 text-sm font-bold text-primary-foreground hover:bg-primary-hover">Coba lagi</button>
      {:else if data.selectedOrder}
        {@const order: AdminOrderDetail = data.selectedOrder}
        <div class="mt-6 grid gap-3 sm:grid-cols-2">
          <div class="rounded-2xl border border-border bg-background p-4"><p class="text-xs font-semibold text-muted-foreground">Paket</p><p class="mt-1 break-words font-bold">{order.package.name}</p></div>
          <div class="rounded-2xl border border-border bg-background p-4"><p class="text-xs font-semibold text-muted-foreground">Nominal</p><p class="mt-1 font-bold">{formatRupiah(order.amount)}</p></div>
          <div class="rounded-2xl border border-border bg-background p-4"><p class="text-xs font-semibold text-muted-foreground">Status</p><p class="mt-1"><span class={`rounded-full px-2.5 py-1 text-xs font-bold ${statusClass(order.status)}`}>{displayStatus(order)}</span></p></div>
          <div class="rounded-2xl border border-border bg-background p-4"><p class="text-xs font-semibold text-muted-foreground">Waktu dibuat</p><p class="mt-1 break-words text-sm font-semibold">{formatDateTimeWIB(order.created_at)}</p></div>
          <div class="rounded-2xl border border-border bg-background p-4"><p class="text-xs font-semibold text-muted-foreground">Batas pembayaran</p><p class="mt-1 break-words text-sm font-semibold">{formatDateTimeWIB(order.payment_expires_at)}</p></div>
          <div class="rounded-2xl border border-border bg-background p-4"><p class="text-xs font-semibold text-muted-foreground">Waktu dibayar</p><p class="mt-1 break-words text-sm font-semibold">{formatDateTimeWIB(order.paid_at)}</p></div>
        </div>
        <p class="mt-4 rounded-2xl border border-border bg-surface/60 px-4 py-3 text-sm leading-relaxed text-muted-foreground">Identitas pembeli tidak disediakan oleh API admin; tidak ada nama atau email pembeli yang dapat ditampilkan.</p>
        {#if adminPaymentHref(order.payment_url)}
          <a href={adminPaymentHref(order.payment_url)} target="_blank" rel="noopener noreferrer" class="mt-4 inline-flex min-h-11 items-center gap-2 rounded-xl border border-border px-3 text-sm font-semibold hover:bg-surface">Buka tautan pembayaran <ExternalLink size={15} aria-hidden="true" /></a>
        {/if}
        {#if order.entitlement}
          <section class="mt-6 border-t border-border pt-5"><h3 class="font-bold">Akses paket terkait</h3><p class="mt-2 text-sm text-muted-foreground">Entitlement #{order.entitlement.id} · pengguna ID {order.entitlement.user_id} · paket ID {order.entitlement.package_id}</p><p class="mt-1 text-xs text-muted-foreground">Diberikan {formatDateTimeWIB(order.entitlement.granted_at)} · berakhir {formatDateTimeWIB(order.entitlement.expires_at)}</p></section>
        {:else}
          <p class="mt-5 text-sm text-muted-foreground">Belum ada entitlement yang terkait dengan pesanan ini.</p>
        {/if}
        <section class="mt-6 border-t border-border pt-5">
          <h3 class="font-bold">Riwayat webhook pembayaran</h3>
          {#if order.webhooks.length}
            <ul class="mt-3 space-y-2">
              {#each order.webhooks as webhook (webhook.id)}
                <li class="flex flex-col gap-1 rounded-2xl border border-border p-3 sm:flex-row sm:items-center sm:justify-between"><span class="text-sm font-semibold">{webhook.provider} · {webhook.transaction_status ?? 'Status tidak tersedia'}</span><span class="text-xs text-muted-foreground">{formatDateTimeWIB(webhook.processed_at)}</span></li>
              {/each}
            </ul>
          {:else}
            <p class="mt-2 text-sm text-muted-foreground">Belum ada riwayat webhook untuk pesanan ini.</p>
          {/if}
        </section>
      {:else}
        <p role="status" class="mt-7 flex items-center gap-3 text-sm text-muted-foreground"><Clock3 size={17} aria-hidden="true" /> Memuat detail pesanan…</p>
      {/if}
    </div>
    </dialog>
{/if}
