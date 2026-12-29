<script lang="ts">
  import { onDestroy } from 'svelte';
  import { ArrowUpRight, ReceiptText } from 'lucide-svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { ApiError } from '#lib/api/errors.ts';
  import { getOrder, syncOrder } from '#lib/api/endpoints/order.ts';
  import type { OrderDetail } from '#lib/api/types.ts';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import NoticeBanner from '#lib/shared/components/NoticeBanner.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import { DEFAULT_PER_PAGE, buildListHref } from '#lib/shared/pagination.ts';
  import { loginHref } from '#lib/shared/validation/auth.ts';
  import { reset } from '#lib/stores/session.svelte.ts';
  import OrderDetailDrawer from '#lib/user/components/OrderDetailDrawer.svelte';
  import OrderTable from '#lib/user/components/OrderTable.svelte';
  import { apiErrorMessage } from '#lib/user/errors.ts';
  import { isSyncableOrder, parseOrderId } from '#lib/user/helpers.ts';
  import {
    SYNC_POLL_INTERVAL_MS,
    canContinueSyncPolling,
    createSyncPollSession,
    orderSyncThrottle,
    recordSyncPollRequest,
    stopSyncPollSession,
    type SyncPollSession
  } from '#lib/user/sync-throttle.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const rawOrder = $derived(page.url.searchParams.get('order'));
  const drawerOpen = $derived(rawOrder !== null && rawOrder !== '');
  const parsedOrderId = $derived(parseOrderId(rawOrder));
  const activeOrderId = $derived(drawerOpen ? parsedOrderId : null);
  const orders = $derived(data.orders ?? []);
  const meta = $derived(data.meta);

  let detail = $state<OrderDetail | null>(null);
  let detailLoading = $state(false);
  let detailError = $state('');
  let syncBusy = $state(false);
  let syncPolling = $state(false);
  let syncMessage = $state('');
  let syncError = $state('');
  let nowTick = $state(Date.now());
  let requestSeq = 0;
  let lastOrderKey: string | null = null;
  let disposed = false;
  let drawerClosing = false;
  let activeRequestController: AbortController | null = null;
  let pollTimer: ReturnType<typeof setTimeout> | undefined;
  let pollSession: SyncPollSession | null = null;
  const syncEligible = $derived(isSyncableOrder(detail?.status));

  // Drawer mengikuti ?order= (deep-link, refresh, bookmark). Query callback DOKU lain diabaikan.
  $effect(() => {
    const raw = rawOrder;
    const key = raw ?? '__closed__';
    if (key === lastOrderKey) return;
    lastOrderKey = key;
    stopPolling();
    void loadDetail(raw, parseOrderId(raw));
  });

  $effect(() => {
    if (!drawerOpen || !syncEligible) return;
    nowTick = Date.now();
    const timer = setInterval(() => {
      nowTick = Date.now();
    }, 1000);
    return () => clearInterval(timer);
  });

  const syncRemainingSeconds = $derived(
    drawerOpen && detail && syncEligible
      ? orderSyncThrottle.remainingSeconds(detail.id, nowTick)
      : 0
  );

  onDestroy(() => {
    disposed = true;
    stopPolling(false);
    activeRequestController?.abort();
    activeRequestController = null;
    requestSeq += 1;
  });

  function stopPolling(updateState = true): void {
    if (pollTimer !== undefined) {
      clearTimeout(pollTimer);
      pollTimer = undefined;
    }
    if (pollSession) stopSyncPollSession(pollSession);
    pollSession = null;
    if (updateState && !disposed) syncPolling = false;
  }

  function abortActiveRequest(): void {
    activeRequestController?.abort();
    activeRequestController = null;
  }

  function isCurrentRequest(seq: number, id: number): boolean {
    return !disposed && !drawerClosing && seq === requestSeq && drawerOpen && activeOrderId === id;
  }

  async function loadDetail(raw: string | null, id: number | null): Promise<void> {
    drawerClosing = false;
    abortActiveRequest();
    const seq = ++requestSeq;
    syncBusy = false;
    syncMessage = '';
    syncError = '';
    if (!raw) {
      detail = null;
      detailLoading = false;
      detailError = '';
      return;
    }
    if (id === null) {
      detail = null;
      detailLoading = false;
      detailError = 'Order tidak ditemukan.';
      return;
    }
    detail = null;
    detailError = '';
    detailLoading = true;
    const controller = new AbortController();
    activeRequestController = controller;
    try {
      const result = await getOrder(id, undefined, controller.signal);
      if (!isCurrentRequest(seq, id)) return;
      detail = result;
    } catch (error) {
      if (!isCurrentRequest(seq, id)) return;
      detail = null;
      if (error instanceof ApiError && error.status === 404) {
        detailError = 'Order tidak ditemukan.';
        return;
      }
      if (error instanceof ApiError && error.status === 401) {
        reset();
        await goto(loginHref({ next: `/transaksi?order=${id}` }), { replace: true });
        return;
      }
      detailError = apiErrorMessage(error, 'Gagal memuat detail order. Coba lagi ya.');
    } finally {
      if (activeRequestController === controller) activeRequestController = null;
      if (isCurrentRequest(seq, id)) detailLoading = false;
    }
  }

  function scheduleNextPoll(session: SyncPollSession, seq: number): void {
    if (pollSession !== session || !detail || !canContinueSyncPolling(session, detail.status)) {
      if (pollSession === session) stopPolling();
      return;
    }
    const delay = Math.max(
      SYNC_POLL_INTERVAL_MS,
      orderSyncThrottle.remainingMs(session.orderId, Date.now())
    );
    pollTimer = setTimeout(() => {
      pollTimer = undefined;
      void runSyncRequest(session.orderId, seq, session);
    }, delay);
    syncPolling = true;
  }

  async function runSyncRequest(
    id: number,
    seq: number,
    session: SyncPollSession | null
  ): Promise<void> {
    if (!isCurrentRequest(seq, id) || syncBusy || !detail || detail.id !== id) return;
    const now = Date.now();
    if (session) {
      if (pollSession !== session || !canContinueSyncPolling(session, detail.status)) return;
      if (!recordSyncPollRequest(session, orderSyncThrottle, now)) {
        scheduleNextPoll(session, seq);
        return;
      }
    } else {
      if (!isSyncableOrder(detail.status) || !orderSyncThrottle.canSync(id, now)) return;
      orderSyncThrottle.record(id, now);
    }

    syncBusy = true;
    syncError = '';
    syncMessage = '';
    nowTick = now;
    const controller = new AbortController();
    activeRequestController = controller;
    try {
      const updated = await syncOrder(id, undefined, controller.signal);
      if (!isCurrentRequest(seq, id)) return;
      detail = updated;
      if (updated.status === 'paid') {
        syncMessage = 'Pembayaran sudah terkonfirmasi lunas.';
        stopPolling();
      } else if (updated.status === 'pending') {
        syncMessage = 'Status masih menunggu konfirmasi pembayaran.';
      } else if (updated.status === 'expired') {
        syncMessage = 'Batas waktu pembayaran telah lewat; status transaksi DOKU masih dapat diperiksa.';
      } else if (updated.status === 'failed') {
        syncMessage = 'Pembayaran berstatus gagal. Order ini tidak dapat disinkronkan lagi.';
        stopPolling();
      } else if (updated.status === 'canceled') {
        syncMessage = 'Order berstatus dibatalkan dan tidak dapat disinkronkan lagi.';
        stopPolling();
      } else {
        syncMessage = 'Status order terbaru sudah diperbarui.';
        stopPolling();
      }

      if (isSyncableOrder(updated.status)) {
        if (session) {
          scheduleNextPoll(session, seq);
        } else {
          const nextSession = createSyncPollSession(id);
          pollSession = nextSession;
          scheduleNextPoll(nextSession, seq);
        }
      }
    } catch (error) {
      if (!isCurrentRequest(seq, id)) return;
      stopPolling();
      if (error instanceof ApiError && error.status === 404) {
        detail = null;
        detailError = 'Order tidak ditemukan.';
        return;
      }
      if (error instanceof ApiError && error.status === 401) {
        reset();
        await goto(loginHref({ next: `/transaksi?order=${id}` }), { replace: true });
        return;
      }
      if (error instanceof ApiError && error.status === 502) {
        syncError =
          'Gateway pembayaran lagi bermasalah. Status belum terkonfirmasi; coba cek lagi setelah jeda 60 detik.';
        return;
      }
      syncError = 'Status belum terkonfirmasi. Coba cek lagi setelah jeda 60 detik.';
    } finally {
      if (activeRequestController === controller) activeRequestController = null;
      if (isCurrentRequest(seq, id)) {
        syncBusy = false;
        nowTick = Date.now();
      }
    }
  }

  async function handleSync(): Promise<void> {
    if (!detail || syncBusy || !isSyncableOrder(detail.status)) return;
    stopPolling();
    await runSyncRequest(detail.id, requestSeq, null);
  }

  function hrefForPage(target: number): string {
    return buildListHref('/transaksi', {
      page: target,
      perPage: data.perPage,
      defaultPerPage: DEFAULT_PER_PAGE
    });
  }

  function openOrder(orderId: number): void {
    const params = new URLSearchParams();
    if (data.page > 1) params.set('page', String(data.page));
    if (data.perPage !== DEFAULT_PER_PAGE) params.set('per_page', String(data.perPage));
    params.set('order', String(orderId));
    void goto(`/transaksi?${params.toString()}`, { reset: false });
  }

  async function closeDrawer(): Promise<void> {
    drawerClosing = true;
    stopPolling();
    abortActiveRequest();
    requestSeq += 1;
    syncBusy = false;
    const params = new URLSearchParams(page.url.search);
    params.delete('order');
    const query = params.toString();
    const target = query ? `${page.url.pathname}?${query}` : page.url.pathname;
    await goto(target, { replace: true, reset: false });
  }

  const LINK_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-5 py-2.5 text-sm font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
