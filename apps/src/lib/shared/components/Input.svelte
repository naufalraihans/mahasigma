<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements';

  interface Props extends Omit<HTMLInputAttributes, 'value' | 'size'> {
    /** id stabil; hubungkan dengan label/FormField dan aria-describedby bila ada error. */
    id: string;
    value?: string;
    invalid?: boolean;
    class?: string;
  }

  let {
    id,
    value = $bindable(''),
    type = 'text',
    invalid = false,
    class: className = '',
    ...rest
  }: Props = $props();

  const BASE =
    'min-h-11 w-full rounded-full border border-input bg-card px-4 py-3 text-base text-foreground placeholder:text-muted-foreground transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60 aria-invalid:border-destructive';
</script>

<input
  {id}
  {type}
  bind:value
  aria-invalid={invalid ? 'true' : undefined}
  class={`${BASE} ${className}`}
  {...rest}
/>
