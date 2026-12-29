<script lang="ts">
  import { orderStatusLabel, orderStatusTone } from '#lib/user/helpers.ts';

  interface Props {
    status: string | null | undefined;
  }

  let { status }: Props = $props();

  const TONE_CLASS: Record<string, string> = {
    warning: 'border-accent/80 bg-accent/25 text-accent-foreground',
    success: 'border-primary/25 bg-primary/10 text-primary',
    danger: 'border-destructive/30 bg-destructive/5 text-destructive',
    neutral: 'border-border bg-background text-muted-foreground'
  };

  const tone = $derived(orderStatusTone(status));
  const label = $derived(orderStatusLabel(status));
</script>

<span
  class={`inline-flex items-center rounded-full border px-3 py-1 text-xs font-semibold ${TONE_CLASS[tone]}`}
  data-status={status ?? undefined}
>
  {label}
</span>
