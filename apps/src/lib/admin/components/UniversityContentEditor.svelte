<script lang="ts">
  import { onMount } from 'svelte';
  import { Check, Edit3, LoaderCircle, Plus, Trash2, X } from 'lucide-svelte';
  import {
    createAdminMajor, createAdminUniversity, deleteAdminMajor, getAdminUniversity,
    updateAdminMajor, updateAdminUniversity
  } from '#lib/api/endpoints/admin-content.ts';
  import type { MajorAdmin, UniversityAdminDetail } from '#lib/api/types/admin-content.ts';
  import {
    CONTENT_BUTTON, CONTENT_INPUT, CONTENT_PRIMARY, contentApiErrors, contentChanges, contentError,
    contentModal, focusContentError, majorDraft, majorErrors, majorInput,
    universityDraft, universityErrors, universityInput, type ContentErrors
  } from '#lib/admin/content-helpers.ts';
  import { formatPassingGrade } from '#lib/public/catalog-helpers.ts';
  import FormField from '#lib/shared/components/FormField.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';

  interface Props {
    id: number | null;
    onclose: () => void;
    onsaved: (item: UniversityAdminDetail) => void;
  }

  let { id, onclose, onsaved }: Props = $props();
  let item = $state<UniversityAdminDetail | null>(null);
  let draft = $state(universityDraft());
  let loading = $state(false);
  let loadError = $state('');
  let saving = $state(false);
  let errors = $state<ContentErrors>({});
  let errorMessage = $state('');
  let notice = $state('');
  let form: HTMLFormElement | undefined = $state();
  let majorForm: HTMLFormElement | undefined = $state();
  let majorEditorOpen = $state(false);
  let selectedMajor = $state<MajorAdmin | null>(null);
  let majorValues = $state(majorDraft());
  let majorFieldErrors = $state<ContentErrors>({});
  let majorError = $state('');
  let majorSaving = $state(false);
  let removingMajorId = $state<number | null>(null);
  let majorHeading: HTMLHeadingElement | undefined = $state();
  let disposed = false;
  let majorTrigger: HTMLElement | null = null;
  const busy = $derived(saving || majorSaving || removingMajorId !== null);
  const universityDirty = $derived(JSON.stringify(draft) !== JSON.stringify(universityDraft(item ?? undefined)));
  const majorDirty = $derived(majorEditorOpen && JSON.stringify(majorValues) !== JSON.stringify(majorDraft(selectedMajor ?? undefined)));

  const fields = [
    { key: 'name', label: 'Nama kampus', required: true },
    { key: 'slug', label: 'Slug kampus', required: true },
    { key: 'short_name', label: 'Singkatan', required: false },
    { key: 'city', label: 'Kota', required: false },
    { key: 'province', label: 'Provinsi', required: false },
    { key: 'logo_url', label: 'URL logo', required: false },
    { key: 'website_url', label: 'URL situs web', required: false }
  ] as const;

  onMount(() => {
    if (id !== null) void load();
    return () => { disposed = true; };
  });

  async function load(): Promise<void> {
    if (id === null) return;
    loading = true;
    loadError = '';
    try {
      const result = await getAdminUniversity(id);
      if (disposed) return;
      item = result;
      draft = universityDraft(result);
    } catch (error) {
      if (!disposed) loadError = contentError(error);
    } finally {
      if (!disposed) loading = false;
    }
  }

  function close(): void {
    if (busy) return;
    if ((universityDirty || majorDirty) && !window.confirm('Tutup form dan buang perubahan kampus atau program studi yang belum disimpan?')) return;
    onclose();
  }

  async function saveUniversity(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy || loading) return;
    errors = universityErrors(draft);
    errorMessage = '';
    if (Object.keys(errors).length) {
      errorMessage = 'Periksa isian yang ditandai sebelum menyimpan.';
      focusContentError(form);
      return;
    }
    const input = universityInput(draft);
    const patch = contentChanges(input, draft, universityDraft(item ?? undefined));
    if (item && !Object.keys(patch).length) { notice = 'Tidak ada perubahan data kampus.'; return; }
    saving = true;
    try {
      const result = item ? await updateAdminUniversity(item.id, patch) : await createAdminUniversity(input);
      item = result;
      draft = universityDraft(result);
      notice = 'Data kampus berhasil disimpan. Program studi dapat dikelola di bawah.';
      onsaved(result);
    } catch (error) {
      errors = contentApiErrors(error);
      errorMessage = contentError(error, true);
      focusContentError(form);
    } finally { saving = false; }
  }

  function openMajor(major: MajorAdmin | null, event: MouseEvent): void {
    if (majorDirty && !window.confirm('Buang perubahan program studi yang belum disimpan?')) return;
    majorTrigger = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    selectedMajor = major;
    majorValues = majorDraft(major ?? undefined);
    majorFieldErrors = {};
    majorError = '';
    majorEditorOpen = true;
    queueMicrotask(() => majorHeading?.focus());
  }

  function closeMajor(): void {
    if (busy) return;
    if (majorDirty && !window.confirm('Buang perubahan program studi yang belum disimpan?')) return;
    majorEditorOpen = false;
    queueMicrotask(() => majorTrigger?.isConnected && majorTrigger.focus());
  }

  async function refreshMajors(): Promise<void> {
    if (!item) return;
    try {
      const result = await getAdminUniversity(item.id);
      if (!disposed && item) item = { ...item, majors: result.majors };
    } catch (error) {
      majorError = `Perubahan sudah tersimpan, tetapi daftar program studi belum diperbarui. ${contentError(error)}`;
    }
  }

  async function saveMajor(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (!item || busy) return;
    majorFieldErrors = majorErrors(majorValues);
    majorError = '';
    if (Object.keys(majorFieldErrors).length) { focusContentError(majorForm); return; }
    const input = majorInput(majorValues);
    const patch = contentChanges(input, majorValues, majorDraft(selectedMajor ?? undefined));
    if (selectedMajor && !Object.keys(patch).length) { majorEditorOpen = false; return; }
    majorSaving = true;
    try {
      const saved = selectedMajor ? await updateAdminMajor(selectedMajor.id, patch) : await createAdminMajor(item.id, input);
      item = { ...item, majors: selectedMajor ? item.majors.map((major) => major.id === saved.id ? saved : major) : [...item.majors, saved] };
      majorEditorOpen = false;
      notice = `Program studi ${saved.name} berhasil disimpan.`;
      await refreshMajors();
      onsaved(item);
      queueMicrotask(() => majorTrigger?.isConnected && majorTrigger.focus());
    } catch (error) {
      majorFieldErrors = contentApiErrors(error);
      majorError = contentError(error);
      focusContentError(majorForm);
    } finally { majorSaving = false; }
  }

  async function removeMajor(major: MajorAdmin): Promise<void> {
    if (!item || busy || !window.confirm(`Hapus program studi ${major.name}? Tindakan ini tidak dapat dibatalkan.`)) return;
    removingMajorId = major.id;
    majorError = '';
    try {
      await deleteAdminMajor(major.id);
      item = { ...item, majors: item.majors.filter((existing) => existing.id !== major.id) };
      if (selectedMajor?.id === major.id) majorEditorOpen = false;
      notice = `Program studi ${major.name} berhasil dihapus.`;
      await refreshMajors();
      onsaved(item);
    } catch (error) { majorError = contentError(error); }
    finally { removingMajorId = null; }
  }
