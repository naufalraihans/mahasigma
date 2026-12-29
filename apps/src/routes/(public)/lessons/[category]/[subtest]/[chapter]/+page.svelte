<script lang="ts">
  import { ArrowLeft, ArrowRight } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import LessonNav from '#lib/public/components/LessonNav.svelte';
  import {
    lessonCategoryPath,
    lessonChapterPath,
    lessonSubtestPath
  } from '#lib/public/lesson-helpers.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const categorySlug = $derived(data.chapter.category.slug);
  const subtestSlug = $derived(data.chapter.subtest.slug);

  const listPath = $derived(lessonSubtestPath(categorySlug, subtestSlug));
  const chapterPath = $derived(lessonChapterPath(categorySlug, subtestSlug, data.chapter.slug));
  const canonical = $derived(`https://mahasigma.cloud${chapterPath}`);
  const title = $derived(
    `${data.chapter.title}: ${data.chapter.subtest.name} | Mahasigma`
  );

  const breadcrumbs = $derived([
    { label: 'Materi', href: '/lessons' },
    { label: data.chapter.category.name, href: lessonCategoryPath(categorySlug) },
    { label: data.chapter.subtest.name, href: listPath },
    { label: data.chapter.title }
  ]);

  const navItems = $derived(
    data.chapters.map((item) => ({
      id: item.id,
      title: item.title,
      href: lessonChapterPath(categorySlug, subtestSlug, item.slug)
    }))
  );

  const previousHref = $derived(
    data.previous ? lessonChapterPath(categorySlug, subtestSlug, data.previous.slug) : null
  );
  const nextHref = $derived(
    data.next ? lessonChapterPath(categorySlug, subtestSlug, data.next.slug) : null
  );
</script>

<SeoHead {title} description={data.excerpt} {canonical} />

<div class="bg-background pb-20 pt-24 lg:pb-28 lg:pt-32">
  <div class="container-custom">
    <div data-reveal {@attach reveal()}>
      <PageHeader
        title={data.chapter.title}
        description={`${data.chapter.subtest.name} · ${data.chapter.category.name}`}
        {breadcrumbs}
      />
    </div>

    <div
      class="mt-10 grid gap-8 lg:mt-12 lg:grid-cols-[minmax(0,17rem)_minmax(0,1fr)] lg:gap-10"
    >
      <aside class="order-2 min-w-0 lg:order-1">
        <LessonNav lessons={navItems} currentId={data.chapter.id} />
      </aside>

      <div class="order-1 min-w-0 lg:order-2">
        <article
          class="rounded-card border border-border/70 bg-card p-6 shadow-[0_10px_40px_rgba(18,93,114,0.08)] sm:p-8 lg:p-10"
          aria-label={`Isi materi ${data.chapter.title}`}
        >
          {#if data.chapter.content.trim()}
            <!-- Konten HTML berasal dari API dan sudah melalui allowlist backend. -->
            <div class="lesson-prose">{@html data.chapter.content}</div>
          {:else}
            <p class="leading-relaxed text-muted-foreground">
              Konten untuk bab ini belum tersedia. Silakan kembali ke daftar bab untuk memilih
              materi lain.
            </p>
          {/if}
        </article>

        <div class="mt-6">
          <a
            href={listPath}
            class="inline-flex min-h-11 items-center gap-2 rounded-full px-4 py-2 text-sm font-semibold text-primary underline-offset-4 transition-colors duration-200 hover:bg-surface hover:text-primary-hover hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <ArrowLeft size={16} aria-hidden="true" />
            Kembali ke daftar bab
          </a>
        </div>

        {#if data.previous || data.next}
          <nav
            aria-label="Navigasi bab sebelumnya dan berikutnya"
            class="mt-4 grid gap-4 sm:grid-cols-2"
          >
            {#if data.previous && previousHref}
              <a
                href={previousHref}
                class="group flex min-h-16 flex-col justify-center rounded-2xl border border-border/70 bg-card p-4 shadow-[0_6px_24px_rgba(18,93,114,0.06)] transition-[background-color,border-color,transform] duration-200 ease-main hover:-translate-y-0.5 hover:border-primary/25 hover:bg-surface/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:p-5"
              >
                <span
                  class="inline-flex items-center gap-1.5 text-xs font-medium uppercase tracking-[0.12em] text-muted-foreground"
                >
                  <ArrowLeft size={14} aria-hidden="true" />
                  Bab sebelumnya
                </span>
                <span
                  class="mt-1.5 break-words font-semibold leading-snug text-foreground transition-colors duration-200 group-hover:text-primary-hover"
                >
                  {data.previous.title}
                </span>
              </a>
            {/if}

            {#if data.next && nextHref}
              <a
                href={nextHref}
                class="group flex min-h-16 flex-col justify-center rounded-2xl border border-border/70 bg-card p-4 text-left shadow-[0_6px_24px_rgba(18,93,114,0.06)] transition-[background-color,border-color,transform] duration-200 ease-main hover:-translate-y-0.5 hover:border-primary/25 hover:bg-surface/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:col-start-2 sm:p-5 sm:text-right"
              >
                <span
                  class="inline-flex items-center gap-1.5 text-xs font-medium uppercase tracking-[0.12em] text-muted-foreground sm:justify-end"
                >
                  Bab berikutnya
                  <ArrowRight size={14} aria-hidden="true" />
                </span>
                <span
                  class="mt-1.5 break-words font-semibold leading-snug text-foreground transition-colors duration-200 group-hover:text-primary-hover"
                >
                  {data.next.title}
                </span>
              </a>
            {/if}
          </nav>
        {/if}
      </div>
    </div>
  </div>
</div>
