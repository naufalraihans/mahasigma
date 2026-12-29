<script lang="ts">
  import type { Snippet } from 'svelte';
  import { navigating, page } from '$app/state';
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { setUnauthorizedHandler } from '#lib/api/client.ts';
  import { logout } from '#lib/api/endpoints/auth.ts';
  import { ApiError } from '#lib/api/errors.ts';
  import type { User } from '#lib/api/types.ts';
  import { adminLoginRedirectUrl, isLocalAdminHost, PUBLIC_HOST } from '#lib/admin/access.ts';
  import { adminErrorMessage } from '#lib/admin/helpers.ts';
  import { ADMIN_NAV_ITEMS, adminNavKey } from '#lib/admin/nav.ts';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import { reset } from '#lib/stores/session.svelte.ts';
  import {
    BookOpen,
    BookOpenCheck,
    ChartNoAxesCombined,
    ChevronDown,
    ClipboardList,
    CreditCard,
    FileText,
    GraduationCap,
    LoaderCircle,
    LogOut,
    MessageSquare,
    Newspaper,
    Package,
    ShieldCheck,
    Users
  } from 'lucide-svelte';

  interface Props {
    user: User;
    children: Snippet;
  }

  let { user, children }: Props = $props();
  let logoutBusy = $state(false);
  let logoutError = $state('');
  let mobileMenuOpen = $state(false);

  onMount(() => {
    setUnauthorizedHandler(() => {
      reset();
      const target = adminLoginRedirectUrl(window.location.hostname, window.location.pathname, window.location.search);
      if (isLocalAdminHost(window.location.hostname)) void goto(target, { replace: true });
      else window.location.assign(target);
    });
    return () => setUnauthorizedHandler(null);
  });

  const icons = {
    dashboard: ChartNoAxesCombined,
    users: Users,
    orders: CreditCard,
    entitlements: BookOpenCheck,
    kampus: GraduationCap,
    reviews: MessageSquare,
    tryouts: ClipboardList,
    packages: Package,
    lessons: BookOpen,
    blog: Newspaper,
    'pdf-tools': FileText
  };
  const navItems = ADMIN_NAV_ITEMS.map((item) => ({ ...item, icon: icons[item.key] }));
  const activeKey = $derived(adminNavKey(page.url.pathname));
  const activeLabel = $derived(navItems.find((item) => item.key === activeKey)?.label ?? 'Navigasi admin');

  async function handleLogout(): Promise<void> {
    if (logoutBusy) return;
    logoutBusy = true;
    logoutError = '';
    try {
      await logout();
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) {
        logoutError = adminErrorMessage(error);
        logoutBusy = false;
        return;
      }
    }
    reset();
    const target = isLocalAdminHost(window.location.hostname)
      ? '/login'
      : `https://${PUBLIC_HOST}/login`;
    window.location.assign(target);
  }
</script>

<svelte:head><meta name="robots" content="noindex, nofollow" /></svelte:head>

