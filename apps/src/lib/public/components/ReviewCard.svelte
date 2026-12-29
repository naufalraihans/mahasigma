<script lang="ts">
  import { ArrowUpRight, Quote } from 'lucide-svelte';
  import type { Review } from '#lib/api/types.ts';
  import { formatDate } from '#lib/shared/format/date.ts';
  import RatingStars from './RatingStars.svelte';

  interface Props {
    review: Review;
    /** Bila diisi, kartu menampilkan tautan ke halaman detail testimoni. */
    href?: string;
    /** Tampilan lebih besar untuk halaman detail. */
    featured?: boolean;
    headingLevel?: 2 | 3;
  }

  let { review, href, featured = false, headingLevel = 2 }: Props = $props();

  const author = $derived(review.author_name?.trim() || 'Peserta Mahasigma');
  const school = $derived(review.author_school?.trim() || 'Peserta Mahasigma');
  const dateText = $derived(formatDate(review.created_at));
  const hasCreatedAt = $derived(Boolean(review.created_at));
  const headingTag = $derived(`h${headingLevel}`);
</script>

<figure
  class={`flex h-full flex-col rounded-card border border-border/70 bg-card shadow-[0_10px_40px_rgba(18,93,114,0.08)] ${
    featured ? 'p-7 sm:p-10' : 'p-6 transition-[transform,box-shadow,border-color] duration-300 ease-main hover:-translate-y-1 hover:border-primary/25 hover:shadow-card sm:p-7'
  }`}
>
  <svelte:element this={headingTag} class="sr-only">Testimoni dari {author}</svelte:element>

  <div class="flex items-start justify-between gap-3">
    <RatingStars rating={review.rating} size={featured ? 20 : 18} />
    <Quote
      size={featured ? 30 : 24}
      class="shrink-0 text-secondary opacity-70"
      aria-hidden="true"
    />
  </div>

  <blockquote class="mt-4 flex-1">
    <p
      class={`break-words leading-relaxed text-foreground ${
        featured ? 'text-lg sm:text-xl' : 'text-base sm:text-lg'
      }`}
    >
      “{review.content}”
    </p>
  </blockquote>

  <figcaption
    class="mt-6 flex flex-wrap items-end justify-between gap-4 border-t border-border/70 pt-5"
  >
    <div class="min-w-0">
      <p class="break-words font-semibold text-foreground">{author}</p>
      <p class="mt-0.5 break-words text-sm text-muted-foreground">{school}</p>
      <p class="mt-1 text-xs text-muted-foreground">
        {#if hasCreatedAt}
          <time datetime={review.created_at}>{dateText}</time>
        {:else}
          <span>{dateText}</span>
        {/if}
      </p>
    </div>

    {#if href}
      <a
        {href}
        aria-label={`Baca testimoni dari ${author}`}
        class="inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-full border border-border/70 bg-background px-4 text-sm font-semibold text-primary transition-colors duration-200 hover:border-primary/30 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        Selengkapnya
        <ArrowUpRight size={15} aria-hidden="true" />
      </a>
    {/if}
  </figcaption>
</figure>
