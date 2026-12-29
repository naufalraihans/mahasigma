<script lang="ts">
  import { tick } from 'svelte';
  import { ExternalLink, RefreshCw, X } from 'lucide-svelte';
  import type { OrderDetail } from '#lib/api/types.ts';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import NoticeBanner from '#lib/shared/components/NoticeBanner.svelte';
  import { formatRupiah } from '#lib/shared/format/currency.ts';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import { isPendingOrder, isSyncableOrder, safePaymentUrl } from '#lib/user/helpers.ts';
  import OrderStatusBadge from './OrderStatusBadge.svelte';

  interface Props {
    open: boolean;
    orderId: number | null;
    detail: OrderDetail | null;
    loading: boolean;
    error: string;
    syncBusy: boolean;
    syncPolling: boolean;
    syncRemainingSeconds: number;
    syncMessage: string;
    syncError: string;
    onClose: () => void;
    onSync: () => void;
  }

  let {
    open,
    orderId,
    detail,
    loading,
    error,
    syncBusy,
    syncPolling,
    syncRemainingSeconds,
    syncMessage,
    syncError,
    onClose,
    onSync
  }: Props = $props();

  let closeButton = $state<HTMLButtonElement | undefined>(undefined);
  let wasOpen = false;

  const payUrl = $derived(safePaymentUrl(detail?.payment_url));
  const pending = $derived(detail ? isPendingOrder(detail.status) : false);
  const syncable = $derived(detail ? isSyncableOrder(detail.status) : false);
  const syncDisabled = $derived(syncBusy || syncRemainingSeconds > 0);

  $effect(() => {
    if (open && !wasOpen) {
      wasOpen = true;
      void tick().then(() => closeButton?.focus());
    } else if (!open && wasOpen) {
      wasOpen = false;
    }
  });

  function handleKeydown(event: KeyboardEvent): void {
    if (open && event.key === 'Escape') {
      event.preventDefault();
      onClose();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <div class="fixed inset-0 z-50 flex justify-end">
    <button
      type="button"
      tabindex="-1"
      aria-label="Tutup detail order"
      class="absolute inset-0 cursor-default bg-primary-active/50 backdrop-blur-sm"
      onclick={onClose}
    ></button>

    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="order-drawer-title"
      class="relative flex h-full w-full max-w-md flex-col overflow-y-auto border-l border-border bg-card shadow-card"
    >
      <div class="sticky top-0 z-10 flex items-start justify-between gap-3 border-b border-border bg-card px-5 py-4">
        <div class="min-w-0">
          <p class="text-label text-muted-foreground">Detail transaksi</p>
          <h2 id="order-drawer-title" class="mt-1 break-all text-lg font-bold text-foreground">
            {detail ? detail.order_code : orderId ? `Order #${orderId}` : 'Order'}
          </h2>
        </div>
        <button
          bind:this={closeButton}
          type="button"
          aria-label="Tutup detail order"
          class="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          onclick={onClose}
        >
          <X size={20} aria-hidden="true" />
        </button>
      </div>

      <div class="flex-1 space-y-5 px-5 py-5">
        {#if loading}
          <div class="flex flex-col items-center gap-3 py-10 text-center" role="status" aria-live="polite">
            <span
              class="size-9 animate-spin rounded-full border-[3px] border-primary/25 border-t-primary"
              aria-hidden="true"
            ></span>
            <p class="text-sm font-medium text-foreground">Memuat detail order…</p>
          </div>
        {:else if error}
          <ErrorBanner id="order-detail-error" message={error} />
        {:else if detail}
          <div class="flex flex-wrap items-center justify-between gap-3">
            <OrderStatusBadge status={detail.status} />
            <p class="text-2xl font-bold tabular-nums text-foreground">
              {formatRupiah(detail.amount)}
            </p>
          </div>

          <dl class="space-y-3 rounded-2xl border border-border bg-surface/50 p-4 text-sm">
            <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
              <dt class="text-muted-foreground">Paket</dt>
              <dd class="break-words text-right font-semibold text-foreground">{detail.package.name}</dd>
            </div>
            <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
              <dt class="text-muted-foreground">Kode order</dt>
              <dd class="break-all text-right font-medium text-foreground">{detail.order_code}</dd>
            </div>
            <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
              <dt class="text-muted-foreground">Dibuat</dt>
              <dd class="text-right text-foreground">
                <time datetime={detail.created_at}>{formatDateTimeWIB(detail.created_at)}</time>
              </dd>
            </div>
            <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
              <dt class="text-muted-foreground">Batas bayar</dt>
              <dd class="text-right text-foreground">
                {#if detail.payment_expires_at}
                  <time datetime={detail.payment_expires_at}>
                    {formatDateTimeWIB(detail.payment_expires_at)}
                  </time>
                {:else}
                  -
                {/if}
              </dd>
            </div>
            <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
              <dt class="text-muted-foreground">Dibayar</dt>
              <dd class="text-right text-foreground">
                {#if detail.paid_at}
                  <time datetime={detail.paid_at}>{formatDateTimeWIB(detail.paid_at)}</time>
                {:else}
                  -
                {/if}
              </dd>
            </div>
          </dl>

          {#if detail.entitlement}
            <div class="rounded-2xl border border-primary/20 bg-surface/80 p-4 text-sm">
              <p class="font-bold text-foreground">Akses paket aktif</p>
              <p class="mt-1 text-muted-foreground">
                Diberikan {formatDateTimeWIB(detail.entitlement.granted_at)} ·
                {detail.entitlement.expires_at
                  ? `berlaku sampai ${formatDateTimeWIB(detail.entitlement.expires_at)}`
                  : 'berlaku selamanya'}
              </p>
            </div>
          {/if}

          {#if pending && payUrl}
            <div class="space-y-3">
              <a
                href={payUrl}
                rel="noopener"
                class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-full bg-primary px-6 py-3 text-base font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              >
                Lanjutkan pembayaran
                <ExternalLink size={16} aria-hidden="true" />
              </a>
            </div>
          {/if}

          {#if pending && !payUrl}
            <p class="text-sm leading-relaxed text-muted-foreground">
              Tautan pembayaran belum tersedia untuk order ini. Coba cek status beberapa saat lagi.
            </p>
          {/if}

          {#if syncable}
            <div class="space-y-3 rounded-2xl border border-border p-4">
              <div>
                <h3 class="text-sm font-bold text-foreground">Status pembayaran</h3>
                <p class="mt-1 text-xs leading-relaxed text-muted-foreground">
                  {#if detail.status === 'expired'}
                    Batas waktu pembayaran telah lewat. Jika pembayaran sudah diproses, statusnya masih
                    dapat dikonfirmasi ke server.
                  {:else}
                    Status diambil langsung dari server. Kembali dari halaman pembayaran belum tentu lunas
                    sampai pembayaran terkonfirmasi.
                  {/if}
                </p>
              </div>

              {#if syncError}
                <ErrorBanner id="order-sync-error" message={syncError} />
              {/if}
              {#if syncMessage}
                <NoticeBanner tone="info" message={syncMessage} />
              {/if}

              <Button
                type="button"
                variant="outline"
                class="w-full"
                loading={syncBusy}
                disabled={syncDisabled}
                onclick={onSync}
              >
                <RefreshCw size={16} aria-hidden="true" />
                {#if syncBusy}
                  Mengecek status…
                {:else if syncRemainingSeconds > 0}
                  Cek lagi dalam {syncRemainingSeconds} detik
                {:else if detail.status === 'expired'}
                  Periksa konfirmasi pembayaran
                {:else}
                  Cek status pembayaran
                {/if}
              </Button>
              {#if syncRemainingSeconds > 0}
                <p class="text-center text-xs text-muted-foreground">
                  Sinkronisasi dibatasi 1 kali per 60 detik per order.
                </p>
              {/if}
              {#if syncPolling}
                <p class="text-xs leading-relaxed text-muted-foreground">
                  Status akan diperiksa otomatis setiap 60 detik, maksimal 5 kali termasuk pemeriksaan
                  awal. Tutup detail order untuk menghentikannya.
                </p>
              {/if}
            </div>
          {:else if detail.status === 'paid'}
            <NoticeBanner
              tone="success"
              message="Pembayaran sudah lunas. Akses paket sudah tercatat di akun kamu."
            />
          {:else}
            <p class="rounded-xl border border-border bg-background px-4 py-3 text-sm leading-relaxed text-muted-foreground">
              Order ini sudah final dan tidak dapat dibayar atau disinkronkan lagi.
            </p>
          {/if}
        {/if}
      </div>

      <div class="sticky bottom-0 border-t border-border bg-card px-5 py-4">
        <Button type="button" variant="ghost" class="w-full" onclick={onClose}>Tutup</Button>
      </div>
    </div>
  </div>
{/if}