<div class="min-h-screen bg-background lg:grid lg:grid-cols-[252px_minmax(0,1fr)]">
  <a href="#admin-main" class="sr-only fixed left-4 top-4 z-50 rounded-xl bg-primary px-4 py-3 font-semibold text-primary-foreground focus:not-sr-only">Lewati ke konten utama</a>
  <aside class="hidden border-r border-border bg-card lg:sticky lg:top-0 lg:flex lg:h-screen lg:flex-col">
    <a href="/admin" class="flex min-h-20 shrink-0 items-center gap-3 border-b border-border px-6" aria-label="Mahasigma Admin, beranda">
      <span class="grid size-10 place-items-center rounded-2xl bg-primary text-primary-foreground">
        <ShieldCheck size={21} aria-hidden="true" />
      </span>
      <span class="min-w-0">
        <span class="block text-sm font-bold tracking-tight">Mahasigma</span>
        <span class="mt-0.5 block text-xs font-medium text-muted-foreground">Ruang admin</span>
      </span>
    </a>

    <div class="min-h-0 overflow-y-auto px-4 pb-5 pt-7">
      <p class="px-3 text-[11px] font-bold uppercase tracking-[0.16em] text-muted-foreground">Manajemen</p>
      <nav aria-label="Navigasi admin" class="mt-3 space-y-1">
        {#each navItems as item (item.key)}
          {@const Icon = item.icon}
          <a
            href={item.href}
            aria-current={activeKey === item.key ? 'page' : undefined}
            class={`flex min-h-11 items-center gap-3 rounded-xl px-3 text-sm font-semibold transition-colors ${activeKey === item.key ? 'bg-primary text-primary-foreground shadow-sm' : 'text-muted-foreground hover:bg-surface hover:text-foreground'}`}
          >
            <Icon size={18} aria-hidden="true" />
            <span>{item.label}</span>
          </a>
        {/each}
      </nav>
    </div>

    <div class="mt-auto shrink-0 p-4">
      <div class="rounded-2xl border border-border bg-background p-3.5">
        <p class="truncate text-sm font-bold" title={user.name}>{user.name}</p>
        <p class="mt-1 truncate text-xs text-muted-foreground" title={user.email}>{user.email}</p>
        <button
          type="button"
          onclick={handleLogout}
          disabled={logoutBusy}
          class="mt-4 inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-xl border border-border bg-card px-3 text-sm font-semibold transition-colors hover:border-destructive/30 hover:bg-destructive/5 hover:text-destructive disabled:cursor-wait disabled:opacity-60"
        >
          {#if logoutBusy}<LoaderCircle size={16} class="motion-safe:animate-spin" aria-hidden="true" />{:else}<LogOut size={16} aria-hidden="true" />{/if}
          {logoutBusy ? 'Keluar…' : 'Keluar'}
        </button>
      </div>
    </div>
  </aside>

  <div class="min-w-0">
    <header class="border-b border-border bg-card lg:hidden">
      <div class="flex min-h-16 items-center justify-between gap-3 px-4 sm:px-6">
        <a href="/admin" class="flex min-w-0 items-center gap-2.5" aria-label="Mahasigma Admin, beranda">
          <span class="grid size-9 shrink-0 place-items-center rounded-xl bg-primary text-primary-foreground">
            <ShieldCheck size={19} aria-hidden="true" />
          </span>
          <span class="min-w-0">
            <span class="block truncate text-sm font-bold">Mahasigma Admin</span>
            <span class="block truncate text-[11px] text-muted-foreground">{user.name}</span>
          </span>
        </a>
        <button
          type="button"
          onclick={handleLogout}
          aria-label="Keluar dari akun admin"
          disabled={logoutBusy}
          class="grid size-11 shrink-0 place-items-center rounded-xl border border-border text-muted-foreground hover:bg-surface hover:text-foreground disabled:opacity-60"
        >
          {#if logoutBusy}<LoaderCircle size={17} class="motion-safe:animate-spin" aria-hidden="true" />{:else}<LogOut size={17} aria-hidden="true" />{/if}
        </button>
      </div>
      <details bind:open={mobileMenuOpen} class="group border-t border-border">
        <summary class="flex min-h-12 cursor-pointer list-none items-center justify-between gap-3 px-4 text-sm font-semibold marker:hidden [&::-webkit-details-marker]:hidden">
          <span class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5"><span class="text-muted-foreground">Navigasi</span><span aria-hidden="true" class="text-border">/</span><span>{activeLabel}</span></span>
          <ChevronDown size={17} class="shrink-0 group-open:rotate-180" aria-hidden="true" />
        </summary>
        <nav aria-label="Navigasi admin" class="grid grid-cols-2 gap-2 px-4 pb-4 sm:grid-cols-3">
          {#each navItems as item (item.key)}
            {@const Icon = item.icon}
            <a
              href={item.href}
              onclick={() => (mobileMenuOpen = false)}
              aria-current={activeKey === item.key ? 'page' : undefined}
              class={`flex min-h-11 min-w-0 items-center gap-2 rounded-xl px-3 text-sm font-semibold ${activeKey === item.key ? 'bg-primary text-primary-foreground' : 'bg-background text-muted-foreground hover:bg-surface hover:text-foreground'}`}
            >
              <Icon size={17} class="shrink-0" aria-hidden="true" />
              <span>{item.label}</span>
            </a>
          {/each}
        </nav>
      </details>
    </header>

    <main id="admin-main" tabindex="-1" class="min-w-0 px-4 py-7 sm:px-6 sm:py-9 xl:px-10">
      <div class="mx-auto w-full max-w-[1440px] min-w-0">
        {#if logoutError}<ErrorBanner title="Belum berhasil keluar" message={logoutError} class="mb-6" />{/if}
        {#if navigating.to}
          <p role="status" class="mb-5 flex items-center gap-2 rounded-xl bg-surface px-4 py-3 text-sm font-semibold"><LoaderCircle size={16} class="motion-safe:animate-spin" aria-hidden="true" /> Memuat data admin…</p>
        {/if}
        {@render children()}
      </div>
    </main>
  </div>
</div>
