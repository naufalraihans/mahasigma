<script lang="ts">
  import { invalidateAll } from '$app/navigation';
  import { Check, KeyRound, LoaderCircle, Plus, ShieldOff, X } from 'lucide-svelte';
  import { grantAdminEntitlement, revokeAdminEntitlement } from '#lib/api/endpoints/admin.ts';
  import type { Entitlement } from '#lib/api/types.ts';
  import {
    adminErrorMessage,
    adminQueryString,
    entitlementStatusLabel,
    validateAdminEntitlementForm,
    type AdminEntitlementFormValues
  } from '#lib/admin/helpers.ts';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let values = $state<AdminEntitlementFormValues>({ user_id: '', package_id: '' });
  let fieldErrors = $state<Partial<Record<keyof AdminEntitlementFormValues, string>>>({});
  let formError = $state('');
  let notice = $state('');
  let granting = $state(false);
  let revokingId = $state<number | null>(null);
  let userIdInput: HTMLInputElement | undefined = $state();
  let packageIdInput: HTMLInputElement | undefined = $state();

  const queryBase = $derived({ active_only: data.query.activeOnly, per_page: data.query.perPage });
  const pageHref = (page: number) => `/admin/entitlements?${adminQueryString({ ...queryBase, page })}`;

  function updateValue(field: keyof AdminEntitlementFormValues, value: string): void {
    values = { ...values, [field]: value };
    fieldErrors = { ...fieldErrors, [field]: undefined };
    formError = '';
  }

  function focusInvalidField(): void {
    queueMicrotask(() => {
      if (fieldErrors.user_id) userIdInput?.focus();
      else if (fieldErrors.package_id) packageIdInput?.focus();
    });
  }

  async function submitGrant(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (granting) return;
    const validation = validateAdminEntitlementForm(values);
    if (!validation.valid) {
      fieldErrors = validation.errors;
      formError = 'Periksa kembali ID pengguna dan ID paket.';
      focusInvalidField();
      return;
    }
    if (!window.confirm(`Berikan akses paket ${validation.value.package_id} kepada pengguna ${validation.value.user_id}?`)) return;

    granting = true;
    formError = '';
    try {
      await grantAdminEntitlement(validation.value);
      values = { user_id: '', package_id: '' };
      fieldErrors = {};
      notice = `Akses paket #${validation.value.package_id} berhasil diberikan kepada pengguna #${validation.value.user_id}.`;
      await invalidateAll();
    } catch (error) {
      formError = adminErrorMessage(error);
    } finally {
      granting = false;
    }
  }

  async function revoke(entitlement: Entitlement): Promise<void> {
    if (!window.confirm(`Cabut akses entitlement #${entitlement.id} untuk pengguna #${entitlement.user_id}? Tindakan ini tidak dapat dibatalkan dari halaman ini.`)) return;
    revokingId = entitlement.id;
    formError = '';
    try {
      await revokeAdminEntitlement(entitlement.id);
      notice = `Entitlement #${entitlement.id} berhasil dicabut.`;
      await invalidateAll();
    } catch (error) {
      formError = adminErrorMessage(error);
    } finally {
      revokingId = null;
    }
  }
</script>

<svelte:head>
  <title>Akses paket | Admin Mahasigma</title>
  <meta name="description" content="Kelola entitlement atau akses paket pengguna Mahasigma." />
</svelte:head>

