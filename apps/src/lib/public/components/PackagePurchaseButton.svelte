<script lang="ts">
  import { ApiError } from '#lib/api/errors.ts';
  import { getMe } from '#lib/api/endpoints/auth.ts';
  import { createOrder } from '#lib/api/endpoints/order.ts';
  import { packagePath, safeHttpUrl } from '#lib/public/catalog-helpers.ts';
  import Button from '#lib/shared/components/Button.svelte';

  interface Props {
    packageId: number;
    packageSlug: string;
  }

  let { packageId, packageSlug }: Props = $props();

  let busy = $state(false);
  let errorMessage = $state<string | null>(null);
  let errorCode = $state<string | null>(null);

  const loginHref = $derived(`/login?next=${encodeURIComponent(packagePath(packageSlug))}`);

  function goToLogin() {
    window.location.assign(loginHref);
  }

  async function handleBuy() {
    if (busy) return;
    busy = true;
    errorMessage = null;
    errorCode = null;

    try {
      // Cek session dulu agar pengguna anonim tidak pernah memicu request order.
      try {
        await getMe();
      } catch (err) {
        // 401 = belum login. NETWORK_ERROR (0)/403 dari pengecekan session juga diarahkan
        // ke halaman masuk, misalnya saat API menolak origin dev lokal atau sesi tak terbaca.
        if (err instanceof ApiError && (err.status === 401 || err.status === 403 || err.status === 0)) {
          goToLogin();
          return;
        }
        throw err;
      }

      const order = await createOrder(packageId);
      const paymentUrl = safeHttpUrl(order.payment_url);
      if (paymentUrl) {
        window.location.assign(paymentUrl);
        return;
      }

      errorMessage = 'Tautan pembayaran belum tersedia. Coba lagi beberapa saat atau periksa halaman Transaksi.';
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 401) {
          goToLogin();
          return;
        }
        // 403/409/422/502/500: tampilkan pesan dari API di tempat, tanpa redirect.
        errorMessage = err.message;
        errorCode = err.code;
      } else {
        errorMessage = 'Terjadi kendala saat membuat pesanan. Coba lagi beberapa saat lagi.';
      }
    } finally {
      busy = false;
    }
  }
</script>

<div class="space-y-3" data-buy-area>
  <div data-buy-button>
    <Button variant="primary" size="lg" loading={busy} onclick={handleBuy} class="w-full">
      {busy ? 'Memproses pesanan…' : 'Beli paket sekarang'}
    </Button>
  </div>

  {#if errorMessage}
    <div
      role="alert"
      class="rounded-2xl border border-destructive/30 bg-destructive/5 p-4 text-sm leading-relaxed text-destructive"
    >
      <p class="break-words font-medium">{errorMessage}</p>
      {#if errorCode === 'SUDAH_PUNYA_PAKET'}
        <a
          href="/tryout"
          class="mt-2 inline-flex min-h-11 items-center font-semibold underline underline-offset-4 transition-colors duration-200 hover:text-destructive/80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          Lihat tryout saya
        </a>
      {/if}
    </div>
  {/if}

  <p class="text-xs leading-relaxed text-muted-foreground">
    Kamu akan diarahkan ke halaman pembayaran setelah pesanan berhasil dibuat. Transaksi hanya
    tersedia untuk pengguna yang sudah masuk.
  </p>
</div>
