<script lang="ts">
  import { goto, invalidateAll } from '$app/navigation';
  import { navigating } from '$app/state';
  import { Package, Plus } from 'lucide-svelte';
  import { createAssessmentPackage, deleteAssessmentPackage, getAssessmentPackage, listAssessmentTryouts, replaceAssessmentTryouts, updateAssessmentPackage, uploadAssessmentCover } from '#lib/api/endpoints/admin-assessments.ts';
  import type { Page } from '#lib/api/client.ts';
  import type { AssessmentPackage, AssessmentPackageDetail, AssessmentPackageTryout, AssessmentTryout, AssessmentTryoutStatus } from '#lib/api/types/admin-assessments.ts';
  import { assessmentError, packageCreatePayload, packageForm, packageUpdatePayload, resolveAssessmentImage, sameTryoutSet, validateAssessmentImage, validatePackageForm, type FormErrors } from '#lib/admin/assessments/helpers.ts';
  import { API_BASE_URL } from '#lib/api/env.ts';
  import AssessmentDialog from '#lib/admin/assessments/AssessmentDialog.svelte';
  import '#lib/admin/assessments/assessments.css';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import { formatRupiah } from '#lib/shared/format/currency.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let open = $state(false);
  let creating = $state(false);
  let selected = $state<AssessmentPackageDetail | null>(null);
  let detailId = $state<number | null>(null);
  let draft = $state(packageForm());
  let membership = $state<AssessmentPackageTryout[]>([]);
  let detailLoading = $state(false);
  let saving = $state(false);
  let uploading = $state(false);
  let uploadError = $state('');
  let uploadNotice = $state('');
  let brokenImage = $state<string | null>(null);
  let listBusy = $state(false);
  let deletingId = $state<number | null>(null);
  let errorMessage = $state('');
  let relationError = $state('');
  let pageError = $state('');
  let notice = $state('');
  let panelNotice = $state('');
  let errors = $state<FormErrors>({});
  let errorSummary: HTMLDivElement | undefined = $state();
  let bank = $state<Page<AssessmentTryout> | null>(null);
  let bankLoading = $state(false);
  let bankError = $state('');
  let bankPage = $state(1);
  let bankStatus = $state('');
  let appliedBankStatus = '';
  const busy = $derived(detailLoading || saving || bankLoading || uploading);
  const listPending = $derived(listBusy || navigating.to?.url.pathname === '/admin/packages');
  const membershipChanged = $derived(!sameTryoutSet(membership.map((t) => t.id), selected?.tryouts.map((t) => t.id) ?? []));
  const previewUrl = $derived(resolveAssessmentImage(draft.cover_image_url, API_BASE_URL));

  function pageHref(page: number): string {
    const params = new URLSearchParams({ page: String(page), per_page: String(data.query.per_page) });
    if (data.query.status) params.set('status', data.query.status);
    return `/admin/packages?${params}`;
  }
  async function filterList(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const fields = new FormData(event.currentTarget as HTMLFormElement);
    const params = new URLSearchParams({ page: '1', per_page: String(fields.get('per_page')) });
    if (fields.get('status')) params.set('status', String(fields.get('status')));
    listBusy = true;
    try { await goto(`/admin/packages?${params}`); } finally { listBusy = false; }
  }
  function close(): void {
    if (busy) return;
    if ((membershipChanged || (selected && Object.keys(packageUpdatePayload(draft, selected)).length)) && !window.confirm('Tutup panel dan buang perubahan yang belum disimpan?')) return;
    open = false;
  }
  function startCreate(): void {
    creating = true; selected = null; detailId = null; membership = [];
    bank = null; bankError = ''; bankStatus = ''; appliedBankStatus = '';
    draft = packageForm(); errors = {}; errorMessage = ''; relationError = ''; panelNotice = ''; uploadError = ''; uploadNotice = ''; open = true;
  }
  async function showDetail(id: number): Promise<void> {
    creating = false; selected = null; detailId = id; membership = []; errorMessage = ''; relationError = ''; errors = {};
    panelNotice = ''; uploadError = ''; uploadNotice = ''; bank = null; bankError = ''; open = true; detailLoading = true;
    try {
      selected = await getAssessmentPackage(id); draft = packageForm(selected);
      membership = selected.tryouts.map((t) => ({ ...t }));
    } catch (error) { errorMessage = assessmentError(error); }
    finally { detailLoading = false; }
    if (selected) { bankStatus = ''; appliedBankStatus = ''; await loadBank(1); }
  }
  async function saveDetails(event: SubmitEvent): Promise<void> {
    event.preventDefault(); errors = validatePackageForm(draft); errorMessage = ''; panelNotice = '';
    if (Object.keys(errors).length) { queueMicrotask(() => errorSummary?.focus()); return; }
    saving = true;
    try {
      if (creating) {
        const item = await createAssessmentPackage(packageCreatePayload(draft));
        selected = { ...item, tryouts: [] }; creating = false; detailId = item.id; membership = [];
        panelNotice = 'Paket dibuat. Tambahkan tryout melalui pilihan keanggotaan di bawah.';
      } else if (selected) {
        const input = packageUpdatePayload(draft, selected);
        if (!Object.keys(input).length) { panelNotice = 'Tidak ada perubahan detail.'; return; }
        const item = await updateAssessmentPackage(selected.id, input);
        selected = { ...item, tryouts: selected.tryouts }; panelNotice = 'Detail paket berhasil disimpan.';
      }
      if (selected) draft = packageForm(selected);
      await invalidateAll();
    } catch (error) { errorMessage = assessmentError(error); queueMicrotask(() => errorSummary?.focus()); }
    finally { saving = false; }
    if (selected && !bank) await loadBank(1);
  }
  async function uploadCover(event: Event): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    uploadError = validateAssessmentImage(file) ?? ''; uploadNotice = '';
    if (uploadError) { input.value = ''; return; }
    uploading = true;
    try {
      const uploaded = await uploadAssessmentCover(file);
      draft.cover_image_url = uploaded.url;
      errors = { ...errors, cover_image_url: '' };
      uploadNotice = `Gambar terunggah (${uploaded.mime}, ${uploaded.size.toLocaleString('id-ID')} byte). Simpan detail untuk memakai sampul ini.`;
    } catch (error) { uploadError = assessmentError(error); }
    finally { uploading = false; input.value = ''; }
  }
  async function loadBank(page: number): Promise<void> {
    if (bankLoading) return;
    bankLoading = true; bankError = ''; bankPage = page;
    try { bank = await listAssessmentTryouts({ page, per_page: 10, status: (appliedBankStatus || undefined) as AssessmentTryoutStatus | undefined }); }
    catch (error) { bank = null; bankError = assessmentError(error); }
    finally { bankLoading = false; }
  }
  function searchBank(event: SubmitEvent): void { event.preventDefault(); appliedBankStatus = bankStatus; void loadBank(1); }
  function toggleTryout(item: AssessmentPackageTryout): void {
    membership = membership.some((t) => t.id === item.id) ? membership.filter((t) => t.id !== item.id) : [...membership, item];
    relationError = ''; panelNotice = '';
  }
  function clearMembership(): void {
    if (window.confirm('Kosongkan pilihan keanggotaan? Perubahan baru diterapkan setelah menekan Simpan keanggotaan.')) membership = [];
  }
  async function saveMembership(): Promise<void> {
    if (!selected || busy) return;
    relationError = ''; panelNotice = '';
    if (!window.confirm(`Ganti seluruh keanggotaan paket #${selected.id} dengan ${membership.length} tryout?${membership.length === 0 ? ' Semua relasi tryout akan dihapus.' : ' Urutan ditentukan server, bukan urutan pilihan.'}`)) return;
    saving = true;
    try {
      selected = await replaceAssessmentTryouts(selected.id, membership.map((t) => t.id));
      membership = selected.tryouts.map((t) => ({ ...t })); panelNotice = 'Keanggotaan paket berhasil disimpan.';
      await invalidateAll();
    } catch (error) { relationError = assessmentError(error); }
    finally { saving = false; }
  }
  async function removePackage(item: AssessmentPackage): Promise<void> {
    if (!window.confirm(`Hapus paket “${item.name}” (#${item.id})? Paket yang direferensi order atau entitlement tidak dapat dihapus.`)) return;
    deletingId = item.id; pageError = ''; notice = '';
    try { await deleteAssessmentPackage(item.id); notice = `Paket #${item.id} berhasil dihapus.`; await invalidateAll(); }
    catch (error) { pageError = assessmentError(error, 'package'); }
    finally { deletingId = null; }
  }
