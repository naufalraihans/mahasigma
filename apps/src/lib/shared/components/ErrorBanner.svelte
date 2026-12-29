<script lang="ts">
  import { CircleAlert } from 'lucide-svelte';

  interface Props {
    id?: string;
    title?: string;
    message?: string;
    class?: string;
  }

  let { id, title, message, class: className = '' }: Props = $props();
</script>

{#if title || message}
  <div
    {id}
    role="alert"
    tabindex="-1"
    class={`flex items-start gap-2.5 rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm leading-relaxed text-destructive focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${className}`}
  >
    <CircleAlert size={18} class="mt-0.5 shrink-0" aria-hidden="true" />
    <div class="min-w-0 space-y-0.5">
      {#if title}
        <p class="font-bold">{title}</p>
      {/if}
      {#if message}
        <p class="break-words font-medium">{message}</p>
      {/if}
    </div>
  </div>
{/if}
