<script lang="ts">
  import { goto } from '$app/navigation';
  import { invalidateAll } from '$app/navigation';
  import { Check, ChevronDown, CircleUserRound, Edit3, LoaderCircle, Search, X } from 'lucide-svelte';
  import { getAdminUser, updateAdminUser } from '#lib/api/endpoints/admin.ts';
  import type { AdminUserSummary } from '#lib/api/types/admin.ts';
  import type { User, UserRole } from '#lib/api/types.ts';
  import { adminErrorMessage, adminQueryString, roleLabel, userStatusLabel } from '#lib/admin/helpers.ts';
  import { formatDate } from '#lib/shared/format/date.ts';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let selectedUser = $state<User | null>(null);
  let editorLoading = $state(false);
  let saving = $state(false);
  let editorError = $state('');
  let notice = $state('');
  let draftRole = $state<UserRole>('user');
  let draftActive = $state(false);
  let searchInput: HTMLInputElement | undefined = $state();
  let editorHeading: HTMLHeadingElement | undefined = $state();
  let returnFocus: HTMLElement | null = null;
  let editorRequest = 0;

  function modal(node: HTMLDialogElement): { destroy(): void } {
    if (!node.open) node.showModal();
    return {
      destroy() {
        if (node.open) node.close();
      }
    };
  }

  const queryBase = $derived({ q: data.query.q, role: data.query.role, is_active: data.query.isActive, per_page: data.query.perPage });
  const pageHref = (page: number) => `/admin/users?${adminQueryString({ ...queryBase, page })}`;

  async function openEditor(user: AdminUserSummary, event: MouseEvent): Promise<void> {
    const request = ++editorRequest;
    returnFocus = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    selectedUser = null;
    editorError = '';
    editorLoading = true;
    try {
      const result = await getAdminUser(user.id);
      if (request !== editorRequest) return;
      selectedUser = result;
      draftRole = selectedUser.role;
      draftActive = selectedUser.is_active;
      queueMicrotask(() => editorHeading?.focus());
    } catch (error) {
      if (request !== editorRequest) return;
      editorError = adminErrorMessage(error);
    } finally {
      if (request === editorRequest) editorLoading = false;
    }
  }

  function closeEditor(): void {
    if (saving) return;
    editorRequest += 1;
    editorLoading = false;
    selectedUser = null;
    editorError = '';
    queueMicrotask(() => returnFocus?.focus());
  }

  async function saveUser(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (!selectedUser || saving) return;
    if (draftRole === selectedUser.role && draftActive === selectedUser.is_active) {
      closeEditor();
      return;
    }
    const actionSummary = [
      draftRole !== selectedUser.role ? `peran menjadi ${roleLabel(draftRole)}` : '',
      draftActive !== selectedUser.is_active ? `status menjadi ${userStatusLabel(draftActive)}` : ''
    ].filter(Boolean).join(' dan ');
    if (!window.confirm(`Simpan perubahan ${selectedUser.name}: ${actionSummary}?`)) return;

    saving = true;
    editorError = '';
    try {
      await updateAdminUser(selectedUser.id, {
        ...(draftRole !== selectedUser.role ? { role: draftRole } : {}),
        ...(draftActive !== selectedUser.is_active ? { is_active: draftActive } : {})
      });
      notice = `Perubahan untuk ${selectedUser.name} berhasil disimpan.`;
      saving = false;
      closeEditor();
      await invalidateAll();
    } catch (error) {
      editorError = adminErrorMessage(error);
    } finally {
      saving = false;
    }
  }

  function submitSearch(event: SubmitEvent): void {
    event.preventDefault();
    const form = event.currentTarget as HTMLFormElement;
    const params = new URLSearchParams();
    const roleValue = (form.elements.namedItem('role') as HTMLSelectElement).value;
    const activeValue = (form.elements.namedItem('is_active') as HTMLSelectElement).value;
    const value = searchInput?.value.trim() ?? '';
    if (value) params.set('q', value);
    if (roleValue) params.set('role', roleValue);
    if (activeValue) params.set('is_active', activeValue);
    params.set('page', '1');
    params.set('per_page', String(data.query.perPage));
    void goto(`/admin/users?${params.toString()}`);
  }
</script>

<svelte:head>
  <title>Pengguna | Admin Mahasigma</title>
  <meta name="description" content="Cari dan kelola akses akun pengguna Mahasigma." />
</svelte:head>

