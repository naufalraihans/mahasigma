<script lang="ts">
  import { ArrowUpRight, CalendarDays } from 'lucide-svelte';
  import type { BlogPostSummary } from '#lib/api/types.ts';
  import { resolveBlogCover, truncateText } from '#lib/public/catalog-helpers.ts';
  import { isUsableImageUrl } from '#lib/public/package-display.ts';
  import { PLACEHOLDER_IMAGE } from '#lib/public/landing-content.ts';
  import { formatDate } from '#lib/shared/format/date.ts';

  interface Props {
    article: BlogPostSummary;
    href: string;
    headingLevel?: 2 | 3;
  }

  let { article, href, headingLevel = 2 }: Props = $props();

  const hasUploadedCover = $derived(isUsableImageUrl(article.cover_image_url));
  const baseCover = $derived(resolveBlogCover(article.cover_image_url));
  let failed = $state(false);
  const imageSrc = $derived(failed ? PLACEHOLDER_IMAGE : baseCover);
  const imageAlt = $derived(
    failed || !hasUploadedCover
      ? `Ilustrasi artikel ${article.title}`
      : `Gambar sampul artikel ${article.title}`
  );

  const excerpt = $derived(
    truncateText(article.excerpt, 180, 'Baca artikel ini untuk melihat pembahasan lengkapnya.')
  );
  const hasPublishedAt = $derived(Boolean(article.published_at));
  const dateText = $derived(formatDate(article.published_at));

  const headingTag = $derived(`h${headingLevel}`);
  const headingClass = $derived(
    headingLevel === 3
      ? 'text-lg font-bold leading-snug tracking-tight text-foreground sm:text-xl'
      : 'text-xl font-bold leading-snug tracking-tight text-foreground sm:text-2xl'
  );

  $effect(() => {
    article.cover_image_url;
    failed = false;
  });
</script>

<article
  class="group relative flex h-full flex-col overflow-hidden rounded-card border border-border/70 bg-card shadow-[0_10px_40px_rgba(18,93,114,0.08)] transition-[transform,box-shadow,border-color] duration-300 ease-main hover:-translate-y-1 hover:border-primary/25 hover:shadow-card"
>
  <div class="relative aspect-[16/9] overflow-hidden bg-surface">
    <img
      src={imageSrc}
      alt={imageAlt}
      width="800"
      height="450"
      loading="lazy"
      decoding="async"
      class="h-full w-full object-cover transition-transform duration-300 ease-out group-hover:scale-[1.02]"
      onerror={() => {
        failed = true;
      }}
    />
  </div>

  <div class="flex flex-1 flex-col p-6 sm:p-7">
    <div class="mb-3 flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-muted-foreground">
      <span class="inline-flex min-h-7 items-center rounded-full bg-surface px-3 py-1 text-label text-foreground">
        Artikel
      </span>
      {#if hasPublishedAt}
        <span class="inline-flex items-center gap-1.5">
          <CalendarDays size={15} class="shrink-0 text-secondary-strong" aria-hidden="true" />
          <time datetime={article.published_at ?? undefined}>{dateText}</time>
        </span>
      {:else}
        <span>{dateText}</span>
      {/if}
    </div>

    <svelte:element this={headingTag} class={headingClass}>
      <a
        {href}
        class="break-words rounded-sm transition-colors duration-200 after:absolute after:inset-0 after:content-[''] group-hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
      >
        {article.title}
      </a>
    </svelte:element>

    <p class="mt-3 flex-1 break-words text-[0.975rem] leading-relaxed text-muted-foreground">
      {excerpt}
    </p>

    <span class="mt-6 inline-flex items-center gap-1.5 text-sm font-semibold text-primary" aria-hidden="true">
      Baca artikel
      <ArrowUpRight
        size={15}
        class="transition-transform duration-300 group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
      />
    </span>
  </div>
</article>
