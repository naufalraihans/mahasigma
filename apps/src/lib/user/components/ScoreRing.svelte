<script lang="ts">
  import { formatScore } from '#lib/shared/format/number.ts';
  import { ringGeometry, SCORE_MAX } from '#lib/user/score-visuals.ts';

  interface Props {
    /** Skor 0..maxScore; null/undefined menghasilkan ring kosong. */
    score: number | null | undefined;
    maxScore?: number;
    /** Ukuran sisi ring dalam px. */
    size?: number;
    strokeWidth?: number;
    /** Nama metrik untuk aria-label, mis. "Skor terbaik". */
    label?: string;
    class?: string;
  }

  let {
    score,
    maxScore = SCORE_MAX,
    size = 112,
    strokeWidth = 10,
    label = 'Skor',
    class: className = ''
  }: Props = $props();

  const geometry = $derived(ringGeometry(score, { size, strokeWidth, maxScore }));
  const center = $derived(size / 2);
  const hasScore = $derived(typeof score === 'number' && Number.isFinite(score));
  const ariaLabel = $derived(
    hasScore
      ? `${label}: ${formatScore(score, '-')} dari ${formatScore(maxScore)}`
      : `${label}: belum ada skor`
  );
</script>

<div
  class={`relative inline-flex shrink-0 items-center justify-center ${className}`}
  style={`width: ${size}px; height: ${size}px`}
  role="img"
  aria-label={ariaLabel}
  data-score-ring
>
  <svg
    class="size-full -rotate-90"
    viewBox={`0 0 ${size} ${size}`}
    aria-hidden="true"
    focusable="false"
  >
    <circle
      cx={center}
      cy={center}
      r={geometry.radius}
      fill="none"
      stroke="currentColor"
      stroke-width={strokeWidth}
      class="text-border"
    />
    {#if geometry.percent > 0}
      <circle
        cx={center}
        cy={center}
        r={geometry.radius}
        fill="none"
        stroke="currentColor"
        stroke-width={strokeWidth}
        stroke-linecap="round"
        stroke-dasharray={geometry.circumference}
        stroke-dashoffset={geometry.dashOffset}
        class="text-primary transition-[stroke-dashoffset] duration-500 ease-out motion-reduce:transition-none"
      />
    {/if}
  </svg>
</div>
