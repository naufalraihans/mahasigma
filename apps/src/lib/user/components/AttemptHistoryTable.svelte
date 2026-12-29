<script lang="ts">
  import type { AttemptSummary } from '#lib/api/types.ts';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import { formatScore } from '#lib/shared/format/number.ts';
  import { attemptStatusLabel, attemptStatusTone } from '#lib/user/helpers.ts';
  import { tryoutResultHref, tryoutWorkHref } from '#lib/user/tryout.ts';

  interface Props {
    attempts: AttemptSummary[];
    /** Tampilkan kolom aksi: "Lihat hasil" untuk attempt final, "Lanjutkan" untuk in_progress. */
    resultLinks?: boolean;
  }

  let { attempts, resultLinks = false }: Props = $props();

  const TONE_CLASS: Record<string, string> = {
    info: 'border-secondary-strong/40 bg-surface text-foreground',
    success: 'border-primary/25 bg-primary/10 text-primary',
    warning: 'border-accent/70 bg-accent/25 text-accent-foreground',
    neutral: 'border-border bg-background text-muted-foreground'
  };

  const ACTION_LINK =
    'inline-flex min-h-11 items-center rounded-full border border-input bg-card px-4 py-2 text-xs font-semibold text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
</script>

<div class="overflow-x-auto rounded-2xl border border-border bg-card">
  <table class={`w-full ${resultLinks ? 'min-w-[660px]' : 'min-w-[560px]'} text-left text-sm`}>
    <caption class="sr-only">Daftar attempt tryout</caption>
    <thead class="bg-surface/70 text-xs uppercase tracking-[0.08em] text-muted-foreground">
      <tr>
        <th scope="col" class="px-4 py-3 font-medium">Tryout</th>
        <th scope="col" class="px-4 py-3 font-medium">Status</th>
        <th scope="col" class="px-4 py-3 font-medium">Skor</th>
        <th scope="col" class="px-4 py-3 font-medium">Waktu</th>
        {#if resultLinks}
          <th scope="col" class="px-4 py-3 font-medium">Aksi</th>
        {/if}
      </tr>
    </thead>
    <tbody class="divide-y divide-border">
      {#each attempts as attempt (attempt.id)}
        {@const statusTone = attemptStatusTone(attempt.status)}
        {@const timestamp = attempt.submitted_at ?? attempt.started_at}
        <tr>
          <td class="max-w-[16rem] px-4 py-3">
            <p class="break-words font-semibold text-foreground">{attempt.tryout_title}</p>
            {#if attempt.correct_count !== null && attempt.total_questions !== null}
              <p class="mt-0.5 text-xs text-muted-foreground">
                Benar {attempt.correct_count} dari {attempt.total_questions} soal
              </p>
            {/if}
          </td>
          <td class="px-4 py-3">
            <span
              class={`inline-flex items-center rounded-full border px-3 py-1 text-xs font-semibold ${TONE_CLASS[statusTone]}`}
            >
              {attemptStatusLabel(attempt.status)}
            </span>
          </td>
          <td class="px-4 py-3 font-semibold tabular-nums text-foreground">
            {formatScore(attempt.score, '-')}
          </td>
          <td class="px-4 py-3 text-muted-foreground">
            <time datetime={timestamp}>{formatDateTimeWIB(timestamp)}</time>
          </td>
          {#if resultLinks}
            <td class="px-4 py-3">
              {#if attempt.status === 'in_progress'}
                <a
                  href={tryoutWorkHref(attempt.tryout_slug)}
                  aria-label={`Lanjutkan pengerjaan ${attempt.tryout_title}`}
                  class={ACTION_LINK}
                >
                  Lanjutkan
                </a>
              {:else}
                <a
                  href={tryoutResultHref(attempt.tryout_slug, attempt.id)}
                  aria-label={`Lihat hasil ${attempt.tryout_title}`}
                  class={ACTION_LINK}
                >
                  Lihat hasil
                </a>
              {/if}
            </td>
          {/if}
        </tr>
      {/each}
    </tbody>
  </table>
</div>
