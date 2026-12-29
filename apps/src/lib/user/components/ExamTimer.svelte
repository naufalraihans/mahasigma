<script lang="ts">
  import { Clock3 } from 'lucide-svelte';
  import { formatRemaining, timerTone } from '#lib/user/timer.ts';

  interface Props {
    remainingMs: number;
  }

  let { remainingMs }: Props = $props();

  const tone = $derived(timerTone(remainingMs));
  const text = $derived(formatRemaining(remainingMs));
  const note = $derived(
    tone === 'urgent' || tone === 'expired'
      ? 'Kurang dari 1 menit'
      : tone === 'warning'
        ? 'Kurang dari 5 menit'
        : 'Sisa waktu'
  );
  const toneClass = $derived(
    tone === 'urgent' || tone === 'expired'
      ? 'border-destructive/40 bg-destructive/10 text-destructive'
      : tone === 'warning'
        ? 'border-accent/80 bg-accent/30 text-accent-foreground'
        : 'border-border bg-card text-foreground'
  );
</script>

<div
  class={`inline-flex items-center gap-2.5 rounded-2xl border px-4 py-2.5 ${toneClass}`}
  role="timer"
  aria-label={`${note}: ${text}`}
>
  <Clock3 size={20} class="shrink-0" aria-hidden="true" />
  <div class="leading-tight">
    <p class="text-[11px] font-semibold uppercase tracking-[0.08em]">{note}</p>
    <p class="text-xl font-bold tabular-nums sm:text-2xl">{text}</p>
  </div>
</div>
