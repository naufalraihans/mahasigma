<script lang="ts">
  import { Check, CircleAlert, LoaderCircle, RotateCcw } from 'lucide-svelte';
  import type { AutosaveState } from '#lib/user/answer-queue.ts';

  interface Props {
    state: AutosaveState;
    onRetry?: () => void;
    class?: string;
  }

  let { state, onRetry, class: className = '' }: Props = $props();

  const RETRY_BUTTON =
    'inline-flex min-h-11 items-center gap-1.5 rounded-full border border-input bg-card px-3 py-1.5 text-xs font-semibold text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
</script>

<div
  class={`flex flex-wrap items-center gap-2 text-sm ${className}`}
  role="status"
  aria-live="polite"
>
  {#if state.status === 'saved'}
    <Check size={16} class="shrink-0 text-primary" aria-hidden="true" />
    <span class="font-medium text-foreground">Tersimpan</span>
  {:else if state.status === 'pending' || state.status === 'saving'}
    <LoaderCircle size={16} class="shrink-0 animate-spin text-secondary-strong" aria-hidden="true" />
    <span class="font-medium text-muted-foreground">Menyimpan…</span>
  {:else if state.status === 'error'}
    <CircleAlert size={16} class="shrink-0 text-destructive" aria-hidden="true" />
    <span class="font-medium text-destructive">
      {state.error ?? 'Gagal menyimpan jawaban.'}
    </span>
    {#if state.retryable && onRetry}
      <button type="button" class={RETRY_BUTTON} onclick={onRetry}>
        <RotateCcw size={14} aria-hidden="true" />
        Coba lagi
      </button>
    {/if}
  {:else}
    <span class="text-muted-foreground">Jawaban tersimpan otomatis</span>
  {/if}
</div>
