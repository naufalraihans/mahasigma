<script lang="ts">
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import LessonCard from '#lib/public/components/LessonCard.svelte';
  import { lessonCategoryPath } from '#lib/public/lesson-helpers.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const META = {
    title: 'Materi Belajar: Persiapan SNBT-UTBK | Mahasigma',
    description:
      'Jelajahi kategori materi belajar Mahasigma untuk persiapan SNBT-UTBK. Pilih kategori, subtes, lalu bab yang ingin kamu pelajari.',
    canonical: 'https://mahasigma.cloud/lessons'
  } as const;

  const breadcrumbs = [{ label: 'Materi' }];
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
        title="Materi belajar"
        titleAccent="terarah."
        description="Pilih kategori materi untuk mulai belajar. Setiap kategori berisi subtes dan bab yang disusun bertahap, mengikuti urutan dari layanan Mahasigma."
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-label="Daftar kategori materi">
    <div class="container-custom">
      {#if data.categories.length > 0}
        <div class="mb-8 max-w-2xl" data-reveal {@attach reveal()}>
          <p class="text-label text-muted-foreground">Kategori materi</p>
          <p class="mt-2 text-lg leading-relaxed text-muted-foreground">
            Pilih kategori untuk melihat subtes dan bab yang tersedia di dalamnya.
          </p>
        </div>

        <div
          class={`grid gap-6 lg:gap-8 ${
            data.categories.length === 1 ? 'mx-auto max-w-xl' : 'md:grid-cols-2'
          }`}
        >
          {#each data.categories as category, index (category.id)}
            <div
              data-reveal
              style={`--reveal-delay: ${Math.min(index, 5) * 0.06}s`}
              {@attach reveal()}
            >
              <LessonCard
                lesson={category}
                href={lessonCategoryPath(category.slug)}
                label="Kategori"
                {index}
              />
            </div>
          {/each}
        </div>
      {:else}
        <EmptyState
          title="Belum ada kategori materi"
          description="Kategori materi belum tersedia saat ini. Silakan kembali lagi nanti atau mulai dari beranda."
        >
          {#snippet action()}
            <a
              href="/"
              class="inline-flex min-h-11 items-center justify-center rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              Kembali ke beranda
            </a>
          {/snippet}
        </EmptyState>
      {/if}
    </div>
  </section>
</div>
