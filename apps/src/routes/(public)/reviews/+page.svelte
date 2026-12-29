<script lang="ts">
  import { Star } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import ReviewCard from '#lib/public/components/ReviewCard.svelte';
  import { reviewPath } from '#lib/public/catalog-helpers.ts';
  import { buildListHref, DEFAULT_PER_PAGE } from '#lib/shared/pagination.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const META = {
    title: 'Testimoni Peserta: Cerita Belajar | Mahasigma',
    description:
      'Baca testimoni dan pengalaman peserta yang belajar dan berlatih bersama Mahasigma untuk mempersiapkan SNBT-UTBK.',
    canonical: 'https://mahasigma.cloud/reviews'
  } as const;

  const breadcrumbs = [{ label: 'Testimoni' }];
  const resetHref = $derived(
    buildListHref('/reviews', { perPage: data.perPage, defaultPerPage: DEFAULT_PER_PAGE })
  );

  function hrefForPage(page: number): string {
    return buildListHref('/reviews', {
      page,
      perPage: data.perPage,
      defaultPerPage: DEFAULT_PER_PAGE
    });
  }

  const isOutOfRange = $derived(data.meta.page > 1 && data.reviews.length === 0);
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
        title="Cerita dari"
        titleAccent="peserta."
        description="Baca pengalaman dan testimoni peserta yang belajar dan berlatih bersama Mahasigma."
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-label="Daftar testimoni peserta">
    <div class="container-custom">
      {#if data.reviews.length > 0}
        <div class="mb-8 flex flex-wrap items-end justify-between gap-4" data-reveal {@attach reveal()}>
          <div>
            <span class="mb-4 flex w-fit items-center gap-1" aria-hidden="true">
              <span class="h-1 w-10 rounded-full bg-accent"></span>
              <span class="h-1 w-3 rounded-full bg-secondary"></span>
            </span>
            <h2 class="text-3xl font-normal tracking-tight text-foreground sm:text-4xl">
              Testimoni <span class="accent-highlight font-light italic">peserta.</span>
            </h2>
          </div>
          <p
            class="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
          >
            <Star size={16} class="fill-accent text-primary" aria-hidden="true" />
            {data.meta.total} testimoni
          </p>
        </div>

        <div
          class={`grid gap-6 lg:gap-8 ${
            data.reviews.length === 1
              ? 'mx-auto w-full max-w-xl'
              : data.reviews.length === 2
                ? 'mx-auto w-full max-w-4xl md:grid-cols-2'
                : 'md:grid-cols-2 lg:grid-cols-3'
          }`}
        >
          {#each data.reviews as review, index (review.id)}
            <div
              class="min-w-0"
              data-reveal
              style={`--reveal-delay: ${Math.min(index, 5) * 0.06}s`}
              {@attach reveal()}
            >
              <ReviewCard review={review} href={reviewPath(review.id)} headingLevel={3} />
            </div>
          {/each}
        </div>

        <Pagination
          page={data.meta.page}
          pageCount={data.meta.total_pages}
          hrefFor={hrefForPage}
          label="Paginasi daftar testimoni"
        />
      {:else}
        <div data-reveal {@attach reveal()}>
          <EmptyState
            title={isOutOfRange ? 'Halaman tidak ditemukan' : 'Belum ada testimoni'}
            description={isOutOfRange
              ? 'Halaman ini tidak memiliki testimoni. Kembali ke halaman pertama untuk melihat testimoni yang tersedia.'
              : 'Testimoni peserta belum tersedia saat ini. Silakan kembali lagi nanti atau mulai jelajahi materi belajar Mahasigma.'}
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