</script>

<svelte:head><title>Paket | Admin Mahasigma</title><meta name="description" content="Kelola paket dan keanggotaan tryout Mahasigma." /></svelte:head>
{#snippet fieldError(field: string)}{#if errors[field]}<p id={`package-${field}-error`} class="as-error">{errors[field]}</p>{/if}{/snippet}

<div class="assessment-page space-y-6 sm:space-y-8">
  <header class="flex flex-wrap items-start justify-between gap-4"><div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Katalog asesmen</p><h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Paket</h1><p class="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground">Kelola harga, masa akses, dan kumpulan tryout dalam paket.</p></div><button type="button" class="as-primary" disabled={deletingId !== null} onclick={startCreate}><Plus size={18} aria-hidden="true" /> Buat paket</button></header>
  {#if notice}<p role="status" class="as-card border-secondary/40 bg-surface text-sm font-semibold">{notice}</p>{/if}
  {#if listPending}<p role="status" class="text-sm text-muted-foreground">Memuat daftar paket…</p>{/if}
  {#if pageError}<ErrorBanner title="Paket belum terhapus" message={pageError} />{/if}
  <form onsubmit={filterList} class="as-card flex flex-wrap items-end gap-3" aria-label="Filter daftar paket">
    <label class="min-w-0 flex-1"><span class="as-label">Status paket</span><select class="as-input" name="status" value={data.query.status ?? ''}><option value="">Semua status</option><option value="draft">Draft</option><option value="active">Aktif</option><option value="archived">Arsip</option></select></label>
    <label><span class="as-label">Per halaman</span><select class="as-input" name="per_page" value={data.query.per_page}><option value="10">10</option><option value="20">20</option><option value="50">50</option><option value="100">100</option></select></label><button class="as-primary" disabled={listBusy}>{listBusy ? 'Memuat…' : 'Terapkan filter'}</button>
  </form>
  {#if data.errorMessage}<ErrorBanner title="Daftar paket belum dapat dimuat" message={data.errorMessage} /><button type="button" class="as-secondary" onclick={() => invalidateAll()}>Coba lagi</button>
  {:else if data.result}
    <section class="overflow-hidden rounded-3xl border border-border bg-card" aria-label="Daftar paket" aria-busy={listPending}>
      <div class="flex flex-wrap justify-between gap-2 border-b border-border p-5"><h2 class="font-bold">Semua paket</h2><p class="text-sm text-muted-foreground">{data.result.meta.total.toLocaleString('id-ID')} paket</p></div>
      {#if !data.result.data.length}<EmptyState title="Tidak ada paket di halaman ini" description="Buat paket baru atau ubah filter dan halaman untuk melihat paket lain." />
      {:else}<div class="divide-y divide-border">{#each data.result.data as item (item.id)}<article class="flex min-w-0 flex-col gap-4 p-5 lg:flex-row lg:items-center lg:justify-between">
        <div class="flex min-w-0 gap-3"><span class="grid size-10 shrink-0 place-items-center rounded-xl bg-surface"><Package size={20} aria-hidden="true" /></span><div class="min-w-0"><h3 class="font-bold [overflow-wrap:anywhere]">{item.name}</h3><p class="mt-1 text-sm text-muted-foreground [overflow-wrap:anywhere]">#{item.id} · {item.slug}</p><p class="mt-1 text-sm font-semibold tabular-nums">{formatRupiah(item.price)}{#if item.original_price !== null}<span class="ml-2 text-xs font-normal text-muted-foreground line-through">{formatRupiah(item.original_price)}</span>{/if}</p><p class="mt-1 text-xs text-muted-foreground">Durasi akses: {item.duration_days} hari</p></div></div>
        <div class="flex flex-wrap items-center gap-2"><span class="as-badge">{item.status === 'active' ? 'Aktif' : item.status === 'archived' ? 'Arsip' : 'Draft'}</span><button type="button" class="as-secondary" disabled={deletingId !== null} onclick={() => showDetail(item.id)}>Kelola <span class="sr-only">paket #{item.id}</span></button><button type="button" class="as-danger" disabled={deletingId !== null} onclick={() => removePackage(item)}>{deletingId === item.id ? 'Menghapus…' : 'Hapus'}<span class="sr-only"> paket #{item.id}</span></button></div>
      </article>{/each}</div>{/if}
    </section>
    <Pagination page={data.result.meta.page} pageCount={data.result.meta.total_pages} hrefFor={pageHref} label="Paginasi paket" />
    {#if !data.result.data.length && data.query.page > 1}<a class="as-secondary" href={pageHref(1)}>Kembali ke halaman pertama</a>{/if}
  {/if}
</div>

{#if open}
  <AssessmentDialog title={creating ? 'Buat paket' : `Kelola paket #${detailId}`} {busy} onclose={close}>
    {#if detailLoading}<p role="status">Memuat detail paket…</p>
    {:else if !creating && !selected}<ErrorBanner title="Detail tidak dapat dibuka" message={errorMessage} /><button type="button" class="as-secondary mt-4" onclick={() => detailId && showDetail(detailId)}>Coba lagi</button>
    {:else}
      {#if panelNotice}<p role="status" class="mb-5 rounded-2xl bg-surface p-4 text-sm font-semibold">{panelNotice}</p>{/if}
      <form onsubmit={saveDetails} novalidate>
        {#if errorMessage || Object.keys(errors).some((key) => errors[key])}<div bind:this={errorSummary} tabindex="-1" role="alert" class="mb-5 rounded-2xl border border-destructive p-4"><p class="font-bold">Detail belum tersimpan</p>{#if errorMessage}<p class="mt-2 text-sm">{errorMessage}</p>{/if}<ul class="mt-2 text-sm">{#each Object.entries(errors).filter(([, value]) => value) as [field, message]}<li><a class="underline" href={`#package-${field}`}>{message}</a></li>{/each}</ul></div>{/if}
        <fieldset disabled={busy} class="grid gap-4 sm:grid-cols-2">
          <legend class="mb-4 font-bold">Detail paket</legend>
          <label><span class="as-label">Slug *</span><input id="package-slug" class="as-input" bind:value={draft.slug} aria-invalid={!!errors.slug} aria-describedby={errors.slug ? 'package-slug-error' : undefined} required />{@render fieldError('slug')}</label>
          <label><span class="as-label">Nama paket *</span><input id="package-name" class="as-input" bind:value={draft.name} aria-invalid={!!errors.name} aria-describedby={errors.name ? 'package-name-error' : undefined} required />{@render fieldError('name')}</label>
          <label class="sm:col-span-2"><span class="as-label">Deskripsi</span><textarea id="package-description" class="as-input min-h-24" bind:value={draft.description} rows="3"></textarea><span class="as-hint block">Teks biasa. Kosongkan untuk menghapus deskripsi saat menyimpan.</span></label>
          <label><span class="as-label">Harga jual (Rp) *</span><input id="package-price" class="as-input" inputmode="numeric" bind:value={draft.price} aria-invalid={!!errors.price} aria-describedby={errors.price ? 'package-price-error' : undefined} required />{@render fieldError('price')}</label>
          <label><span class="as-label">Harga awal (Rp)</span><input id="package-original_price" class="as-input" inputmode="numeric" bind:value={draft.original_price} aria-invalid={!!errors.original_price} aria-describedby={`package-price-help${errors.original_price ? ' package-original_price-error' : ''}`} /><span id="package-price-help" class="as-hint block">Opsional, minimal sebesar harga jual. Kosongkan untuk menghapus harga awal.</span>{@render fieldError('original_price')}</label>
          <label><span class="as-label">Durasi akses (hari) *</span><input id="package-duration_days" class="as-input" inputmode="numeric" bind:value={draft.duration_days} aria-invalid={!!errors.duration_days} aria-describedby={errors.duration_days ? 'package-duration_days-error' : undefined} required />{@render fieldError('duration_days')}</label>
          <label><span class="as-label">Status *</span><select id="package-status" class="as-input" bind:value={draft.status}><option value="draft">Draft</option><option value="active">Aktif</option><option value="archived">Arsip</option></select><span class="as-hint block">Hanya paket aktif muncul di katalog publik.</span>{@render fieldError('status')}</label>
          <label class="sm:col-span-2"><span class="as-label">URL sampul</span><input id="package-cover_image_url" class="as-input" bind:value={draft.cover_image_url} aria-invalid={!!errors.cover_image_url} aria-describedby="package-cover-help" /><span id="package-cover-help" class="as-hint block">URL HTTP(S) atau /uploads/nama-file. Kosongkan untuk menghapus sampul.</span>{@render fieldError('cover_image_url')}</label>
          <div class="sm:col-span-2 rounded-2xl border border-border p-4">
            <label><span class="as-label">Unggah sampul</span><input type="file" class="as-input" accept="image/jpeg,image/png,image/webp" onchange={uploadCover} aria-describedby="package-upload-help" /></label><p id="package-upload-help" class="as-hint">JPEG, PNG, atau WebP, maksimal 5 MiB. File diunggah langsung; URL baru dipakai setelah detail disimpan.</p>
            {#if uploading}<p role="status" class="mt-3 text-sm">Mengunggah gambar…</p>{/if}
            {#if uploadError}<p role="alert" class="as-error">{uploadError}</p>{/if}
            {#if uploadNotice}<p role="status" class="as-hint">{uploadNotice}</p>{/if}
            {#if previewUrl && brokenImage !== previewUrl}<img src={previewUrl} alt="Pratinjau sampul paket" width="480" height="270" class="mt-4 aspect-video w-full max-w-sm rounded-xl border border-border object-contain" onerror={() => { brokenImage = previewUrl; }} />{:else if previewUrl}<p class="as-hint">Gambar tidak dapat ditampilkan. Periksa URL atau unggah gambar lain.</p>{/if}
          </div>
          <div class="flex flex-wrap justify-end gap-2 border-t border-border pt-4 sm:col-span-2"><button type="submit" class="as-primary">{saving ? 'Menyimpan…' : creating ? 'Simpan paket' : 'Simpan detail'}</button></div>
        </fieldset>
      </form>
      {#if selected}
        <section class="mt-8 border-t border-border pt-6" aria-labelledby="package-tryouts-heading">
          <h3 id="package-tryouts-heading" class="text-xl font-bold">Keanggotaan tryout</h3><p class="as-hint">Keanggotaan adalah set tanpa urutan manual. API mengurutkan judul lalu ID. Draft boleh dipilih, tetapi hanya tryout published yang tampil di katalog publik.</p>
          <div class="mt-4 rounded-2xl bg-surface p-4"><h4 class="text-sm font-bold">Tersimpan · urutan dari server ({selected.tryouts.length})</h4>{#if !selected.tryouts.length}<p class="as-hint">Belum ada tryout dalam paket.</p>{:else}<ul class="mt-2 space-y-2">{#each selected.tryouts as item (item.id)}<li class="text-sm [overflow-wrap:anywhere]">{item.title} · #{item.id} · {item.is_free ? 'Gratis' : 'Berbayar'}</li>{/each}</ul>{/if}</div>
          {#if relationError}<div class="mt-4"><ErrorBanner title="Keanggotaan belum tersimpan" message={relationError} /></div>{/if}
          <fieldset disabled={busy} class="mt-5"><legend class="mb-3 font-bold">Pilihan ({membership.length}) {membershipChanged ? '· belum disimpan' : '· tersimpan'}</legend>
            {#if membership.length}<ul class="mb-4 space-y-2">{#each membership as item (item.id)}<li class="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded-xl border border-border p-3"><span class="min-w-0 text-sm [overflow-wrap:anywhere]">{item.title} · #{item.id}</span><button type="button" class="as-secondary" aria-label={`Lepas tryout #${item.id}`} onclick={() => toggleTryout(item)}>Lepas</button></li>{/each}</ul>{:else}<p class="mb-4 text-sm text-muted-foreground">Tidak ada tryout dipilih.</p>{/if}
            <div class="flex flex-wrap gap-2"><button type="button" class="as-primary" disabled={!membershipChanged} onclick={saveMembership}>{saving ? 'Menyimpan…' : 'Simpan keanggotaan'}</button><button type="button" class="as-danger" disabled={!membership.length} onclick={clearMembership}>Kosongkan pilihan</button></div>
          </fieldset>
          <div class="mt-6 rounded-2xl border border-border p-4"><h4 class="font-bold">Pilih tryout</h4>
            <form onsubmit={searchBank} class="mt-4"><fieldset disabled={busy} class="flex flex-wrap items-end gap-3"><label class="min-w-0 flex-1"><span class="as-label">Status tryout pilihan</span><select class="as-input" bind:value={bankStatus}><option value="">Semua status</option><option value="draft">Draft</option><option value="published">Published</option></select></label><button class="as-secondary">Terapkan pilihan</button></fieldset></form>
            {#if bankLoading}<p role="status" class="mt-4 text-sm">Memuat pilihan tryout…</p>{:else if bankError}<div class="mt-4"><ErrorBanner title="Pilihan belum dimuat" message={bankError} /><button type="button" class="as-secondary mt-3" onclick={() => loadBank(bankPage)}>Coba lagi</button></div>
            {:else if bank}<fieldset disabled={busy} class="mt-4"><legend class="sr-only">Tryout tersedia</legend>{#if !bank.data.length}<p class="text-sm text-muted-foreground">Tidak ada tryout pada halaman ini.</p>{/if}<div class="divide-y divide-border">{#each bank.data as item (item.id)}<label class="flex min-h-16 cursor-pointer items-center gap-3 py-3"><input type="checkbox" checked={membership.some((t) => t.id === item.id)} onchange={() => toggleTryout(item)} aria-label={`Pilih tryout #${item.id}`} /><span class="min-w-0"><span class="block text-sm font-bold [overflow-wrap:anywhere]">{item.title} · #{item.id}</span><span class="as-hint">{item.status} · {item.is_free ? 'Gratis' : 'Berbayar'}</span></span></label>{/each}</div><Pagination page={bank.meta.page} pageCount={bank.meta.total_pages} onChange={loadBank} label="Paginasi pilihan tryout" /></fieldset>{/if}
          </div>
        </section>
      {/if}
    {/if}
  </AssessmentDialog>
{/if}
