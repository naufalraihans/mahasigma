<script lang="ts">
  import { Check, Minus, X } from 'lucide-svelte';
  import type { ReviewItem } from '#lib/api/types.ts';
  import {
    annotateReviewOptions,
    booleanReviewChoices,
    formatReviewAnswer,
    isAnswerEmpty,
    reviewItemOutcome,
    reviewOutcomeLabel,
    type ReviewOutcome
  } from '#lib/user/attempt-view.ts';
  import { tryoutQuestionTypeLabel } from '#lib/user/tryout.ts';
  import EdraQuestionContent from '#lib/question/EdraQuestionContent.svelte';

  interface Props {
    item: ReviewItem;
    number: number;
  }

  let { item, number }: Props = $props();

  const outcome = $derived(reviewItemOutcome(item));
  const options = $derived(annotateReviewOptions(item));
  const booleanChoices = $derived(booleanReviewChoices(item));
  const isChoice = $derived(item.type === 'single_choice' || item.type === 'multi_choice');
  const userAnswerText = $derived(formatReviewAnswer(item.type, item.user_answer));
  const correctAnswerText = $derived(formatReviewAnswer(item.type, item.correct_answer));
  const userAnswerEmpty = $derived(isAnswerEmpty(item.user_answer));
  const hasExplanation = $derived(Boolean(item.explanation && item.explanation.trim()));

  const CARD =
    'rounded-2xl border border-border bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.06)] sm:p-6';
  const OUTCOME_CLASS: Record<ReviewOutcome, string> = {
    correct: 'border-primary/30 bg-primary/10 text-primary',
    wrong: 'border-destructive/30 bg-destructive/10 text-destructive',
    empty: 'border-dashed border-border bg-background text-muted-foreground'
  };
  const OPTION_BASE = 'rounded-xl border p-3.5 sm:p-4';
  const OPTION_CORRECT = 'border-primary bg-primary/10';
  const OPTION_CHOSEN_WRONG = 'border-destructive bg-destructive/5';
  const OPTION_IDLE = 'border-border bg-card';
  const BADGE_BASE =
    'inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-xs font-semibold';
  const BADGE_KEY = `${BADGE_BASE} border-primary/30 bg-primary/10 text-primary`;
  const BADGE_CHOSEN_OK = `${BADGE_BASE} border-primary/30 bg-card text-primary`;
  const BADGE_CHOSEN_WRONG = `${BADGE_BASE} border-destructive/30 bg-card text-destructive`;

  function optionClass(isCorrect: boolean, isChosen: boolean): string {
    if (isCorrect) return `${OPTION_BASE} ${OPTION_CORRECT}`;
    if (isChosen) return `${OPTION_BASE} ${OPTION_CHOSEN_WRONG}`;
    return `${OPTION_BASE} ${OPTION_IDLE}`;
  }
</script>

<article
  id={`soal-${number}`}
  class={CARD}
  aria-labelledby={`soal-${number}-heading`}
  tabindex="-1"
