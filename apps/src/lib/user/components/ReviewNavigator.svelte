<script lang="ts">
  import Check from 'lucide-svelte/icons/check';
  import Circle from 'lucide-svelte/icons/circle';
  import { reviewItemOutcome, reviewOutcomeLabel } from '#lib/user/attempt-view.ts';
  import type { ReviewItem } from '#lib/api/types.ts';

  interface Props {
    items: ReviewItem[];
    currentIndex: number;
    label: string;
    onselect: (index: number) => void;
  }
  let { items, currentIndex, label, onselect }: Props = $props();
</script>

<nav aria-label={label} class="grid grid-cols-5 gap-2 sm:grid-cols-6 lg:grid-cols-4">
  {#each items as item, index (item.question_id)}
    {@const outcome = reviewItemOutcome(item)}
    <button
      type="button"
      aria-label={`Soal ${index + 1}, ${reviewOutcomeLabel(outcome)}`}
      aria-current={index === currentIndex ? 'step' : undefined}
      onclick={() => onselect(index)}
      class={`inline-flex size-11 shrink-0 items-center justify-center rounded-xl border text-xs font-semibold transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
        outcome === 'correct'
          ? 'border-primary/30 bg-primary/10 text-primary'
          : outcome === 'wrong'
            ? 'border-destructive/30 bg-destructive/5 text-destructive'
            : 'border-border bg-surface text-muted-foreground hover:bg-muted'
      } ${index === currentIndex ? 'ring-2 ring-ring ring-offset-2 ring-offset-background' : ''}`}
    >
      {#if outcome === 'correct'}
        <Check size={17} strokeWidth={2.6} aria-hidden="true" />
      {:else if outcome === 'empty'}
        <Circle size={10} fill="currentColor" aria-hidden="true" />
      {:else}
        {index + 1}
      {/if}
    </button>
  {/each}
</nav>
