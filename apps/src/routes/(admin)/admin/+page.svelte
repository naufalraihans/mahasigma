<script lang="ts">
  import { goto } from '$app/navigation';
  import { Activity, ArrowRight, BadgeDollarSign, CircleDollarSign, ClipboardList, RefreshCw, Users } from 'lucide-svelte';
  import { formatRupiah } from '#lib/shared/format/currency.ts';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  const cards = $derived(data.dashboard ? [
    { label: 'Total pengguna', value: data.dashboard.users_total, icon: Users, href: '/admin/users', note: 'Seluruh akun terdaftar' },
    { label: 'Tryout tersedia', value: data.dashboard.tryouts_total, icon: ClipboardList, href: null, note: 'Total yang tercatat di sistem' },
    { label: 'Total soal', value: data.dashboard.questions_total, icon: Activity, href: null, note: 'Seluruh soal tersimpan' },
    { label: 'Pesanan dibayar', value: data.dashboard.orders_paid_total, icon: BadgeDollarSign, href: '/admin/orders?status=paid', note: 'Order berstatus dibayar' },
    { label: 'Pendapatan', value: data.dashboard.revenue_total === 0 ? 'Rp0' : formatRupiah(data.dashboard.revenue_total), icon: CircleDollarSign, href: '/admin/orders?status=paid', note: 'Akumulasi order dibayar' },
    { label: 'Menunggu pembayaran', value: data.dashboard.pending_orders, icon: RefreshCw, href: '/admin/orders?status=pending', note: 'Order yang belum dibayar' }
  ] : []);

  function retry(): void {
    void goto('/admin', { invalidateAll: true, replaceState: true });
  }
</script>

<svelte:head>
  <title>Ringkasan admin | Mahasigma</title>
  <meta name="description" content="Ringkasan operasional admin Mahasigma." />
</svelte:head>

<div class="space-y-7 sm:space-y-9">
  <header class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
    <div>
      <p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Ruang admin</p>
      <h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Ringkasan</h1>
      <p class="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground sm:text-base">
        Angka operasional langsung dari sistem Mahasigma.
      </p>
    </div>
  </header>

  {#if data.errorMessage}
    <section class="rounded-3xl border border-border bg-card p-5 sm:p-7" aria-labelledby="dashboard-error-title">
      <ErrorBanner title="Ringkasan belum dapat dimuat" message={data.errorMessage} />
      <button type="button" onclick={retry} class="mt-5 inline-flex min-h-11 items-center gap-2 rounded-xl bg-primary px-4 text-sm font-semibold text-primary-foreground hover:bg-primary-hover">
        Coba lagi <RefreshCw size={16} aria-hidden="true" />
      </button>
    </section>
  {:else if data.dashboard}
    <section aria-label="Statistik operasional" class="grid grid-cols-1 gap-4 sm:grid-cols-2 2xl:grid-cols-3">
      {#each cards as card (card.label)}
        {@const Icon = card.icon}
        <article class="min-w-0 rounded-3xl border border-border bg-card p-5 shadow-[0_8px_32px_rgba(18,93,114,0.045)] sm:p-6">
          <div class="flex items-start justify-between gap-4">
            <div class="min-w-0">
              <p class="text-sm font-semibold text-muted-foreground">{card.label}</p>
              <p class="mt-4 break-words text-3xl font-bold tracking-tight sm:text-4xl">{card.value}</p>
            </div>
            <span class="grid size-11 shrink-0 place-items-center rounded-2xl bg-surface text-primary">
              <Icon size={20} aria-hidden="true" />
            </span>
          </div>
          <div class="mt-5 flex flex-wrap items-center justify-between gap-2 border-t border-border pt-4">
            <p class="text-xs text-muted-foreground">{card.note}</p>
            {#if card.href}
              <a href={card.href} class="inline-flex items-center gap-1 text-xs font-bold text-secondary-strong hover:underline">
                Lihat data <ArrowRight size={13} aria-hidden="true" />
              </a>
            {/if}
          </div>
        </article>
      {/each}
    </section>
    <p class="text-xs text-muted-foreground">Nilai 0 menunjukkan belum ada data pada kategori tersebut; tidak ada data contoh yang ditampilkan.</p>
  {/if}
</div>
