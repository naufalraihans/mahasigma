<script lang="ts">
  import type { AttemptQuestion } from '#lib/api/types.ts';
  import { MAX_ANSWER_LENGTH } from '#lib/user/answers.ts';
  import { tryoutQuestionTypeLabel } from '#lib/user/tryout.ts';
  import EdraQuestionContent from '#lib/question/EdraQuestionContent.svelte';

  interface Props {
    question: AttemptQuestion;
    answer: string[];
    questionNumber: number;
    disabled?: boolean;
    onAnswer: (raw: string[]) => void;
  }

  let { question, answer, questionNumber, disabled = false, onAnswer }: Props = $props();

  const options = $derived(question.options ?? []);
  const TYPE_HELPER = $derived(
    question.type === 'multi_choice'
      ? 'Pilih satu atau lebih jawaban yang benar.'
      : question.type === 'single_choice'
        ? 'Pilih satu jawaban yang paling tepat.'
        : question.type === 'true_false'
          ? 'Tentukan apakah pernyataan tersebut benar atau salah.'
          : 'Tulis jawaban singkat, maksimal 200 karakter.'
  );

  const OPTION_LABEL =
    'flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 transition-colors duration-200 sm:p-4 has-[:disabled]:cursor-not-allowed has-[:disabled]:opacity-70';
  const OPTION_CHECKED = 'border-primary bg-surface';
  const OPTION_IDLE = 'border-border bg-card hover:bg-surface/60';
  const INPUT_CLASS =
    'mt-0.5 size-4 shrink-0 cursor-pointer accent-primary disabled:cursor-not-allowed';

  function toggleMulti(label: string): void {
    if (disabled) return;
    const next = answer.includes(label)
      ? answer.filter((value) => value !== label)
      : [...answer, label];
    onAnswer(next);
  }
</script>

<fieldset class="min-w-0" disabled={disabled}>
  <legend class="sr-only">
    Soal nomor {questionNumber}: {tryoutQuestionTypeLabel(question.type)}
  </legend>

  <EdraQuestionContent html={question.stem} label={`Soal nomor ${questionNumber}`} />

  <p class="mt-4 text-sm font-medium text-muted-foreground">{TYPE_HELPER}</p>

  {#if question.type === 'single_choice'}
    <div class="mt-3 space-y-3">
      {#each options as option (option.id)}
        {@const checked = answer[0] === option.label}
        <label class={`${OPTION_LABEL} ${checked ? OPTION_CHECKED : OPTION_IDLE}`}>
          <input
            type="radio"
            name={`question-${question.id}`}
            value={option.label}
            {checked}
            {disabled}
            class={INPUT_CLASS}
            onchange={() => onAnswer([option.label])}
          />
          <span class="mt-0.5 shrink-0 text-sm font-bold text-foreground">{option.label}.</span>
          <div
            class="min-w-0 flex-1 text-base leading-relaxed"
          >
            <EdraQuestionContent html={option.content} label={`Opsi ${option.label}`} />
          </div>
        </label>
      {/each}
    </div>
  {:else if question.type === 'multi_choice'}
    <div class="mt-3 space-y-3">
      {#each options as option (option.id)}
        {@const checked = answer.includes(option.label)}
        <label class={`${OPTION_LABEL} ${checked ? OPTION_CHECKED : OPTION_IDLE}`}>
          <input
            type="checkbox"
            value={option.label}
            {checked}
            {disabled}
            class={INPUT_CLASS}
            onchange={() => toggleMulti(option.label)}
          />
          <span class="mt-0.5 shrink-0 text-sm font-bold text-foreground">{option.label}.</span>
          <div
            class="min-w-0 flex-1 text-base leading-relaxed"
          >
            <EdraQuestionContent html={option.content} label={`Opsi ${option.label}`} />
          </div>
        </label>
      {/each}
    </div>
  {:else if question.type === 'true_false'}
    <div class="mt-3 grid gap-3 sm:grid-cols-2">
      {#each [{ value: 'true', label: 'Benar' }, { value: 'false', label: 'Salah' }] as choice (choice.value)}
        {@const checked = answer[0] === choice.value}
        <label class={`${OPTION_LABEL} ${checked ? OPTION_CHECKED : OPTION_IDLE}`}>
          <input
            type="radio"
            name={`question-${question.id}`}
            value={choice.value}
            {checked}
            {disabled}
            class={INPUT_CLASS}
            onchange={() => onAnswer([choice.value])}
          />
          <span class="text-base font-semibold text-foreground">{choice.label}</span>
        </label>
      {/each}
    </div>
  {:else if question.type === 'short_text'}
    <div class="mt-3">
      <label
        for={`answer-${question.id}`}
        class="mb-2 block text-sm font-semibold text-foreground"
      >
        Jawabanmu
      </label>
      <input
        id={`answer-${question.id}`}
        type="text"
        autocomplete="off"
        maxlength={MAX_ANSWER_LENGTH}
        value={answer[0] ?? ''}
        {disabled}
        placeholder="Tulis jawaban di sini…"
        aria-describedby={`answer-help-${question.id}`}
        class="min-h-11 w-full rounded-xl border border-input bg-card px-4 py-2.5 text-base text-foreground placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:opacity-70"
        oninput={(event) => onAnswer([event.currentTarget.value])}
      />
      <p id={`answer-help-${question.id}`} class="mt-2 text-xs text-muted-foreground">
        Maksimal {MAX_ANSWER_LENGTH} karakter. Jawaban disimpan otomatis setelah kamu berhenti mengetik.
      </p>
    </div>
  {/if}
</fieldset>