</script>

<SeoHead
  title="Transaksi | Mahasigma"
  description="Riwayat pembelian paket tryout dan status pembayaran akun Mahasigma kamu."
/>

<PageHeader
  title="Transaksi"
  titleAccent="paketmu."
  description="Riwayat pembelian paket tryout dan status pembayarannya. Klik satu order untuk melihat detail."
/>

<div class="mt-6">
  <NoticeBanner
    tone="info"
    message="Sudah kembali dari halaman pembayaran? Pilih order yang sesuai di daftar transaksi, lalu periksa statusnya. Kembali dari halaman pembayaran bukan bukti pembayaran lunas."
  />
</div>

<section class="mt-8" aria-labelledby="order-list-heading">
  <div class="mb-4 flex flex-wrap items-end justify-between gap-3">
    <div>
      <p class="text-label text-muted-foreground">Riwayat order</p>
      <h2 id="order-list-heading" class="mt-1 text-xl font-bold tracking-tight text-foreground">
        Daftar transaksi
      </h2>
    </div>
    {#if orders.length > 0}
      <p
        class="inline-flex items-center gap-2 rounded-full border border-border bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
      >
        <ReceiptText size={16} class="text-secondary-strong" aria-hidden="true" />
        {meta.total} transaksi
      </p>
    {/if}
  </div>

  {#if orders.length > 0}
    <OrderTable {orders} {activeOrderId} onSelect={openOrder} />
    <Pagination page={meta.page} pageCount={meta.total_pages} hrefFor={hrefForPage} label="Paginasi transaksi" />
  {:else if data.page > 1}
    {#snippet pageEmptyAction()}
      <a href={hrefForPage(1)} class={LINK_BUTTON}>Kembali ke halaman pertama</a>
    {/snippet}
    <EmptyState
      title="Halaman tidak ditemukan"
      description="Halaman ini tidak memiliki data transaksi. Kembali ke halaman pertama untuk melihat riwayat order kamu."
      action={pageEmptyAction}
    />
  {:else}
    {#snippet orderEmptyAction()}
      <a href="/shop" class={LINK_BUTTON}>
        Lihat paket tryout
        <ArrowUpRight size={16} aria-hidden="true" />
      </a>
    {/snippet}
    <EmptyState
      title="Belum ada transaksi"
      description="Order paket tryout yang kamu buat akan muncul di sini beserta status pembayarannya. Mulai dari halaman paket tryout kalau ingin membeli akses."
      action={orderEmptyAction}
    />
  {/if}
</section>

<OrderDetailDrawer
  open={drawerOpen}
  orderId={parsedOrderId}
  {detail}
  loading={detailLoading}
  error={detailError}
  {syncBusy}
  {syncPolling}
  {syncRemainingSeconds}
  {syncMessage}
  {syncError}
  onClose={closeDrawer}
  onSync={handleSync}
/>
