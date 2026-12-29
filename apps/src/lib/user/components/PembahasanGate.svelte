<script lang="ts">
  import BookOpen from 'lucide-svelte/icons/book-open';
  import LockKeyhole from 'lucide-svelte/icons/lock-keyhole';
  import { pickLatestFinalAttempt } from '#lib/user/attempt-view.ts';
  import { tryoutReviewHref } from '#lib/user/tryout.ts';
  import type { AttemptSummary } from '#lib/api/types.ts';

  interface Props {
    slug: string;
    attempts: readonly AttemptSummary[] | null;
    attemptError?: boolean;
    loading?: boolean;
  }
  let { slug, attempts, attemptError = false, loading = false }: Props = $props();
  const eligible = $derived(pickLatestFinalAttempt((attempts ?? []).filter((attempt) => attempt.tryout_slug === slug)));
  const explanation = $derived(loading
    ? 'Memeriksa riwayat tryout yang sudah selesai…'
    : attemptError
      ? 'Riwayat attempt belum dapat dimuat. Kamu dapat mencoba memuat ulang halaman.'
      : !eligible
        ? 'Selesaikan satu tryout terlebih dahulu. Pengerjaan yang masih berlangsung belum membuka pembahasan.'
        : 'Buka pembahasan dari attempt terbaru yang sudah diselesaikan.');

  let dialog: HTMLDialogElement | undefined = $state();
  let trigger: HTMLButtonElement | undefined = $state();
  function openExplanation(): void {
    dialog?.showModal();
    dialog?.querySelector<HTMLButtonElement>('button')?.focus();
  }
  function closeExplanation(): void {
    dialog?.close();
    trigger?.focus();
  }
</script>

<div class="w-full sm:w-auto">
  {#if eligible}
    <a
      id="pembahasan-action"
      data-pembahasan-state="ready"
      data-attempt-id={eligible.id}
      href={tryoutReviewHref(slug, eligible.id)}
      aria-describedby="pembahasan-gate-explanation"
      class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-xl border border-border bg-surface px-4 py-2 text-sm font-semibold text-foreground transition-colors duration-150 hover:bg-muted sm:w-auto"
    >
      <BookOpen size={16} aria-hidden="true" />
      Lihat pembahasan
    </a>
  {:else}
    <button
      bind:this={trigger}
      id="pembahasan-action"
      type="button"
      aria-disabled="true"
      data-pembahasan-state={loading ? 'memuat' : attemptError ? 'gagal-muat' : 'locked'}
      disabled={loading || attemptError}
      aria-describedby="pembahasan-gate-explanation"
      onclick={openExplanation}
      class="inline-flex min-h-11 w-full cursor-not-allowed items-center justify-center gap-2 rounded-xl border border-border bg-muted/50 px-4 py-2 text-sm font-semibold text-muted-foreground disabled:opacity-65 sm:w-auto"
    >
      <LockKeyhole size={16} aria-hidden="true" />
      Lihat pembahasan
    </button>
  {/if}
  <p id="pembahasan-gate-explanation" class="mt-2 text-left text-xs leading-5 text-muted-foreground sm:text-center">
    <span aria-live="polite">{explanation}</span>
    {#if eligible}
      <span class="sr-only">Attempt {eligible.id} sudah final.</span>
    {/if}
  </p>
</div>

<dialog
  bind:this={dialog}
  aria-labelledby="pembahasan-gate-title"
  aria-describedby="pembahasan-gate-description"
  class="m-auto w-[min(92vw,28rem)] rounded-2xl border border-border bg-card p-0 text-foreground shadow-[0_10px_50px_rgba(0,0,0,0.18)] backdrop:bg-[#0a3845]/70"
  oncancel={(event) => {
    event.preventDefault();
    closeExplanation();
  }}
  onclose={() => trigger?.focus()}
>
  <div class="p-6 sm:p-7">
    <span class="mb-4 flex size-10 items-center justify-center rounded-2xl bg-background text-muted-foreground">
      <LockKeyhole size={20} aria-hidden="true" />
    </span>
    <h2 id="pembahasan-gate-title" tabindex="-1" class="break-words text-xl font-bold tracking-tight outline-none">Pembahasan masih terkunci</h2>
    <p id="pembahasan-gate-description" class="mt-3 break-words text-sm leading-relaxed text-muted-foreground">{explanation}</p>
    <p class="mt-3 text-sm leading-relaxed text-muted-foreground">Jawaban baru dapat dibahas setelah seluruh pengerjaan final, bukan hanya setelah satu subtes selesai.</p>
    <button type="button" onclick={closeExplanation} class="mt-6 inline-flex min-h-11 w-full items-center justify-center rounded-xl bg-primary px-4 text-sm font-semibold text-primary-foreground transition-colors duration-150 hover:bg-primary/90">Mengerti</button>
  </div>
</dialog>