>
  <header class="flex flex-wrap items-start justify-between gap-3">
    <div class="min-w-0">
      <h2 id={`soal-${number}-heading`} class="text-xl font-bold tracking-tight text-foreground">
        Soal {number}
      </h2>
      <p class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
    <span class="break-words font-semibold">{item.subtest}</span>
        <span aria-hidden="true">·</span>
        <span>{tryoutQuestionTypeLabel(item.type)}</span>
      </p>
    </div>
    <span
      class={`inline-flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-semibold ${OUTCOME_CLASS[outcome]}`}
    >
      {#if outcome === 'correct'}
        <Check size={14} aria-hidden="true" />
      {:else if outcome === 'wrong'}
        <X size={14} aria-hidden="true" />
      {:else}
        <Minus size={14} aria-hidden="true" />
      {/if}
      {reviewOutcomeLabel(outcome)}
    </span>
  </header>

  <div
    class="mt-4 min-w-0"
  >
    <EdraQuestionContent html={item.stem} label={`Soal nomor ${number}`} />
  </div>

  {#if isChoice && options.length > 0}
    <ul class="mt-5 space-y-3" aria-label={`Pilihan jawaban soal ${number}`}>
      {#each options as entry (entry.option.id)}
        <li class={optionClass(entry.isCorrect, entry.isChosen)}>
          <div class="flex min-w-0 items-start gap-3">
            <span
              class="mt-0.5 inline-flex size-7 shrink-0 items-center justify-center rounded-full border border-border bg-card text-xs font-bold text-foreground"
              aria-hidden="true"
            >
              {entry.option.label}
            </span>
            <div class="min-w-0 flex-1">
              <div
                class="min-w-0 text-base leading-relaxed"
              >
                <EdraQuestionContent html={entry.option.content} label={`Opsi ${entry.option.label}`} />
              </div>
              {#if entry.isCorrect || entry.isChosen}
                <div class="mt-2 flex flex-wrap items-center gap-2">
                  {#if entry.isCorrect}
                    <span class={BADGE_KEY}>
                      <Check size={12} aria-hidden="true" />
                      Kunci jawaban
                    </span>
                  {/if}
                  {#if entry.isChosen}
                    <span class={entry.isCorrect ? BADGE_CHOSEN_OK : BADGE_CHOSEN_WRONG}>
                      Jawabanmu
                    </span>
                  {/if}
                </div>
              {/if}
            </div>
          </div>
        </li>
      {/each}
    </ul>
  {:else if item.type === 'true_false'}
    <ul class="mt-5 grid gap-3 sm:grid-cols-2" aria-label={`Pilihan jawaban soal ${number}`}>
      {#each booleanChoices as choice (choice.value)}
        <li class={optionClass(choice.isCorrect, choice.isChosen)}>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-base font-semibold text-foreground">{choice.label}</span>
            {#if choice.isCorrect || choice.isChosen}
              <div class="flex flex-wrap items-center gap-2">
                {#if choice.isCorrect}
                  <span class={BADGE_KEY}>
                    <Check size={12} aria-hidden="true" />
                    Kunci jawaban
                  </span>
                {/if}
                {#if choice.isChosen}
                  <span class={choice.isCorrect ? BADGE_CHOSEN_OK : BADGE_CHOSEN_WRONG}>
                    Jawabanmu
                  </span>
                {/if}
              </div>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  <dl class="mt-5 grid gap-3 sm:grid-cols-2">
    <div class="min-w-0 rounded-xl border border-border bg-background px-4 py-3">
      <dt class="text-xs font-semibold uppercase tracking-[0.08em] text-muted-foreground">
        Jawabanmu
      </dt>
      <dd
        class={`mt-1 break-words text-sm font-semibold ${userAnswerEmpty ? 'text-muted-foreground' : 'text-foreground'}`}
      >
        {userAnswerText}
      </dd>
    </div>
    <div class="min-w-0 rounded-xl border border-primary/25 bg-primary/5 px-4 py-3">
      <dt class="text-xs font-semibold uppercase tracking-[0.08em] text-muted-foreground">
        Kunci jawaban
      </dt>
      <dd class="mt-1 break-words text-sm font-semibold text-foreground">{correctAnswerText}</dd>
    </div>
  </dl>

  {#if hasExplanation}
    <section
      class="mt-5 border-t border-border pt-4"
      aria-labelledby={`soal-${number}-pembahasan`}
    >
      <h3
        id={`soal-${number}-pembahasan`}
        class="text-base font-bold tracking-tight text-foreground"
      >
        Pembahasan
      </h3>
      <div
        class="mt-2 min-w-0"
      >
        <EdraQuestionContent html={item.explanation ?? ''} label={`Pembahasan soal nomor ${number}`} />
      </div>
    </section>
  {:else}
    <p class="mt-5 border-t border-border pt-4 text-sm text-muted-foreground">
      Belum ada pembahasan untuk soal ini.
    </p>
  {/if}
</article>
