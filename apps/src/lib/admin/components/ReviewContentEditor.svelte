<script lang="ts">
  import { untrack } from 'svelte';
  import { Check, LoaderCircle, X } from 'lucide-svelte';
  import { createAdminReview, updateAdminReview } from '#lib/api/endpoints/admin-content.ts';
  import type { ReviewAdmin } from '#lib/api/types/admin-content.ts';
  import {
    CONTENT_BUTTON, CONTENT_INPUT, CONTENT_PRIMARY, contentApiErrors, contentChanges,
    contentError, contentModal, focusContentError, reviewDraft, reviewErrors, reviewInput,
    type ContentErrors
  } from '#lib/admin/content-helpers.ts';
  import FormField from '#lib/shared/components/FormField.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';

  interface Props {
    item: ReviewAdmin | null;
    onclose: () => void;
    onsaved: (item: ReviewAdmin) => void;
  }

  let { item, onclose, onsaved }: Props = $props();
  // The editor is keyed by the route; keep an independent draft until save.
  const baseline = untrack(() => reviewDraft(item ?? undefined));
  let draft = $state({ ...baseline });
  let errors = $state<ContentErrors>({});
  let errorMessage = $state('');
  let saving = $state(false);
  let form: HTMLFormElement | undefined = $state();
  const dirty = $derived(JSON.stringify(draft) !== JSON.stringify(baseline));

  function close(): void {
    if (saving) return;
    if (dirty && !window.confirm('Tutup form dan buang perubahan testimoni yang belum disimpan?')) return;
    onclose();
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (saving) return;
    errors = reviewErrors(draft);
    errorMessage = '';
    if (Object.keys(errors).length) {
      errorMessage = 'Periksa isian yang ditandai sebelum menyimpan.';
      focusContentError(form);
      return;
    }
    const input = reviewInput(draft);
    const patch = contentChanges(input, draft, baseline);
    if (item && !Object.keys(patch).length) { onclose(); return; }
    saving = true;
    try {
      const saved = item ? await updateAdminReview(item.id, patch) : await createAdminReview(input);
      onsaved(saved);
      onclose();
    } catch (error) {
      errors = contentApiErrors(error);
      errorMessage = contentError(error);
      focusContentError(form);
    } finally {
      saving = false;
    }
  }
</script>

<dialog use:contentModal aria-labelledby="review-content-title" aria-busy={saving} oncancel={(event) => { event.preventDefault(); close(); }} class="fixed inset-0 z-50 m-0 h-dvh max-h-none w-full max-w-none border-0 bg-transparent p-3 text-foreground backdrop:bg-primary/30 backdrop:backdrop-blur-sm sm:p-6">
  <div class="mx-auto flex max-h-full w-full max-w-2xl flex-col overflow-hidden rounded-3xl border border-border bg-card shadow-2xl">
    <header class="flex shrink-0 items-start justify-between gap-3 border-b border-border p-5 sm:p-6">
      <div class="min-w-0">
        <p class="text-xs font-bold uppercase tracking-[0.15em] text-secondary-strong">Moderasi testimoni</p>
        <h2 id="review-content-title" data-dialog-heading tabindex="-1" class="mt-1 break-words text-2xl font-bold tracking-tight outline-none">{item ? 'Edit testimoni' : 'Tambah testimoni'}</h2>
      </div>
      <button type="button" onclick={close} disabled={saving} aria-label="Tutup form testimoni" class={`${CONTENT_BUTTON} size-11 shrink-0 p-0`}><X size={18} aria-hidden="true" /></button>
    </header>

    <form bind:this={form} onsubmit={save} novalidate class="min-h-0 overflow-y-auto p-5 sm:p-6">
      {#if errorMessage}<ErrorBanner title="Testimoni belum tersimpan" message={errorMessage} class="mb-5" />{/if}
      <fieldset disabled={saving} class="grid min-w-0 gap-5 sm:grid-cols-2">
        <legend class="sr-only">Isi testimoni</legend>
        <FormField id="review-author" label="Nama penulis" required error={errors.author_name}>
          {#snippet children({ inputId, describedBy, invalid })}<input id={inputId} name="author_name" bind:value={draft.author_name} required aria-describedby={describedBy} aria-invalid={invalid} class={CONTENT_INPUT} />{/snippet}
        </FormField>
        <FormField id="review-school" label="Asal sekolah" error={errors.author_school} hint="Opsional. Kosongkan untuk menghapus asal sekolah.">
          {#snippet children({ inputId, describedBy, invalid })}<input id={inputId} name="author_school" bind:value={draft.author_school} aria-describedby={describedBy} aria-invalid={invalid} class={CONTENT_INPUT} />{/snippet}
        </FormField>
        <FormField id="review-user" label="ID pengguna" error={errors.user_id} hint="Opsional. Kosongkan agar tidak terhubung ke akun pengguna.">
          {#snippet children({ inputId, describedBy, invalid })}<input id={inputId} name="user_id" inputmode="numeric" bind:value={draft.user_id} aria-describedby={describedBy} aria-invalid={invalid} class={CONTENT_INPUT} />{/snippet}
        </FormField>
        <FormField id="review-rating" label="Rating" required error={errors.rating}>
          {#snippet children({ inputId, describedBy, invalid })}<select id={inputId} name="rating" bind:value={draft.rating} required aria-describedby={describedBy} aria-invalid={invalid} class={CONTENT_INPUT}>{#each [1, 2, 3, 4, 5] as rating}<option value={String(rating)}>{rating} dari 5</option>{/each}</select>{/snippet}
        </FormField>
        <FormField id="review-content" label="Isi testimoni" required error={errors.content} hint="Teks biasa, tanpa pemformatan HTML." class="sm:col-span-2">
          {#snippet children({ inputId, describedBy, invalid })}<textarea id={inputId} name="content" bind:value={draft.content} rows="6" required aria-describedby={describedBy} aria-invalid={invalid} class={`${CONTENT_INPUT} resize-y`}></textarea>{/snippet}
        </FormField>
        <label class="flex min-h-11 cursor-pointer items-start gap-3 rounded-2xl border border-border bg-surface/50 p-4 sm:col-span-2">
          <input name="is_published" type="checkbox" bind:checked={draft.is_published} class="mt-1 size-5 shrink-0 accent-primary" />
          <span><span class="block font-semibold">Tampilkan di halaman publik</span><span class="mt-1 block text-sm leading-relaxed text-muted-foreground">{draft.is_published ? 'Testimoni akan terlihat oleh pengunjung setelah disimpan.' : 'Testimoni belum dipublikasikan dan hanya terlihat di admin.'}</span></span>
        </label>
      </fieldset>
      <footer class="mt-6 flex flex-col-reverse gap-3 border-t border-border pt-5 sm:flex-row sm:justify-end">
        <button type="button" onclick={close} disabled={saving} class={CONTENT_BUTTON}>Batal</button>
        <button type="submit" disabled={saving} class={CONTENT_PRIMARY}>{#if saving}<LoaderCircle size={17} class="animate-spin" aria-hidden="true" />{:else}<Check size={17} aria-hidden="true" />{/if}{saving ? 'Menyimpan…' : 'Simpan testimoni'}</button>
      </footer>
    </form>
  </div>
</dialog>
