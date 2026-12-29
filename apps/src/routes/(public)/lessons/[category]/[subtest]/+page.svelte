<script lang="ts">
  import { ArrowLeft } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import ChapterList from '#lib/public/components/ChapterList.svelte';
  import {
    lessonCategoryPath,
    lessonSubtestPath
  } from '#lib/public/lesson-helpers.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const categoryPath = $derived(lessonCategoryPath(data.categorySlug));
  const subtestPath = $derived(lessonSubtestPath(data.categorySlug, data.subtestSlug));
  const canonical = $derived(`https://mahasigma.cloud${subtestPath}`);
  const title = $derived(`${data.subtestLabel}: ${data.categoryLabel} | Mahasigma`);
  const description = $derived(
    `Daftar bab materi ${data.subtestLabel} pada kategori ${data.categoryLabel} di Mahasigma. Pilih bab untuk mulai membaca.`
  );
  const breadcrumbs = $derived([
    { label: 'Materi', href: '/lessons' },
    { label: data.categoryLabel, href: categoryPath },
    { label: data.subtestLabel }
  ]);
</script>

<SeoHead {title} {description} {canonical} />

<div class="bg-background">
  <section class="relative overflow-hidden pb-14 pt-24 lg:pb-20 lg:pt-32">
    <div class="grain-texture pointer-events-none absolute inset-0 opacity-40" aria-hidden="true"></div>
    <div
      class="pointer-events-none absolute -right-20 top-20 h-64 w-64 rounded-full bg-secondary/10 blur-3xl"
      aria-hidden="true"
    ></div>
    <div
      class="pointer-events-none absolute bottom-0 left-1/4 h-56 w-56 rounded-full bg-accent/25 blur-3xl"
      aria-hidden="true"
    ></div>
    <div class="container-custom relative" data-reveal {@attach reveal()}>
      <PageHeader
        title={data.subtestLabel}
        description={`Pilih bab ${data.subtestLabel} untuk mulai membaca materi. Kamu bisa berpindah bab kapan saja melalui daftar di halaman bab.`}
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-labelledby="chapter-list-heading">
    <div class="container-custom">
      {#if data.chapters.length > 0}
        <div class="mb-8 flex flex-wrap items-end justify-between gap-4" data-reveal {@attach reveal()}>
          <div>
            <span class="mb-4 flex w-fit items-center gap-1" aria-hidden="true">
              <span class="h-1 w-10 rounded-full bg-accent"></span>
              <span class="h-1 w-3 rounded-full bg-secondary"></span>
            </span>
            <h2
              id="chapter-list-heading"
              class="text-3xl font-normal tracking-tight text-foreground sm:text-4xl"
            >
              Daftar <span class="accent-highlight font-light italic">bab.</span>
            </h2>
          </div>
          <p
            class="inline-flex items-center rounded-full border border-border/70 bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
          >
            {data.chapters.length} bab tersedia
          </p>
        </div>

        <div class="max-w-4xl" data-reveal {@attach reveal()}>
          <ChapterList chapters={data.chapters} basePath={subtestPath} />
        </div>

        <div class="mt-8">
          <a
            href={categoryPath}
            class="inline-flex min-h-11 items-center gap-2 rounded-full px-4 py-2 text-sm font-semibold text-primary underline-offset-4 transition-colors duration-200 hover:bg-card hover:text-primary-hover hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <ArrowLeft size={16} aria-hidden="true" />
            Kembali ke {data.categoryLabel}
          </a>
        </div>
      {:else}
        <EmptyState
          title="Belum ada bab di subtes ini"
          description={`Bab untuk subtes ${data.subtestLabel} belum tersedia saat ini. Kamu bisa kembali ke kategori ${data.categoryLabel} untuk melihat subtes lainnya.`}
        >
          {#snippet action()}
            <a
              href={categoryPath}
              class="inline-flex min-h-11 items-center justify-center rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              Kembali ke kategori
            </a>
          {/snippet}
        </EmptyState>
      {/if}
    </div>
  </section>
</div>
