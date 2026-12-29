<script lang="ts">
  import { PackageCheck } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import PackageCard from '#lib/public/components/PackageCard.svelte';
  import { packagePath } from '#lib/public/catalog-helpers.ts';
  import { buildListHref, DEFAULT_PER_PAGE } from '#lib/shared/pagination.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const META = {
    title: 'Paket Tryout: Katalog Paket Belajar SNBT-UTBK | Mahasigma',
    description:
      'Bandingkan paket tryout dan paket belajar Mahasigma: lihat harga, masa akses, dan jumlah tryout sebelum memilih paket yang sesuai.',
    canonical: 'https://mahasigma.cloud/shop'
  } as const;

  const breadcrumbs = [{ label: 'Paket Tryout' }];
  const resetHref = $derived(
    buildListHref('/shop', { perPage: data.perPage, defaultPerPage: DEFAULT_PER_PAGE })
  );

  function hrefForPage(page: number): string {
    return buildListHref('/shop', {
      page,
      perPage: data.perPage,
      defaultPerPage: DEFAULT_PER_PAGE
    });
  }

  const isOutOfRange = $derived(data.meta.page > 1 && data.packages.length === 0);
</script>

<SeoHead title={META.title} description={META.description} canonical={META.canonical} />

<div class="bg-background">
  <section class="relative overflow-hidden pb-14 pt-24 lg:pb-20 lg:pt-32">
    <div class="grain-texture pointer-events-none absolute inset-0 opacity-40" aria-hidden="true"></div>
    <div
      class="pointer-events-none absolute -right-24 top-16 h-72 w-72 rounded-full bg-secondary/10 blur-3xl"
      aria-hidden="true"
    ></div>
    <div
      class="pointer-events-none absolute bottom-0 left-1/4 h-56 w-56 rounded-full bg-accent/25 blur-3xl"
      aria-hidden="true"
    ></div>
    <div class="container-custom relative" data-reveal {@attach reveal()}>
      <PageHeader
        title="Paket tryout"
        titleAccent="pilihan."
        description="Pilih paket belajar yang sesuai dengan tujuan dan ritme belajarmu. Setiap paket memberi akses ke materi dan tryout yang bisa dikerjakan kapan saja."
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-label="Katalog paket tryout">
    <div class="container-custom">
      {#if data.packages.length > 0}
        <div class="mb-8 flex flex-wrap items-end justify-between gap-4" data-reveal {@attach reveal()}>
          <div>
            <span class="mb-4 flex w-fit items-center gap-2" aria-hidden="true">
              <span class="h-1 w-10 rounded-full bg-accent"></span>
              <span class="h-1 w-3 rounded-full bg-secondary"></span>
            </span>
            <h2 class="text-3xl font-normal tracking-tight text-foreground sm:text-4xl">
              Katalog <span class="accent-highlight font-light italic">paket.</span>
            </h2>
          </div>
          <p
            class="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
          >
            <PackageCheck size={16} class="text-secondary-strong" aria-hidden="true" />
            {data.meta.total} paket tersedia
          </p>
        </div>

        <div
          class={`grid gap-6 lg:gap-8 ${
            data.packages.length === 1
              ? 'mx-auto w-full max-w-md'
              : data.packages.length === 2
                ? 'mx-auto w-full max-w-4xl md:grid-cols-2'
                : 'md:grid-cols-2 lg:grid-cols-3'
          }`}
        >
          {#each data.packages as item, index (item.id)}
            <div
              class="min-w-0"
              data-reveal
              style={`--reveal-delay: ${Math.min(index, 5) * 0.06}s`}
              {@attach reveal()}
            >
              <PackageCard
                package={item}
                href={packagePath(item.slug)}
                headingLevel={3}
                {index}
              />
            </div>
          {/each}
        </div>

        <Pagination
          page={data.meta.page}
          pageCount={data.meta.total_pages}
          hrefFor={hrefForPage}
          label="Paginasi katalog paket"
        />
      {:else}
        <div data-reveal {@attach reveal()}>
          <EmptyState
            title={isOutOfRange ? 'Halaman tidak ditemukan' : 'Belum ada paket tersedia'}
            description={isOutOfRange
              ? 'Halaman ini tidak memiliki paket. Kembali ke halaman pertama untuk melihat katalog paket yang tersedia.'
              : 'Paket belajar belum bisa ditampilkan saat ini. Kamu tetap bisa menjelajahi materi belajar yang sudah tersedia di Mahasigma.'}
          >
            {#snippet action()}
              <a
                href={isOutOfRange ? resetHref : '/lessons'}
                class="inline-flex min-h-11 items-center justify-center rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              >
                {isOutOfRange ? 'Ke halaman pertama' : 'Lihat materi belajar'}
              </a>
            {/snippet}
          </EmptyState>
        </div>
      {/if}
    </div>
  </section>
</div>
