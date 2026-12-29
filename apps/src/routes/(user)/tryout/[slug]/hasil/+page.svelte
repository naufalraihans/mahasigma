<script lang="ts">
  import { ArrowUpRight, CircleCheck, Clock3 } from 'lucide-svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import ScoreRing from '#lib/user/components/ScoreRing.svelte';
  import SubtestScoreBars from '#lib/user/components/SubtestScoreBars.svelte';
  import {
    attemptProblemCopy,
    formatCorrectCount,
    formatResultScore,
    type AttemptViewProblem
  } from '#lib/user/attempt-view.ts';
  import { attemptStatusLabel, attemptStatusTone } from '#lib/user/helpers.ts';
  import {
    tryoutDetailHref,
    tryoutListHref,
    tryoutReviewHref,
    tryoutWorkHref
  } from '#lib/user/tryout.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  type Crumb = { label: string; href?: string };
  type ActionLink = { href: string; label: string };

  const slug = $derived(data.slug);
  const result = $derived(data.state === 'ready' ? data.result : null);
  const headingTitle = $derived(result ? result.tryout.title : 'Hasil Tryout');
  const problemCopy = $derived(
    data.state === 'problem' ? attemptProblemCopy(data.problem, 'result', data.detail) : null
  );
  const subtestScores = $derived(
    data.state === 'ready'
      ? data.breakdown.rows.map((row) => ({
          subtest: row.subtest,
          average_score: row.score,
          correct: row.correct,
          total: row.total,
          weight: row.weight
        }))
      : []
  );
  const breadcrumbs = $derived<Crumb[]>(
    result
      ? [
          { label: 'Tryout', href: tryoutListHref() },
          { label: result.tryout.title, href: tryoutDetailHref(slug) },
          { label: 'Hasil' }
        ]
      : [{ label: 'Tryout', href: tryoutListHref() }, { label: 'Hasil' }]
  );

  const STATUS_TONE_CLASS: Record<string, string> = {
    info: 'border-secondary-strong/40 bg-surface text-foreground',
    success: 'border-primary/25 bg-primary/10 text-primary',
    warning: 'border-accent/70 bg-accent/25 text-accent-foreground',
    neutral: 'border-border bg-background text-muted-foreground'
  };

  const CARD =
    'rounded-2xl border border-border bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.06)]';
  const LINK_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-5 py-2.5 text-sm font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
  const OUTLINE_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-input bg-card px-5 py-2.5 text-sm font-medium text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';

  function primaryAction(problem: AttemptViewProblem, targetSlug: string): ActionLink {
    if (problem === 'not_finished') {
      return { href: tryoutWorkHref(targetSlug), label: 'Lanjutkan pengerjaan' };
    }
    if (problem === 'invalid') {
      return { href: `${tryoutDetailHref(targetSlug)}/hasil`, label: 'Buka hasil terbaru' };
    }
    return { href: tryoutDetailHref(targetSlug), label: 'Kembali ke tryout' };
  }

  function secondaryAction(problem: AttemptViewProblem, targetSlug: string): ActionLink | null {
    if (problem === 'invalid' || problem === 'not_finished') {
      return { href: tryoutDetailHref(targetSlug), label: 'Kembali ke tryout' };
    }
    return { href: tryoutListHref(), label: 'Daftar tryout' };
  }
</script>

<SeoHead
  title={`${result ? result.tryout.title : 'Hasil Tryout'} | Mahasigma`}
  description={result
    ? `Skor dan ringkasan hasil ${result.tryout.title} di Mahasigma.`
    : 'Hasil tryout Mahasigma.'}
/>

<PageHeader
  title={headingTitle}
  description={result
    ? 'Ringkasan skor akhir, status attempt, dan skor per subtest.'
    : undefined}
  {breadcrumbs}
/>

