<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  type Variant = 'primary' | 'secondary' | 'accent' | 'outline' | 'ghost' | 'destructive';
  type Size = 'sm' | 'md' | 'lg';

  interface Props extends Omit<HTMLButtonAttributes, 'type' | 'children'> {
    variant?: Variant;
    size?: Size;
    type?: 'button' | 'submit' | 'reset';
    loading?: boolean;
    children: Snippet;
  }

  let {
    variant = 'primary',
    size = 'md',
    type = 'button',
    disabled = false,
    loading = false,
    children,
    class: className = '',
    ...rest
  }: Props = $props();

  const BASE =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full font-medium transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-60';

  const VARIANTS: Record<Variant, string> = {
    primary: 'bg-primary text-primary-foreground hover:bg-primary-hover active:bg-primary-active',
    secondary:
      'bg-secondary text-secondary-foreground hover:bg-secondary-strong hover:text-white active:bg-secondary-strong',
    accent: 'bg-accent text-accent-foreground hover:brightness-95 active:brightness-90',
    outline: 'border border-input bg-card text-foreground hover:bg-surface active:bg-muted',
    ghost: 'bg-transparent text-foreground hover:bg-surface active:bg-muted',
    destructive: 'bg-destructive text-destructive-foreground hover:brightness-95 active:brightness-90'
  };

  const SIZES: Record<Size, string> = {
    sm: 'px-4 py-2 text-sm',
    md: 'px-6 py-3 text-base',
    lg: 'px-7 py-4 text-lg'
  };
</script>

<button
  {type}
  disabled={disabled || loading}
  aria-busy={loading ? 'true' : undefined}
  class={`${BASE} ${VARIANTS[variant]} ${SIZES[size]} ${className}`}
  {...rest}
>
  {#if loading}
    <span
      class="size-4 shrink-0 animate-spin rounded-full border-2 border-current border-t-transparent"
      aria-hidden="true"
    ></span>
  {/if}
  <span class="inline-flex items-center gap-2">{@render children()}</span>
</button>
