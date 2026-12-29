<script lang="ts">
  import { ArrowUpRight, ListChecks } from 'lucide-svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import AttemptHistoryTable from '#lib/user/components/AttemptHistoryTable.svelte';
  import TryoutCard from '#lib/user/components/TryoutCard.svelte';
  import { tryoutListHref } from '#lib/user/tryout.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const tryouts = $derived(data.tryouts ?? []);
  const attempts = $derived(data.attempts ?? []);
  const meta = $derived(data.meta);
  const isHistory = $derived(data.tab === 'riwayat');

  function historyHrefForPage(target: number): string {
    return tryoutListHref({ tab: 'riwayat', page: target, perPage: data.perPage });
  }

  const TAB_BASE =
    'inline-flex min-h-11 items-center justify-center rounded-full px-5 py-2.5 text-sm transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
  const TAB_ACTIVE = `${TAB_BASE} bg-primary font-bold text-primary-foreground shadow-sm`;
  const TAB_INACTIVE = `${TAB_BASE} font-medium text-muted-foreground hover:bg-surface hover:text-foreground`;
  const LINK_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-5 py-2.5 text-sm font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
  const OUTLINE_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-input bg-card px-5 py-2.5 text-sm font-medium text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
</script>

<SeoHead
  title="Tryout | Mahasigma"
  description="Daftar tryout yang bisa kamu kerjakan dan riwayat attempt tryout akun Mahasigma kamu."
/>

<PageHeader
  title="Tryout"
  titleAccent="siap kamu taklukkan."
  description="Pilih tryout yang bisa dikerjakan, lanjutkan attempt yang sedang berjalan, dan lihat riwayat skormu."
/>

<div class="mt-8 flex flex-wrap items-center justify-between gap-4">
  <nav aria-label="Bagian tryout" class="inline-flex rounded-full border border-border bg-card p-1">
    <a
      href={tryoutListHref({ tab: 'tersedia' })}
      aria-current={!isHistory ? 'page' : undefined}
      class={!isHistory ? TAB_ACTIVE : TAB_INACTIVE}
    >
      Tersedia
    </a>
    <a
      href={tryoutListHref({ tab: 'riwayat' })}
      aria-current={isHistory ? 'page' : undefined}
      class={isHistory ? TAB_ACTIVE : TAB_INACTIVE}
    >
      Riwayat
    </a>
  </nav>

  {#if !isHistory && tryouts.length > 0}
    <p
      class="inline-flex items-center gap-2 rounded-full border border-border bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
    >
      <ListChecks size={16} class="text-secondary-strong" aria-hidden="true" />
      {tryouts.length} tryout
    </p>
  {:else if isHistory && attempts.length > 0}
    <p
      class="inline-flex items-center gap-2 rounded-full border border-border bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
    >
      <ListChecks size={16} class="text-secondary-strong" aria-hidden="true" />
      {meta.total} attempt
    </p>
  {/if}
</div>

<section class="mt-6" aria-label={isHistory ? 'Riwayat attempt' : 'Tryout tersedia'}>
  {#if !isHistory}
    {#if tryouts.length > 0}
      <ul class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {#each tryouts as tryout (tryout.id)}
          <li class="h-full">
            <TryoutCard {tryout} />
          </li>
        {/each}
      </ul>
    {:else}
      {#snippet noTryoutAction()}
        <a href="/shop" class={LINK_BUTTON}>
          Lihat paket tryout
          <ArrowUpRight size={16} aria-hidden="true" />
        </a>
      {/snippet}
      <EmptyState
        title="Belum ada tryout tersedia"
        description="Belum ada tryout yang dipublikasikan untuk dikerjakan saat ini. Sambil menunggu, kamu bisa melihat paket tryout yang tersedia di katalog."
        action={noTryoutAction}
      />
    {/if}
  {:else if attempts.length > 0}
    <AttemptHistoryTable {attempts} resultLinks />
    <Pagination
      page={meta.page}
      pageCount={meta.total_pages}
      hrefFor={historyHrefForPage}
      label="Paginasi riwayat tryout"
    />
  {:else if data.page > 1}
    {#snippet historyPageEmptyAction()}
      <a href={historyHrefForPage(1)} class={LINK_BUTTON}>Kembali ke halaman pertama</a>
    {/snippet}
    <EmptyState
      title="Halaman tidak ditemukan"
      description="Halaman ini tidak memiliki data riwayat attempt. Kembali ke halaman pertama untuk melihat riwayat pengerjaanmu."
      action={historyPageEmptyAction}
    />
  {:else}
    {#snippet historyEmptyAction()}
      <a href={tryoutListHref({ tab: 'tersedia' })} class={LINK_BUTTON}>
        Lihat tryout tersedia
        <ArrowUpRight size={16} aria-hidden="true" />
      </a>
    {/snippet}
    <EmptyState
      title="Belum ada riwayat attempt"
      description="Tryout yang sudah kamu mulai atau selesaikan akan muncul di sini beserta status dan skornya. Mulai dari tryout yang tersedia untuk membuat riwayat pertamamu."
      action={historyEmptyAction}
    />
  {/if}
</section>

{#if !isHistory}
  <div class="mt-8 rounded-2xl border border-border bg-card p-5 sm:flex sm:items-center sm:justify-between sm:gap-4">
    <div class="min-w-0">
      <p class="font-semibold text-foreground">Butuh lebih banyak tryout?</p>
      <p class="mt-1 text-sm leading-relaxed text-muted-foreground">
        Tryout berbayar memerlukan paket aktif. Lihat katalog paket untuk membuka aksesnya.
      </p>
    </div>
    <a href="/shop" class={`mt-4 shrink-0 sm:mt-0 ${OUTLINE_BUTTON}`}>
      Lihat paket tryout
      <ArrowUpRight size={16} aria-hidden="true" />
    </a>
  </div>
{/if}
