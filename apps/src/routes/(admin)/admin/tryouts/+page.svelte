<script lang="ts">
  import { goto, invalidateAll } from '$app/navigation';
  import { navigating } from '$app/state';
  import { ClipboardList, Plus } from 'lucide-svelte';
  import { createAssessmentTryout, deleteAssessmentTryout } from '#lib/api/endpoints/admin-assessments.ts';
  import type { AssessmentTryout } from '#lib/api/types/admin-assessments.ts';
  import { assessmentError, tryoutCreatePayload, tryoutDurationLabel, tryoutForm, validateTryoutForm, type FormErrors } from '#lib/admin/assessments/helpers.ts';
  import AssessmentDialog from '#lib/admin/assessments/AssessmentDialog.svelte';
  import '#lib/admin/assessments/assessments.css';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let open = $state(false);
  let draft = $state(tryoutForm());
  let saving = $state(false);
  let listBusy = $state(false);
  let deletingId = $state<number | null>(null);
  let errorMessage = $state('');
  let pageError = $state('');
  let notice = $state('');
  let errors = $state<FormErrors>({});
  let errorSummary: HTMLDivElement | undefined = $state();
  const listPending = $derived(listBusy || navigating.to?.url.pathname === '/admin/tryouts');

  function pageHref(page: number): string {
    const query = new URLSearchParams({ page: String(page), per_page: String(data.query.per_page) });
    if (data.query.status) query.set('status', data.query.status);
    return `/admin/tryouts?${query}`;
  }
  async function filterList(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const fields = new FormData(event.currentTarget as HTMLFormElement);
    const params = new URLSearchParams({ page: '1', per_page: String(fields.get('per_page')) });
    if (fields.get('status')) params.set('status', String(fields.get('status')));
    listBusy = true;
    try { await goto(`/admin/tryouts?${params}`); } finally { listBusy = false; }
  }
  function close(): void {
    if (saving) return;
    const initial = tryoutForm();
    const dirty = draft.slug !== initial.slug || draft.title !== initial.title
      || draft.description !== initial.description
      || draft.is_free !== initial.is_free;
    if (dirty && !window.confirm('Tutup panel dan buang perubahan yang belum disimpan?')) return;
    open = false;
  }
  function startCreate(): void {
    draft = tryoutForm(); errors = {}; errorMessage = ''; open = true;
  }
  async function saveDetails(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    errors = validateTryoutForm(draft, 0, true);
    errorMessage = '';
    if (Object.keys(errors).length) { queueMicrotask(() => errorSummary?.focus()); return; }
    saving = true;
    try {
      const item = await createAssessmentTryout(tryoutCreatePayload(draft));
      open = false;
      await goto(`/admin/tryouts/${item.id}`);
    } catch (error) {
      errorMessage = assessmentError(error);
      queueMicrotask(() => errorSummary?.focus());
    } finally { saving = false; }
  }
  async function removeTryout(item: AssessmentTryout): Promise<void> {
    if (!window.confirm(`Hapus tryout “${item.title}” (#${item.id})? Tindakan ini tidak bisa dibatalkan. Tryout dengan attempt atau order tidak dapat dihapus.`)) return;
    deletingId = item.id; pageError = ''; notice = '';
    try { await deleteAssessmentTryout(item.id); notice = `Tryout #${item.id} berhasil dihapus.`; await invalidateAll(); }
    catch (error) { pageError = assessmentError(error, 'tryout'); }
    finally { deletingId = null; }
  }
</script>

<svelte:head><title>Tryout | Admin Mahasigma</title><meta name="description" content="Kelola draft tryout dan soal milik setiap tryout Mahasigma." /></svelte:head>

