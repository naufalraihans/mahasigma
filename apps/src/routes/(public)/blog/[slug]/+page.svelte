<script lang="ts">
  import { ArrowLeft, CalendarDays, UserRound } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import { absoluteUrl, blogPostPath } from '#lib/public/catalog-helpers.ts';
  import { isUsableImageUrl } from '#lib/public/package-display.ts';
  import { formatDate } from '#lib/shared/format/date.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const post = $derived(data.post);
  const canonical = $derived(absoluteUrl(blogPostPath(post.slug)));
  const title = $derived(`${post.title}: Blog Mahasigma`);
  const author = $derived(post.author_name?.trim() || 'Tim Mahasigma');
  const dateText = $derived(formatDate(post.published_at));
  const hasPublishedAt = $derived(Boolean(post.published_at));
  const breadcrumbs = $derived([
    { label: 'Blog', href: '/blog' },
    { label: post.title }
  ]);

  let coverFailed = $state(false);
  const hasCover = $derived(
    Boolean(post.cover_image_url) && isUsableImageUrl(post.cover_image_url) && !coverFailed
  );

  $effect(() => {
    post.cover_image_url;
    coverFailed = false;
  });
</script>

<SeoHead
  {title}
  description={data.excerpt}
  {canonical}
  type="article"
/>

<div class="bg-background">
  <section class="relative overflow-hidden pb-10 pt-24 lg:pb-14 lg:pt-32">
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
        title={post.title}
        description={post.excerpt?.trim() || undefined}
        {breadcrumbs}
      />

      <div class="mt-6 flex flex-wrap items-center gap-x-5 gap-y-2 text-sm text-muted-foreground">
        <span
          class="inline-flex min-h-7 items-center rounded-full bg-surface px-3 py-1 text-label text-foreground"
        >
          Artikel
        </span>
        <span class="inline-flex items-center gap-2">
          <UserRound size={16} class="shrink-0 text-secondary-strong" aria-hidden="true" />
          <span>{author}</span>
        </span>
        {#if hasPublishedAt}
          <span class="inline-flex items-center gap-2">
            <CalendarDays size={16} class="shrink-0 text-secondary-strong" aria-hidden="true" />
            <time datetime={post.published_at ?? undefined}>{dateText}</time>
          </span>
        {:else}
          <span>{dateText}</span>
        {/if}
      </div>
    </div>
  </section>

  <section class="surface-band py-12 lg:py-16" aria-label={`Isi artikel ${post.title}`}>
    <div class="container-custom">
      <div class="mx-auto min-w-0 max-w-3xl">
        {#if hasCover && post.cover_image_url}
          <figure
            class="mb-8 overflow-hidden rounded-card border border-border/70 bg-card shadow-card"
            data-reveal
            {@attach reveal()}
          >
            <img
              src={post.cover_image_url}
              alt={`Gambar sampul artikel ${post.title}`}
              width="1200"
              height="675"
              loading="eager"
              decoding="async"
              class="aspect-[16/9] w-full object-cover"
              onerror={() => {
                coverFailed = true;
              }}
            />
          </figure>
        {/if}

        <article
          class="rounded-card border border-border/70 bg-card p-6 shadow-[0_10px_40px_rgba(18,93,114,0.08)] sm:p-8 lg:p-10"
          aria-label={`Isi artikel ${post.title}`}
        >
          {#if post.content?.trim()}
            <!-- Konten HTML berasal dari API dan sudah melalui allowlist backend. -->
            <div class="lesson-prose mx-auto max-w-[68ch]">{@html post.content}</div>
          {:else}
            <p class="text-center leading-relaxed text-muted-foreground">
              Konten artikel ini belum tersedia.
            </p>
          {/if}
        </article>

        <div class="mt-6">
          <a
            href="/blog"
            class="inline-flex min-h-11 items-center gap-2 rounded-full px-4 py-2 text-sm font-semibold text-primary underline-offset-4 transition-colors duration-200 hover:bg-card hover:text-primary-hover hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <ArrowLeft size={16} aria-hidden="true" />
            Kembali ke daftar artikel
          </a>
        </div>
      </div>
    </div>
  </section>
</div>