<div class="space-y-6 sm:space-y-8">
  <header>
    <p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Akses pengguna</p>
    <h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Akses paket</h1>
    <p class="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground sm:text-base">Lihat akses paket yang tercatat, berikan akses manual, atau cabut entitlement.</p>
  </header>

  {#if notice}
    <div role="status" class="flex items-start justify-between gap-3 rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold"><span>{notice}</span><button type="button" aria-label="Tutup pemberitahuan" onclick={() => (notice = '')} class="grid size-7 shrink-0 place-items-center rounded-lg hover:bg-card"><X size={15} aria-hidden="true" /></button></div>
  {/if}

  <section class="rounded-3xl border border-border bg-card p-4 sm:p-6" aria-labelledby="grant-entitlement-title">
    <div class="flex items-start gap-3">
      <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-surface text-primary"><Plus size={19} aria-hidden="true" /></span>
      <div class="min-w-0"><h2 id="grant-entitlement-title" class="text-lg font-bold">Berikan akses manual</h2><p class="mt-1 text-sm leading-relaxed text-muted-foreground">Masukkan ID pengguna dan ID paket yang sudah ada. Paket, pengguna, dan masa berlaku tidak diubah oleh form ini.</p></div>
    </div>
    <form onsubmit={submitGrant} class="mt-5 grid gap-4 sm:grid-cols-2 sm:items-end">
      <label class="block min-w-0">
        <span class="mb-2 block text-sm font-semibold">ID pengguna <span class="text-destructive" aria-hidden="true">*</span></span>
        <input bind:this={userIdInput} type="number" min="1" step="1" inputmode="numeric" autocomplete="off" required aria-invalid={fieldErrors.user_id ? 'true' : 'false'} aria-describedby={fieldErrors.user_id ? 'grant-user-error' : undefined} value={values.user_id} oninput={(event) => updateValue('user_id', event.currentTarget.value)} class="min-h-11 w-full min-w-0 rounded-xl border border-border bg-background px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15 aria-[invalid=true]:border-destructive" />
        {#if fieldErrors.user_id}<span id="grant-user-error" class="mt-1 block text-xs font-semibold text-destructive">{fieldErrors.user_id}</span>{/if}
      </label>
      <label class="block min-w-0">
        <span class="mb-2 block text-sm font-semibold">ID paket <span class="text-destructive" aria-hidden="true">*</span></span>
        <input bind:this={packageIdInput} type="number" min="1" step="1" inputmode="numeric" autocomplete="off" required aria-invalid={fieldErrors.package_id ? 'true' : 'false'} aria-describedby={fieldErrors.package_id ? 'grant-package-error' : undefined} value={values.package_id} oninput={(event) => updateValue('package_id', event.currentTarget.value)} class="min-h-11 w-full min-w-0 rounded-xl border border-border bg-background px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15 aria-[invalid=true]:border-destructive" />
        {#if fieldErrors.package_id}<span id="grant-package-error" class="mt-1 block text-xs font-semibold text-destructive">{fieldErrors.package_id}</span>{/if}
      </label>
      <p class="text-xs leading-relaxed text-muted-foreground sm:col-span-2">Akses berulang untuk pengguna dan paket yang sama dapat ditolak oleh server. Form hanya mengirim <code class="rounded bg-surface px-1">user_id</code> dan <code class="rounded bg-surface px-1">package_id</code> sesuai kontrak API.</p>
      {#if formError}<ErrorBanner title="Tindakan belum berhasil" message={formError} class="sm:col-span-2" />{/if}
      <div class="sm:col-span-2 sm:flex sm:justify-end">
        <button type="submit" disabled={granting} class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-xl bg-primary px-4 text-sm font-bold text-primary-foreground hover:bg-primary-hover disabled:cursor-wait disabled:opacity-60 sm:w-auto">
          {#if granting}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}<Check size={16} aria-hidden="true" />{/if} Berikan akses
        </button>
      </div>
    </form>
  </section>

  <section class="space-y-4" aria-labelledby="entitlement-list-title">
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div><h2 id="entitlement-list-title" class="text-xl font-bold">Daftar entitlement</h2>{#if data.result}<p class="mt-1 text-sm text-muted-foreground">{data.result.meta.total.toLocaleString('id-ID')} data</p>{/if}</div>
      <form method="GET" action="/admin/entitlements" class="flex items-center gap-2 rounded-xl border border-border bg-card px-3 py-2.5">
        <input type="hidden" name="page" value="1" />
        <input type="hidden" name="per_page" value={data.query.perPage} />
        <label for="active-only" class="text-sm font-semibold">Hanya yang aktif</label>
        <input id="active-only" name="active_only" type="checkbox" value="true" checked={data.query.activeOnly === true} onchange={(event) => event.currentTarget.form?.requestSubmit()} class="size-4 accent-primary" />
      </form>
    </div>

    {#if data.errorMessage}
      <ErrorBanner title="Daftar entitlement belum dapat dimuat" message={data.errorMessage} />
    {:else if data.result}
      {#if data.result.data.length === 0}
        <EmptyState title={data.query.activeOnly ? 'Belum ada akses aktif' : 'Belum ada entitlement'} description={data.query.activeOnly ? 'Tidak ada entitlement aktif yang dikembalikan oleh API.' : 'Akses paket akan muncul setelah pembelian atau pemberian manual.'} />
      {:else}
        <div class="overflow-hidden rounded-3xl border border-border bg-card">
          <div class="divide-y divide-border">
            {#each data.result.data as entitlement (entitlement.id)}
              {@const status = entitlementStatusLabel(entitlement)}
              <article class="flex min-w-0 flex-col gap-4 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5">
                <div class="flex min-w-0 items-start gap-3">
                  <span class={`grid size-10 shrink-0 place-items-center rounded-xl ${status === 'Aktif' ? 'bg-emerald-50 text-emerald-800' : 'bg-surface text-muted-foreground'}`}><KeyRound size={18} aria-hidden="true" /></span>
                  <div class="min-w-0">
                    <h3 class="break-words text-sm font-bold sm:text-base">Entitlement #{entitlement.id}</h3>
                    <p class="mt-0.5 break-words text-sm text-muted-foreground">Pengguna ID {entitlement.user_id} · Paket ID {entitlement.package_id}</p>
                    <p class="mt-1 text-xs text-muted-foreground">Diberikan {formatDateTimeWIB(entitlement.granted_at)} · {entitlement.order_id === null ? 'Diberikan manual' : `Pesanan #${entitlement.order_id}`}</p>
                    <p class="mt-1 text-xs text-muted-foreground">{entitlement.expires_at ? `Berakhir ${formatDateTimeWIB(entitlement.expires_at)}` : 'Tidak memiliki tanggal kedaluwarsa'}</p>
                    {#if entitlement.revoked_at}<p class="mt-1 text-xs font-semibold text-destructive">Dicabut {formatDateTimeWIB(entitlement.revoked_at)}</p>{/if}
                  </div>
                </div>
                <div class="flex items-center justify-between gap-3 pl-[52px] sm:justify-end sm:pl-0">
                  <span class={`rounded-full px-2.5 py-1 text-xs font-bold ${status === 'Aktif' ? 'bg-emerald-50 text-emerald-800' : status === 'Dicabut' ? 'bg-rose-50 text-rose-800' : 'bg-slate-100 text-slate-700'}`}>{status}</span>
                  {#if status === 'Aktif'}
                    <button type="button" disabled={revokingId === entitlement.id} onclick={() => revoke(entitlement)} class="inline-flex min-h-10 items-center justify-center gap-2 rounded-xl border border-destructive/30 px-3 text-sm font-semibold text-destructive hover:bg-destructive/5 disabled:opacity-60">
                      {#if revokingId === entitlement.id}<LoaderCircle size={15} class="animate-spin" aria-hidden="true" />{:else}<ShieldOff size={15} aria-hidden="true" />{/if} Cabut
                    </button>
                  {/if}
                </div>
              </article>
            {/each}
          </div>
        </div>
        <Pagination page={data.result.meta.page} pageCount={data.result.meta.total_pages} hrefFor={pageHref} label="Paginasi entitlement" />
      {/if}
    {/if}
  </section>
</div>