{#snippet fieldError(field: string)}
  {#if errors[field]}<p id={`tryout-${field}-error`} class="as-error">{errors[field]}</p>{/if}
{/snippet}

<div class="assessment-page space-y-6 sm:space-y-8">
  <header class="flex flex-wrap items-start justify-between gap-4">
    <div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Manajemen asesmen</p><h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Tryout</h1><p class="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground">Buat draft tryout, lalu kelola detail, publikasi, dan soal miliknya dari halaman tryout masing-masing.</p></div>
    <button type="button" class="as-primary" disabled={deletingId !== null} onclick={startCreate}><Plus size={18} aria-hidden="true" /> Buat draft tryout</button>
  </header>
  {#if notice}<p role="status" class="as-card border-secondary/40 bg-surface text-sm font-semibold">{notice}</p>{/if}
  {#if listPending}<p role="status" class="text-sm text-muted-foreground">Memuat daftar tryout…</p>{/if}
  {#if pageError}<ErrorBanner title="Tryout belum terhapus" message={pageError} />{/if}
  <form onsubmit={filterList} class="as-card flex flex-wrap items-end gap-3" aria-label="Filter daftar tryout">
    <label class="min-w-0 flex-1"><span class="as-label">Status tryout</span><select class="as-input" name="status" value={data.query.status ?? ''}><option value="">Semua status</option><option value="draft">Draft</option><option value="published">Published</option></select></label>
    <label><span class="as-label">Per halaman</span><select class="as-input" name="per_page" value={data.query.per_page}><option value="10">10</option><option value="20">20</option><option value="50">50</option><option value="100">100</option></select></label>
    <button class="as-primary" disabled={listBusy}>{listBusy ? 'Memuat…' : 'Terapkan filter'}</button>
  </form>
  {#if data.errorMessage}
    <ErrorBanner title="Daftar tryout belum dapat dimuat" message={data.errorMessage} /><button type="button" class="as-secondary" onclick={() => invalidateAll()}>Coba lagi</button>
  {:else if data.result}
    <section class="overflow-hidden rounded-3xl border border-border bg-card" aria-label="Daftar tryout" aria-busy={listPending}>
      <div class="flex flex-wrap justify-between gap-2 border-b border-border p-5"><h2 class="font-bold">Semua tryout</h2><p class="text-sm text-muted-foreground">{data.result.meta.total.toLocaleString('id-ID')} tryout</p></div>
      {#if !data.result.data.length}<EmptyState title="Tidak ada tryout di halaman ini" description="Buat draft baru atau ubah filter dan halaman untuk melihat tryout lain." />
      {:else}<div class="divide-y divide-border">{#each data.result.data as item (item.id)}
        <article class="flex min-w-0 flex-col gap-4 p-5 lg:flex-row lg:items-center lg:justify-between">
          <div class="flex min-w-0 gap-3"><span class="grid size-10 shrink-0 place-items-center rounded-xl bg-surface"><ClipboardList size={20} aria-hidden="true" /></span><div class="min-w-0"><h3 class="font-bold [overflow-wrap:anywhere]">{item.title}</h3><p class="mt-1 text-sm text-muted-foreground [overflow-wrap:anywhere]">#{item.id} · {item.slug}</p><p class="mt-1 text-xs text-muted-foreground">{tryoutDurationLabel(item.duration_minutes)} · {item.is_free ? 'Gratis' : 'Berbayar'}{#if typeof item.question_count === 'number'} · {item.question_count} soal{/if}</p></div></div>
          <div class="flex flex-wrap items-center gap-2"><span class="as-badge">{item.status}</span><a href={`/admin/tryouts/${item.id}`} class="as-secondary">Kelola <span class="sr-only">tryout #{item.id}</span></a><button type="button" class="as-danger" disabled={deletingId !== null} onclick={() => removeTryout(item)}>{deletingId === item.id ? 'Menghapus…' : 'Hapus'}<span class="sr-only"> tryout #{item.id}</span></button></div>
        </article>
      {/each}</div>{/if}
    </section>
    <Pagination page={data.result.meta.page} pageCount={data.result.meta.total_pages} hrefFor={pageHref} label="Paginasi tryout" />
    {#if !data.result.data.length && data.query.page > 1}<a class="as-secondary" href={pageHref(1)}>Kembali ke halaman pertama</a>{/if}
  {/if}
</div>

{#if open}
  <AssessmentDialog title="Buat draft tryout" busy={saving} onclose={close}>
    <form onsubmit={saveDetails} novalidate>
      {#if errorMessage || Object.keys(errors).length}<div bind:this={errorSummary} tabindex="-1" role="alert" class="mb-5 rounded-2xl border border-destructive p-4"><p class="font-bold">Detail belum tersimpan</p>{#if errorMessage}<p class="mt-2 text-sm">{errorMessage}</p>{/if}<ul class="mt-2 text-sm">{#each Object.entries(errors) as [field, message]}<li><a class="underline" href={`#tryout-${field}`}>{message}</a></li>{/each}</ul></div>{/if}
      <fieldset disabled={saving} class="grid gap-4 sm:grid-cols-2">
        <legend class="mb-4 font-bold">Detail tryout</legend>
        <label><span class="as-label">Slug *</span><input id="tryout-slug" class="as-input" bind:value={draft.slug} aria-invalid={!!errors.slug} aria-describedby={errors.slug ? 'tryout-slug-error' : undefined} required />{@render fieldError('slug')}</label>
        <label><span class="as-label">Judul *</span><input id="tryout-title" class="as-input" bind:value={draft.title} aria-invalid={!!errors.title} aria-describedby={errors.title ? 'tryout-title-error' : undefined} required />{@render fieldError('title')}</label>
        <label class="sm:col-span-2"><span class="as-label">Deskripsi</span><textarea id="tryout-description" class="as-input min-h-24" bind:value={draft.description} rows="3"></textarea><span class="as-hint block">Teks biasa. Kosongkan untuk menghapus deskripsi saat menyimpan.</span></label>
        <p class="as-hint sm:col-span-2">Durasi total dihitung otomatis dari durasi subtes. Atur subtes di halaman detail setelah draft dibuat.</p>
        <label><span class="as-label">Status *</span><select id="tryout-status" class="as-input" value="draft" disabled aria-describedby="tryout-status-help"><option value="draft">Draft</option></select><span id="tryout-status-help" class="as-hint block">Tryout baru selalu draft. Setelah dibuat, Anda akan diarahkan ke halaman tryout untuk menambah soal dan mempublikasikan.</span></label>
        <label class="flex min-h-11 items-center gap-3 sm:col-span-2"><input type="checkbox" bind:checked={draft.is_free} /><span class="text-sm font-semibold">Tryout gratis</span></label>
        <div class="flex flex-wrap justify-end gap-2 border-t border-border pt-4 sm:col-span-2"><button type="submit" class="as-primary">{saving ? 'Menyimpan…' : 'Simpan draft'}</button></div>
      </fieldset>
    </form>
  </AssessmentDialog>
{/if}