{#if data.state === 'ready' && result}
  {@const statusTone = attemptStatusTone(result.status)}
  <div class="mt-8 grid items-start gap-6 lg:grid-cols-12">
    <section class={`min-w-0 lg:col-span-8 ${CARD}`} aria-labelledby="hasil-ringkasan-heading">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0">
          <p class="text-label text-muted-foreground">Ringkasan</p>
          <h2
            id="hasil-ringkasan-heading"
            class="mt-1 text-xl font-bold tracking-tight text-foreground"
          >
            Skor akhir
          </h2>
        </div>
        <span
          class={`inline-flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-semibold ${STATUS_TONE_CLASS[statusTone]}`}
        >
          {attemptStatusLabel(result.status)}
        </span>
      </div>

      <div class="mt-5 flex flex-wrap items-center gap-x-6 gap-y-4">
        <ScoreRing score={result.score} label="Skor akhir" size={120} strokeWidth={11} />
        <div class="min-w-0 flex-1 basis-40">
          <div class="flex flex-wrap items-end gap-x-3 gap-y-1">
            <p
              class="text-5xl font-bold leading-none tabular-nums tracking-tight text-foreground sm:text-6xl"
            >
              {formatResultScore(result.score)}
            </p>
            <p class="text-sm font-medium text-muted-foreground">dari 100</p>
          </div>

          <p class="mt-3 flex items-start gap-2 text-sm font-medium text-muted-foreground">
            <CircleCheck
              size={16}
              class="mt-0.5 shrink-0 text-secondary-strong"
              aria-hidden="true"
            />
            <span>{formatCorrectCount(result.correct_count, result.total_questions)}</span>
          </p>
        </div>
      </div>

      {#if result.status === 'expired'}
        <p
          class="mt-4 rounded-xl border border-accent/70 bg-accent/25 px-4 py-3 text-sm leading-relaxed text-accent-foreground"
        >
          Waktu pengerjaan habis. Jawaban yang sudah tersimpan tetap dinilai dan hasilnya bisa kamu
          pelajari di pembahasan.
        </p>
      {/if}

      <dl class="mt-6 grid gap-3 border-t border-border pt-5 sm:grid-cols-2">
        <div class="min-w-0 rounded-xl border border-border bg-background px-4 py-3">
          <dt
            class="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-[0.08em] text-muted-foreground"
          >
            <Clock3 size={14} aria-hidden="true" />
            Mulai
          </dt>
          <dd class="mt-1 break-words text-sm font-semibold text-foreground">
            <time datetime={result.started_at}>{formatDateTimeWIB(result.started_at)}</time>
          </dd>
        </div>
        <div class="min-w-0 rounded-xl border border-border bg-background px-4 py-3">
          <dt
            class="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-[0.08em] text-muted-foreground"
          >
            <Clock3 size={14} aria-hidden="true" />
            Selesai
          </dt>
          <dd class="mt-1 break-words text-sm font-semibold text-foreground">
            <time datetime={result.submitted_at ?? undefined}>
              {formatDateTimeWIB(result.submitted_at, 'Belum selesai')}
            </time>
          </dd>
        </div>
      </dl>
    </section>

    <aside class="min-w-0 lg:col-span-4">
      <section
        class={`${CARD} lg:sticky lg:top-6`}
        aria-labelledby="hasil-aksi-heading"
      >
        <p class="text-label text-muted-foreground">Langkah berikutnya</p>
        <h2
          id="hasil-aksi-heading"
          class="mt-1 text-xl font-bold tracking-tight text-foreground"
        >
          Pelajari hasilmu
        </h2>

        {#if data.canReview}
          <a href={tryoutReviewHref(slug, result.attempt_id)} class={`mt-4 w-full ${LINK_BUTTON}`}>
            Lihat pembahasan
            <ArrowUpRight size={16} aria-hidden="true" />
          </a>
          <p class="mt-3 text-sm leading-relaxed text-muted-foreground">
            Buka kunci jawaban, bandingkan jawabanmu, dan baca penjelasan tiap soal.
          </p>
        {:else}
          <p class="mt-4 text-sm leading-relaxed text-muted-foreground">
            Pembahasan baru tersedia setelah attempt selesai.
          </p>
        {/if}

        <div class="mt-5 flex flex-col gap-2.5 border-t border-border pt-4">
          <a href={tryoutDetailHref(slug)} class={OUTLINE_BUTTON}>Kembali ke detail tryout</a>
          <a href={tryoutListHref()} class={OUTLINE_BUTTON}>Daftar tryout</a>
        </div>
      </section>
    </aside>
  </div>

  {#if subtestScores.length > 0}
    <section class={`mt-6 ${CARD}`} aria-labelledby="skor-subtest-heading">
      <p class="text-label text-muted-foreground">Rincian</p>
      <h2
        id="skor-subtest-heading"
        class="mt-1 text-xl font-bold tracking-tight text-foreground"
      >
        Skor per subtest
      </h2>
      <div class="mt-4">
        <SubtestScoreBars scores={subtestScores} caption="Skor subtest" showWeight />
      </div>
    </section>
  {/if}
{:else if data.state === 'problem' && problemCopy}
  {@const primary = primaryAction(data.problem, slug)}
  {@const secondary = secondaryAction(data.problem, slug)}
  {#snippet problemActions()}
    <div class="flex flex-wrap items-center justify-center gap-3">
      <a href={primary.href} class={LINK_BUTTON}>
        {primary.label}
        <ArrowUpRight size={16} aria-hidden="true" />
      </a>
      {#if secondary}
        <a href={secondary.href} class={OUTLINE_BUTTON}>{secondary.label}</a>
      {/if}
    </div>
  {/snippet}
  <div class="mt-8">
    <EmptyState
      title={problemCopy.title}
      description={problemCopy.description}
      action={problemActions}
    />
  </div>
{/if}
