<script lang="ts">
  import type { Snippet } from 'svelte';
  import { CircleCheck, Info } from 'lucide-svelte';

  interface Props {
    id?: string;
    tone?: 'success' | 'info';
    title?: string;
    message?: string;
    class?: string;
    children?: Snippet;
  }

  let { id, tone = 'info', title, message, class: className = '', children }: Props = $props();
</script>

<div
  {id}
  role="status"
  class={`flex items-start gap-2.5 rounded-xl border px-4 py-3 text-sm leading-relaxed text-foreground ${
    tone === 'success' ? 'border-primary/25 bg-surface/85' : 'border-border bg-surface/60'
  } ${className}`}
>
  {#if tone === 'success'}
    <CircleCheck size={18} class="mt-0.5 shrink-0 text-primary" aria-hidden="true" />
  {:else}
    <Info size={18} class="mt-0.5 shrink-0 text-primary" aria-hidden="true" />
  {/if}
  <div class="min-w-0 space-y-0.5">
    {#if title}
      <p class="font-bold text-foreground">{title}</p>
    {/if}
    {#if message}
      <p class={`break-words ${title ? 'text-muted-foreground' : 'font-medium text-foreground'}`}>
        {message}
      </p>
    {/if}
    {@render children?.()}
  </div>
</div>