<div class="space-y-6 sm:space-y-8">
  <header>
    <p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Manajemen akun</p>
    <h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Pengguna</h1>
    <p class="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground sm:text-base">Cari pengguna dan kelola peran atau status aktifnya.</p>
  </header>

  {#if notice}
    <div role="status" class="flex items-start justify-between gap-3 rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold">
      <span>{notice}</span>
      <button type="button" aria-label="Tutup pemberitahuan" onclick={() => (notice = '')} class="grid size-7 shrink-0 place-items-center rounded-lg hover:bg-card"><X size={15} aria-hidden="true" /></button>
    </div>
  {/if}

  <form onsubmit={submitSearch} class="grid gap-3 rounded-3xl border border-border bg-card p-4 sm:grid-cols-[minmax(200px,1fr)_160px_160px_auto] sm:items-end sm:p-5">
    <label class="block min-w-0">
      <span class="mb-2 block text-sm font-semibold">Cari pengguna</span>
      <span class="relative block">
        <Search size={17} class="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
        <input bind:this={searchInput} name="q" type="search" value={data.query.q ?? ''} placeholder="Nama atau email" autocomplete="off" class="min-h-11 w-full min-w-0 rounded-xl border border-border bg-background pl-10 pr-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15" />
      </span>
    </label>
    <label class="block min-w-0">
      <span class="mb-2 block text-sm font-semibold">Peran</span>
      <span class="relative block">
        <select name="role" value={data.query.role ?? ''} class="min-h-11 w-full appearance-none rounded-xl border border-border bg-background px-3 pr-9 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15">
          <option value="">Semua peran</option><option value="user">Pengguna</option><option value="admin">Admin</option>
        </select>
        <ChevronDown size={16} class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
      </span>
    </label>
    <label class="block min-w-0">
      <span class="mb-2 block text-sm font-semibold">Status akun</span>
      <span class="relative block">
        <select name="is_active" value={data.query.isActive === undefined ? '' : String(data.query.isActive)} class="min-h-11 w-full appearance-none rounded-xl border border-border bg-background px-3 pr-9 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15">
          <option value="">Semua status</option><option value="true">Aktif</option><option value="false">Nonaktif</option>
        </select>
        <ChevronDown size={16} class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
      </span>
    </label>
    <button type="submit" class="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-primary px-4 text-sm font-bold text-primary-foreground hover:bg-primary-hover">
      <Search size={16} aria-hidden="true" /> Cari
    </button>
  </form>

  {#if data.errorMessage}
    <ErrorBanner title="Daftar pengguna belum dapat dimuat" message={data.errorMessage} />
  {:else if data.result}
    {#if data.result.data.length === 0}
      <EmptyState title={data.query.q || data.query.role || data.query.isActive !== undefined ? 'Tidak ada pengguna yang cocok' : 'Belum ada pengguna'} description={data.query.q || data.query.role || data.query.isActive !== undefined ? 'Ubah kata kunci atau filter untuk melihat hasil lain.' : 'Pengguna akan muncul di sini setelah akun terdaftar.'} />
    {:else}
      <section class="overflow-hidden rounded-3xl border border-border bg-card" aria-label="Daftar pengguna">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-4 sm:px-5">
          <h2 class="font-bold">Hasil pengguna</h2>
          <p class="text-sm text-muted-foreground">{data.result.meta.total.toLocaleString('id-ID')} akun</p>
        </div>
        <div class="divide-y divide-border">
          {#each data.result.data as user (user.id)}
            <article class="flex min-w-0 flex-col gap-3 px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-5">
              <div class="flex min-w-0 items-start gap-3">
                <span class="grid size-10 shrink-0 place-items-center rounded-xl bg-surface text-primary"><CircleUserRound size={19} aria-hidden="true" /></span>
                <div class="min-w-0">
                  <h3 class="truncate text-sm font-bold sm:text-base" title={user.name}>{user.name}</h3>
                  <p class="break-all text-sm text-muted-foreground">{user.email}</p>
                  <p class="mt-1 text-xs text-muted-foreground">ID #{user.id} · Bergabung {formatDate(user.created_at)} · {user.email_verified_at ? 'Email terverifikasi' : 'Email belum terverifikasi'}</p>
                </div>
              </div>
              <div class="flex flex-wrap items-center gap-2 pl-[52px] sm:pl-0">
                <span class={`rounded-full px-2.5 py-1 text-xs font-bold ${user.role === 'admin' ? 'bg-primary/10 text-primary' : 'bg-surface text-secondary-strong'}`}>{roleLabel(user.role)}</span>
                <span class={`rounded-full px-2.5 py-1 text-xs font-bold ${user.is_active ? 'bg-emerald-50 text-emerald-800' : 'bg-amber-50 text-amber-800'}`}>{userStatusLabel(user.is_active)}</span>
                <button type="button" onclick={(event) => openEditor(user, event)} class="ml-auto inline-flex min-h-10 items-center justify-center gap-2 rounded-xl border border-border px-3 text-sm font-semibold hover:bg-surface sm:ml-1">
                  <Edit3 size={15} aria-hidden="true" /> Kelola
                </button>
              </div>
            </article>
          {/each}
        </div>
      </section>
      <Pagination page={data.result.meta.page} pageCount={data.result.meta.total_pages} hrefFor={pageHref} label="Paginasi pengguna" />
    {/if}
  {/if}
</div>

{#if editorLoading || selectedUser || editorError}
    <dialog use:modal aria-labelledby="user-editor-title" oncancel={(event) => { event.preventDefault(); closeEditor(); }} onclick={(event) => { if (event.target === event.currentTarget && !editorLoading) closeEditor(); }} class="fixed inset-0 z-50 m-0 grid h-[100dvh] max-h-none w-full max-w-none place-items-end border-0 bg-transparent p-0 text-foreground backdrop:bg-primary/30 backdrop:backdrop-blur-sm sm:place-items-center sm:p-5">
    <div class="max-h-[92dvh] w-full max-w-xl overflow-y-auto rounded-t-3xl border border-border bg-card p-5 shadow-2xl sm:rounded-3xl sm:p-7">
      <div class="flex items-start justify-between gap-4">
        <div class="min-w-0">
          <p class="text-xs font-bold uppercase tracking-[0.15em] text-secondary-strong">Detail akun</p>
          <h2 id="user-editor-title" bind:this={editorHeading} tabindex="-1" class="mt-1 break-words text-2xl font-bold tracking-tight">{selectedUser?.name ?? (editorLoading ? 'Memuat pengguna' : 'Pengguna')}</h2>
        </div>
        <button type="button" onclick={closeEditor} aria-label="Tutup detail pengguna" class="grid size-10 shrink-0 place-items-center rounded-xl border border-border hover:bg-surface"><X size={18} aria-hidden="true" /></button>
      </div>
      {#if editorLoading}
        <p role="status" class="mt-8 flex items-center gap-3 text-sm text-muted-foreground"><LoaderCircle size={18} class="animate-spin" aria-hidden="true" /> Memuat detail akun…</p>
      {:else if editorError && !selectedUser}
        <ErrorBanner title="Detail tidak dapat dibuka" message={editorError} class="mt-5" />
      {:else if selectedUser}
        <p class="mt-3 break-all text-sm text-muted-foreground">{selectedUser.email}</p>
        <p class="mt-2 text-xs leading-relaxed text-muted-foreground">ID #{selectedUser.id} · Bergabung {formatDate(selectedUser.created_at)} · Diperbarui {formatDate(selectedUser.updated_at)}</p>
        <form onsubmit={saveUser} class="mt-6 space-y-5">
          <label class="block">
            <span class="mb-2 block text-sm font-semibold">Peran akun</span>
            <select bind:value={draftRole} class="min-h-11 w-full rounded-xl border border-border bg-background px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/15">
              <option value="user">Pengguna</option><option value="admin">Admin</option>
            </select>
          </label>
          <label class="flex cursor-pointer items-start gap-3 rounded-2xl border border-border p-4">
            <input type="checkbox" bind:checked={draftActive} class="mt-0.5 size-4 accent-primary" />
            <span><span class="block text-sm font-bold">Akun aktif</span><span class="mt-1 block text-xs leading-relaxed text-muted-foreground">Nonaktifkan akses akun tanpa mengubah data pengguna.</span></span>
          </label>
          {#if editorError}<ErrorBanner title="Perubahan belum tersimpan" message={editorError} />{/if}
          <div class="flex flex-col-reverse gap-2 border-t border-border pt-4 sm:flex-row sm:justify-end">
            <button type="button" onclick={closeEditor} class="min-h-11 rounded-xl border border-border px-4 text-sm font-semibold hover:bg-surface">Batal</button>
            <button type="submit" disabled={saving} class="inline-flex min-h-11 items-center justify-center gap-2 rounded-xl bg-primary px-4 text-sm font-bold text-primary-foreground hover:bg-primary-hover disabled:cursor-wait disabled:opacity-60">
              {#if saving}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{/if}
              <Check size={16} aria-hidden="true" /> Simpan perubahan
            </button>
          </div>
        </form>
      {/if}
    </div>
    </dialog>
{/if}