</script>

<dialog use:contentModal aria-labelledby="university-content-title" aria-busy={busy || loading} oncancel={(event) => { event.preventDefault(); close(); }} class="fixed inset-0 z-50 m-0 h-dvh max-h-none w-full max-w-none border-0 bg-transparent p-3 text-foreground backdrop:bg-primary/30 backdrop:backdrop-blur-sm sm:p-6">
  <div class="mx-auto flex max-h-full w-full max-w-4xl flex-col overflow-hidden rounded-3xl border border-border bg-card shadow-2xl">
    <header class="flex shrink-0 items-start justify-between gap-3 border-b border-border p-5 sm:p-6">
      <div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.15em] text-secondary-strong">Kampus & program studi</p><h2 id="university-content-title" data-dialog-heading tabindex="-1" class="mt-1 break-words text-2xl font-bold tracking-tight outline-none">{id !== null || item ? 'Kelola kampus' : 'Tambah kampus'}</h2><p class="mt-1 break-words text-sm text-muted-foreground">{item?.name ?? 'Lengkapi profil kampus sesuai data yang tersedia.'}</p></div>
      <button type="button" onclick={close} disabled={busy} aria-label="Tutup form kampus" class={`${CONTENT_BUTTON} size-11 shrink-0 p-0`}><X size={18} aria-hidden="true" /></button>
    </header>

    <div class="min-h-0 overflow-y-auto p-5 sm:p-6">
      {#if loading}
        <p role="status" class="flex items-center gap-3 py-8 text-muted-foreground"><LoaderCircle size={20} class="animate-spin" aria-hidden="true" />Memuat detail kampus…</p>
      {:else if loadError}
        <ErrorBanner title="Detail kampus belum dapat dimuat" message={loadError} /><button type="button" onclick={() => void load()} class={`${CONTENT_BUTTON} mt-4`}>Coba lagi</button>
      {:else}
        {#if notice}<p role="status" class="mb-5 break-words rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold">{notice}</p>{/if}
        <form bind:this={form} onsubmit={saveUniversity} novalidate>
          {#if errorMessage}<ErrorBanner title="Data kampus belum tersimpan" message={errorMessage} class="mb-5" />{/if}
          <fieldset disabled={busy} class="grid min-w-0 gap-5 sm:grid-cols-2">
            <legend class="sr-only">Profil kampus</legend>
            {#each fields as field (field.key)}
              <FormField id={`university-${field.key}`} label={field.label} required={field.required} error={errors[field.key]} hint={field.key === 'slug' ? 'Digunakan pada URL halaman kampus. Slug harus unik.' : undefined}>
                {#snippet children({ inputId, describedBy, invalid })}<input id={inputId} name={field.key} bind:value={draft[field.key]} required={field.required} aria-describedby={describedBy} aria-invalid={invalid} class={CONTENT_INPUT} />{/snippet}
              </FormField>
            {/each}
            <FormField id="university-description" label="Deskripsi kampus" error={errors.description} class="sm:col-span-2">
              {#snippet children({ inputId, describedBy, invalid })}<textarea id={inputId} name="description" bind:value={draft.description} rows="4" aria-describedby={describedBy} aria-invalid={invalid} class={`${CONTENT_INPUT} resize-y`}></textarea>{/snippet}
            </FormField>
          </fieldset>
          <p class="mt-4 text-xs leading-relaxed text-muted-foreground">Kolom selain nama dan slug bersifat opsional. Kosongkan kolom yang sudah terisi untuk menghapus nilainya; kolom yang tidak diubah tetap dipertahankan.</p>
          <div class="mt-5 flex justify-end"><button type="submit" disabled={busy} class={CONTENT_PRIMARY}>{#if saving}<LoaderCircle size={17} class="animate-spin" aria-hidden="true" />{:else}<Check size={17} aria-hidden="true" />{/if}{saving ? 'Menyimpan…' : 'Simpan kampus'}</button></div>
        </form>

        <section aria-labelledby="university-majors-title" class="mt-8 border-t border-border pt-6">
          <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"><div><h3 id="university-majors-title" class="text-xl font-bold">Program studi</h3><p class="mt-1 text-sm text-muted-foreground">{item ? `${item.majors.length} program studi pada kampus ini.` : 'Simpan kampus terlebih dahulu untuk menambah program studi.'}</p></div>{#if item}<button type="button" onclick={(event) => openMajor(null, event)} disabled={busy} class={CONTENT_BUTTON}><Plus size={17} aria-hidden="true" />Tambah program studi</button>{/if}</div>
          {#if majorError}<ErrorBanner title="Informasi program studi" message={majorError} class="mt-4" />{/if}

          {#if item && majorEditorOpen}
            <form bind:this={majorForm} onsubmit={saveMajor} novalidate class="mt-5 rounded-2xl border border-primary/20 bg-surface/40 p-4 sm:p-5">
              <h4 bind:this={majorHeading} tabindex="-1" class="mb-5 font-bold outline-none">{selectedMajor ? 'Edit program studi' : 'Tambah program studi'}</h4>
              <fieldset disabled={busy} class="grid min-w-0 gap-5 sm:grid-cols-2"><legend class="sr-only">Data program studi</legend>
                <FormField id="major-name" label="Nama program studi" required error={majorFieldErrors.name}>
                  {#snippet children({ inputId, describedBy, invalid })}<input id={inputId} name="name" bind:value={majorValues.name} required aria-describedby={describedBy} aria-invalid={invalid} class={CONTENT_INPUT} />{/snippet}
                </FormField>
                <FormField id="major-degree" label="Jenjang" required error={majorFieldErrors.degree}>
                  {#snippet children({ inputId, describedBy, invalid })}<select id={inputId} name="degree" bind:value={majorValues.degree} aria-describedby={describedBy} aria-invalid={invalid} class={CONTENT_INPUT}><option value="S1">S1</option><option value="D3">D3</option><option value="D4">D4</option></select>{/snippet}
                </FormField>
                <FormField id="major-grade" label="Passing grade" error={majorFieldErrors.passing_grade} hint="Opsional. Gunakan titik untuk desimal; kosongkan untuk menghapus nilai.">
                  {#snippet children({ inputId, describedBy, invalid })}<input id={inputId} name="passing_grade" inputmode="decimal" bind:value={majorValues.passing_grade} aria-describedby={describedBy} aria-invalid={invalid} class={CONTENT_INPUT} />{/snippet}
                </FormField>
                <FormField id="major-description" label="Deskripsi program studi" error={majorFieldErrors.description}>
                  {#snippet children({ inputId, describedBy, invalid })}<textarea id={inputId} name="description" bind:value={majorValues.description} rows="3" aria-describedby={describedBy} aria-invalid={invalid} class={`${CONTENT_INPUT} resize-y`}></textarea>{/snippet}
                </FormField>
              </fieldset>
              <div class="mt-5 flex flex-col-reverse gap-3 sm:flex-row sm:justify-end"><button type="button" onclick={closeMajor} disabled={busy} class={CONTENT_BUTTON}>Batal program studi</button><button type="submit" disabled={busy} class={CONTENT_PRIMARY}>{#if majorSaving}<LoaderCircle size={17} class="animate-spin" aria-hidden="true" />{:else}<Check size={17} aria-hidden="true" />{/if}{majorSaving ? 'Menyimpan…' : 'Simpan program studi'}</button></div>
            </form>
          {/if}

          {#if item}
            {#if item.majors.length === 0}<p class="mt-5 rounded-2xl border border-dashed border-border p-5 text-sm leading-relaxed text-muted-foreground">Belum ada program studi untuk kampus ini.</p>{:else}
              <ul class="mt-5 divide-y divide-border overflow-hidden rounded-2xl border border-border">
                {#each item.majors as major (major.id)}
                  <li class="min-w-0 p-4"><div class="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between"><div class="min-w-0"><h4 class="break-words font-bold">{major.name}</h4><p class="mt-1 text-sm text-muted-foreground">{major.degree} · {major.passing_grade === null ? 'Passing grade belum diisi' : `Passing grade ${formatPassingGrade(major.passing_grade)}`}</p>{#if major.description}<p class="mt-2 whitespace-pre-wrap break-words text-sm leading-relaxed text-muted-foreground [overflow-wrap:anywhere]">{major.description}</p>{/if}</div><div class="flex shrink-0 flex-wrap gap-2"><button type="button" onclick={(event) => openMajor(major, event)} disabled={busy} aria-label={`Edit program studi ${major.name}`} class={CONTENT_BUTTON}><Edit3 size={16} aria-hidden="true" />Edit</button><button type="button" onclick={() => void removeMajor(major)} disabled={busy} aria-label={`Hapus program studi ${major.name}`} class={`${CONTENT_BUTTON} border-destructive/30 text-destructive hover:bg-destructive/5`}>{#if removingMajorId === major.id}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}<Trash2 size={16} aria-hidden="true" />{/if}Hapus</button></div></div></li>
                {/each}
              </ul>
            {/if}
          {/if}
        </section>
      {/if}
    </div>
    <footer class="shrink-0 border-t border-border p-4 sm:px-6"><button type="button" onclick={close} disabled={busy} class={`${CONTENT_BUTTON} w-full sm:w-auto`}>Selesai</button></footer>
  </div>
</dialog>
