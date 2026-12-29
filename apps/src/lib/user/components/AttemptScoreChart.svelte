<script lang="ts">
  import type { AttemptScorePoint } from '#lib/user/score-visuals.ts';
  import { formatScore } from '#lib/shared/format/number.ts';
  import { SCORE_MAX } from '#lib/user/score-visuals.ts';

  interface Props {
    /** Titik skor final yang sudah urut lama ke baru (lihat scoredAttempts). */
    points: readonly AttemptScorePoint[];
    maxScore?: number;
  }

  let { points, maxScore = SCORE_MAX }: Props = $props();

  const summary = $derived(
    points.length > 0
      ? `Tren skor attempt: ${points
          .map((point) => `${point.label} ${formatScore(point.score)}`)
          .join('; ')}. Skala 0 sampai ${formatScore(maxScore)}.`
      : 'Belum ada skor attempt final.'
  );
</script>

{#if points.length > 0}
  <div role="img" aria-label={summary} data-attempt-chart>
    <div class="flex items-stretch gap-2 sm:gap-4" aria-hidden="true">
      {#each points as point (point.id)}
        <div class="flex min-w-0 flex-1 flex-col items-center">
          <span class="text-xs font-bold tabular-nums text-foreground sm:text-sm">
            {formatScore(point.score)}
          </span>
          <div class="mt-1.5 flex h-28 w-full items-end justify-center sm:h-36">
            <div class="flex h-full w-full max-w-12 items-end overflow-hidden rounded-t-lg bg-border/60">
              <div
                class="w-full rounded-t-lg bg-primary transition-[height] duration-500 ease-out motion-reduce:transition-none"
                style={`height: ${point.percent}%`}
              ></div>
            </div>
          </div>
          <p
            class="mt-2 w-full truncate text-center text-[11px] font-medium leading-tight text-foreground"
            title={point.label}
          >
            {point.shortLabel}
          </p>
          <p class="mt-0.5 w-full truncate text-center text-[11px] leading-tight text-muted-foreground">
            {point.dateLabel}
          </p>
        </div>
      {/each}
    </div>
  </div>
{/if}
