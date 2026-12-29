<script lang="ts">
  import { Star } from 'lucide-svelte';
  import { normalizeRating, ratingLabel } from '#lib/public/catalog-helpers.ts';

  interface Props {
    rating: number;
    size?: number;
  }

  let { rating, size = 18 }: Props = $props();

  const value = $derived(normalizeRating(rating));
  const label = $derived(ratingLabel(rating));
</script>

<div class="inline-flex items-center gap-2">
  <span class="flex items-center gap-0.5" aria-hidden="true">
    {#each [1, 2, 3, 4, 5] as star (star)}
      <Star
        size={size}
        class={star <= value ? 'fill-accent text-primary' : 'fill-surface text-input/60'}
        stroke-width={star <= value ? 1.75 : 1.5}
      />
    {/each}
  </span>
  <span class="text-sm font-semibold tabular-nums text-foreground" aria-hidden="true">
    {value}/5
  </span>
  <span class="sr-only">{label}</span>
</div>
