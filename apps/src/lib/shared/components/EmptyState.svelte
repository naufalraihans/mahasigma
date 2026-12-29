<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    title: string;
    description: string;
    action?: Snippet;
  }

  let { title, description, action }: Props = $props();
</script>

<div
  class="rounded-card border border-dashed border-border bg-card px-6 py-12 text-center shadow-[0_10px_40px_rgba(18,93,114,0.06)] sm:px-10 sm:py-16"
>
  <span class="mx-auto mb-6 flex w-fit items-center gap-1" aria-hidden="true">
    <span class="h-1 w-10 rounded-full bg-accent"></span>
    <span class="h-1 w-3 rounded-full bg-secondary"></span>
  </span>
  <h2 class="text-2xl font-bold tracking-tight text-foreground">{title}</h2>
  <p class="mx-auto mt-3 max-w-xl leading-relaxed text-muted-foreground">{description}</p>
  {#if action}
    <div class="mt-8 flex justify-center">
      {@render action()}
    </div>
  {/if}
</div>
