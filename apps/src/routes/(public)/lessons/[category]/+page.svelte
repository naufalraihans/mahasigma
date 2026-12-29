<script lang="ts">
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import LessonCard from '#lib/public/components/LessonCard.svelte';
  import {
    lessonCategoryPath,
    lessonSubtestPath
  } from '#lib/public/lesson-helpers.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const categoryPath = $derived(lessonCategoryPath(data.categorySlug));
  const canonical = $derived(`https://mahasigma.cloud${categoryPath}`);
  const title = $derived(`${data.categoryLabel}: Materi Belajar | Mahasigma`);
  const description = $derived(
    `Pelajari subtes ${data.categoryLabel} di Mahasigma. Pilih subtes untuk melihat daftar bab dan mulai belajar.`
  );
  const breadcrumbs = $derived([
    { label: 'Materi', href: '/lessons' },
    { label: data.categoryLabel }
  ]);
</script>

<SeoHead {title} {description} {canonical} />

<div class="bg-background">
  <section class="relative overflow-hidden pb-14 pt-24 lg:pb-20 lg:pt-32">
    <div class="grain-texture pointer-events-none absolute inset-0 opacity-40" aria-hidden="true"></div>
    <div
      class="pointer-events-none absolute -left-20 top-20 h-64 w-64 rounded-full bg-secondary/10 blur-3xl"
      aria-hidden="true"
    ></div>
    <div
      class="pointer-events-none absolute bottom-0 right-1/4 h-56 w-56 rounded-full bg-accent/25 blur-3xl"
      aria-hidden="true"
    ></div>
    <div class="container-custom relative" data-reveal {@attach reveal()}>
      <PageHeader
        title={data.categoryLabel}
        description={`Pilih subtes ${data.categoryLabel} untuk melihat daftar bab dan mulai belajar.`}
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-label={`Daftar subtes ${data.categoryLabel}`}>
    <div class="container-custom">
      {#if data.subtests.length > 0}
        <div class="mb-8 max-w-2xl" data-reveal {@attach reveal()}>
          <p class="text-label text-muted-foreground">Subtes</p>
          <p class="mt-2 text-lg leading-relaxed text-muted-foreground">
            Pilih subtes yang ingin kamu pelajari. Setiap subtes berisi daftar bab yang bisa
            dibaca langsung di halaman Mahasigma.
          </p>
        </div>

        <div
          class={`grid gap-6 lg:gap-8 ${
            data.subtests.length === 1 ? 'mx-auto max-w-xl' : 'md:grid-cols-2'
          }`}
        >
          {#each data.subtests as subtest, index (subtest.id)}
            <div
              data-reveal
              style={`--reveal-delay: ${Math.min(index, 5) * 0.06}s`}
              {@attach reveal()}
            >
              <LessonCard
                lesson={subtest}
                href={lessonSubtestPath(data.categorySlug, subtest.slug)}
                label="Subtes"
                {index}
              />
            </div>
          {/each}
        </div>
      {:else}
        <EmptyState
          title="Belum ada subtes di kategori ini"
          description={`Subtes untuk kategori ${data.categoryLabel} belum tersedia saat ini. Kamu bisa melihat kategori materi lain yang sudah ada.`}
        >
          {#snippet action()}
            <a
              href="/lessons"
              class="inline-flex min-h-11 items-center justify-center rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              Lihat kategori lain
            </a>
          {/snippet}
        </EmptyState>
      {/if}
    </div>
  </section>
</div>
