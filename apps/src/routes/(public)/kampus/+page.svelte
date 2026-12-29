<script lang="ts">
  import { MapPin } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import UniversityCard from '#lib/public/components/UniversityCard.svelte';
  import UniversityFilter from '#lib/public/components/UniversityFilter.svelte';
  import { universityPath } from '#lib/public/catalog-helpers.ts';
  import { buildListHref, DEFAULT_PER_PAGE } from '#lib/shared/pagination.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const META = {
    title: 'Kampus: Cari Universitas dan Program Studi | Mahasigma',
    description:
      'Jelajahi profil kampus, lokasi, dan program studi yang tersedia di Mahasigma untuk membantu menentukan tujuan kuliahmu.',
    canonical: 'https://mahasigma.cloud/kampus'
  } as const;

  const breadcrumbs = [{ label: 'Kampus' }];
  const hasFilters = $derived(Boolean(data.q || data.province));
  const resetHref = $derived(
    buildListHref('/kampus', { perPage: data.perPage, defaultPerPage: DEFAULT_PER_PAGE })
  );

  function hrefForPage(page: number): string {
    return buildListHref('/kampus', {
      filters: { q: data.q || undefined, province: data.province || undefined },
      page,
      perPage: data.perPage,
      defaultPerPage: DEFAULT_PER_PAGE
    });
  }

  const emptyTitle = $derived(
    hasFilters
      ? 'Kampus tidak ditemukan'
      : data.meta.page > 1
        ? 'Halaman tidak ditemukan'
        : 'Belum ada data kampus'
  );
  const emptyDescription = $derived(
    hasFilters
      ? 'Tidak ada kampus yang cocok dengan filter yang kamu pilih. Coba kata kunci atau provinsi lain, atau reset filter untuk melihat semua kampus.'
      : data.meta.page > 1
        ? 'Halaman ini tidak memiliki data kampus. Kembali ke halaman pertama untuk melihat daftar kampus yang tersedia.'
        : 'Data kampus belum tersedia saat ini. Silakan kembali lagi nanti atau mulai dari beranda.'
  );
  const emptyActionHref = $derived(hasFilters || data.meta.page > 1 ? resetHref : '/');
  const emptyActionLabel = $derived(
    hasFilters ? 'Reset filter' : data.meta.page > 1 ? 'Ke halaman pertama' : 'Kembali ke beranda'
  );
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
        title="Cari kampus"
        titleAccent="impianmu."
        description="Temukan profil universitas, program studi, dan lokasi kampus untuk membantu menentukan langkah berikutnya."
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-label="Daftar kampus">
    <div class="container-custom">
      <div
        class="mb-8 rounded-card border border-border/70 bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.08)] sm:p-6"
        data-reveal
        {@attach reveal()}
      >
        <UniversityFilter
          q={data.q}
          province={data.province}
          perPage={data.perPage}
          defaultPerPage={DEFAULT_PER_PAGE}
          {resetHref}
        />
      </div>

      {#if data.universities.length > 0}
        <div class="mb-8 flex flex-wrap items-end justify-between gap-4" data-reveal {@attach reveal()}>
          <div>
            <span class="mb-4 flex w-fit items-center gap-1" aria-hidden="true">
              <span class="h-1 w-10 rounded-full bg-accent"></span>
              <span class="h-1 w-3 rounded-full bg-secondary"></span>
            </span>
            <h2 class="text-3xl font-normal tracking-tight text-foreground sm:text-4xl">
              Daftar <span class="accent-highlight font-light italic">kampus.</span>
            </h2>
          </div>
          <p
            class="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
          >
            <MapPin size={16} class="text-secondary-strong" aria-hidden="true" />
            {data.meta.total} kampus ditemukan
          </p>
        </div>

        <div
          class={`grid gap-6 lg:gap-8 ${
            data.universities.length === 1
              ? 'mx-auto w-full max-w-xl'
              : data.universities.length === 2
                ? 'mx-auto w-full max-w-4xl md:grid-cols-2'
                : 'md:grid-cols-2 lg:grid-cols-3'
          }`}
        >
          {#each data.universities as university, index (university.id)}
            <div
              class="min-w-0"
              data-reveal
              style={`--reveal-delay: ${Math.min(index, 5) * 0.06}s`}
              {@attach reveal()}
            >
              <UniversityCard
                {university}
                href={universityPath(university.slug)}
                headingLevel={3}
              />
            </div>
          {/each}
        </div>

        <Pagination
          page={data.meta.page}
          pageCount={data.meta.total_pages}
          hrefFor={hrefForPage}
          label="Paginasi daftar kampus"
        />
      {:else}
        <div data-reveal {@attach reveal()}>
          <EmptyState title={emptyTitle} description={emptyDescription}>
            {#snippet action()}
              <a
                href={emptyActionHref}
                class="inline-flex min-h-11 items-center justify-center rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              >
                {emptyActionLabel}
              </a>
            {/snippet}
          </EmptyState>
        </div>
      {/if}
    </div>
  </section>
</div>
