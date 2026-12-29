<script lang="ts">
  import { CircleAlert, Send } from 'lucide-svelte';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';

  interface Props {
    open: boolean;
    total: number;
    unanswered: number;
    hasUnsaved: boolean;
    submitting: boolean;
    error?: string;
    onConfirm: () => void;
    onCancel: () => void;
  }

  let {
    open,
    total,
    unanswered,
    hasUnsaved,
    submitting,
    error = '',
    onConfirm,
    onCancel
  }: Props = $props();

  let dialog = $state<HTMLDialogElement | undefined>(undefined);
  const answered = $derived(Math.max(0, total - unanswered));

  $effect(() => {
    const el = dialog;
    if (!el) return;
    if (open && !el.open) el.showModal();
    else if (!open && el.open) el.close();
  });
</script>

<dialog
  bind:this={dialog}
  aria-labelledby="submit-dialog-title"
  aria-describedby="submit-dialog-description"
  class="m-auto w-[min(92vw,32rem)] rounded-2xl border border-border bg-card p-0 text-foreground shadow-[0_10px_50px_rgba(0,0,0,0.18)] backdrop:bg-[#0a3845]/70"
  oncancel={(event) => {
    event.preventDefault();
    if (!submitting) onCancel();
  }}
  onclose={() => {
    if (open && !submitting) onCancel();
  }}
>
  <div class="p-6 sm:p-7">
    <span class="mb-4 flex w-fit items-center gap-1" aria-hidden="true">
      <span class="h-1 w-10 rounded-full bg-accent"></span>
      <span class="h-1 w-3 rounded-full bg-secondary"></span>
    </span>
    <h2 id="submit-dialog-title" class="text-xl font-bold tracking-tight text-foreground">
      Kumpulkan jawaban?
    </h2>
    <div id="submit-dialog-description" class="mt-3 space-y-3 text-sm leading-relaxed text-muted-foreground">
      <p>
        Kamu sudah menjawab <span class="font-semibold text-foreground">{answered}</span> dari
        <span class="font-semibold text-foreground">{total}</span> soal.
      </p>
      {#if unanswered > 0}
        <p
          class="flex items-start gap-2 rounded-xl border border-accent/70 bg-accent/25 px-4 py-3 font-medium text-accent-foreground"
        >
          <CircleAlert size={18} class="mt-0.5 shrink-0" aria-hidden="true" />
          <span>
            Masih ada {unanswered} soal yang belum dijawab. Soal kosong akan dinilai salah.
          </span>
        </p>
      {:else}
        <p class="rounded-xl border border-primary/25 bg-surface/85 px-4 py-3 font-medium text-foreground">
          Semua soal sudah terjawab.
        </p>
      {/if}
      {#if hasUnsaved}
        <p class="text-muted-foreground">
          Ada jawaban yang belum selesai disimpan. Jawaban tersebut dikirim dulu sebelum dikumpulkan.
        </p>
      {/if}
      <p class="text-muted-foreground">
        Setelah dikumpulkan, jawaban tidak bisa diubah lagi.
      </p>
    </div>

    {#if error}
      <ErrorBanner class="mt-4" title="Gagal mengumpulkan" message={error} />
    {/if}

    <div class="mt-6 flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
      <Button variant="outline" size="md" disabled={submitting} onclick={onCancel}>Batal</Button>
      <Button size="md" loading={submitting} onclick={onConfirm}>
        {submitting ? 'Mengirim…' : error ? 'Coba kirim lagi' : 'Kumpulkan jawaban'}
        <Send size={16} aria-hidden="true" />
      </Button>
    </div>
  </div>
</dialog>
