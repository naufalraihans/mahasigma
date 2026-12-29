<script lang="ts">
  import type { SubtestScore } from '#lib/api/types.ts';
  import { formatScore } from '#lib/shared/format/number.ts';
  import { SCORE_MAX, scorePercent, scoreTicks } from '#lib/user/score-visuals.ts';

  type ScoreItem = SubtestScore & { weight?: number | null };

  interface Props {
    scores: ScoreItem[];
    maxScore?: number;
    caption?: string;
    showWeight?: boolean;
  }

  let {
    scores,
    maxScore = SCORE_MAX,
    caption = 'Rata-rata skor subtest',
    showWeight = false
  }: Props = $props();

  const ticks = $derived(scoreTicks(maxScore));
</script>

<ul class="space-y-5">
  {#each scores as item (item.subtest)}
    {@const pct = scorePercent(item.average_score, maxScore)}
    <li>
      <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <span class="min-w-0 break-words text-sm font-semibold text-foreground">{item.subtest}</span>
        <span class="shrink-0 text-sm font-bold tabular-nums text-foreground">
          {formatScore(item.average_score)}
        </span>
      </div>
      <div class="relative mt-2 h-3 w-full overflow-hidden rounded-full bg-border" aria-hidden="true">
        <div
          class="h-full rounded-full bg-primary transition-[width] duration-500 ease-out motion-reduce:transition-none"
          style={`width: ${pct}%`}
        ></div>
        <span
          class="pointer-events-none absolute inset-y-0 left-1/2 w-px -translate-x-1/2 bg-card/70"
        ></span>
      </div>
      <div
        class="mt-1 flex justify-between text-[11px] leading-none tabular-nums text-muted-foreground"
        aria-hidden="true"
      >
        <span>{formatScore(ticks[0])}</span>
        <span>{formatScore(ticks[1])}</span>
        <span>{formatScore(ticks[2])}</span>
      </div>
      <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">
        {caption} · benar {item.correct} dari {item.total} soal{#if showWeight && typeof item.weight === 'number' && item.weight > 0}{' · bobot '}{formatScore(item.weight)}{/if}
      </p>
    </li>
  {/each}
</ul>
