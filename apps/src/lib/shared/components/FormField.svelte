<script lang="ts">
  import type { Snippet } from 'svelte';
  import { CircleAlert } from 'lucide-svelte';

  type FieldRenderProps = {
    inputId: string;
    describedBy: string | undefined;
    invalid: boolean;
  };

  interface Props {
    id: string;
    label: string;
    hint?: string;
    error?: string;
    required?: boolean;
    class?: string;
    children: Snippet<[FieldRenderProps]>;
  }

  let {
    id,
    label,
    hint,
    error,
    required = false,
    class: className = '',
    children
  }: Props = $props();

  const hintId = $derived(hint ? `${id}-hint` : undefined);
  const errorId = $derived(error ? `${id}-error` : undefined);
  const describedBy = $derived([hintId, errorId].filter(Boolean).join(' ') || undefined);
</script>

<div class={`space-y-1.5 ${className}`}>
  <label for={id} class="block text-sm font-medium text-foreground">
    {label}{#if required}<span class="ml-0.5 text-destructive" aria-hidden="true">*</span>{/if}
  </label>

  {@render children({ inputId: id, describedBy, invalid: Boolean(error) })}

  {#if hint}
    <p id={hintId} class="text-xs leading-relaxed text-muted-foreground">{hint}</p>
  {/if}

  {#if error}
    <p
      id={errorId}
      role="alert"
      class="flex items-start gap-1.5 text-sm font-medium leading-snug text-destructive"
    >
      <CircleAlert size={16} class="mt-0.5 shrink-0" aria-hidden="true" />
      <span class="min-w-0 break-words">{error}</span>
    </p>
  {/if}
</div>
