<script lang="ts">
  import type { Snippet } from 'svelte';
  import {
    LayoutDashboard,
    ListChecks,
    LogOut,
    Menu,
    PanelLeftClose,
    PanelLeftOpen,
    ReceiptText,
    UserRound,
    X
  } from 'lucide-svelte';
  import type { User } from '#lib/api/types.ts';
  import BrandMark from '#lib/shared/components/BrandMark.svelte';
  import { userInitials } from '#lib/user/helpers.ts';
  import {
    readUserNavCollapsed,
    userNavAsideWidthClass,
    userNavToggleLabel,
    writeUserNavCollapsed
  } from '#lib/user/nav-collapse.ts';
  import { USER_NAV_ITEMS, type UserNavKey } from '#lib/user/nav.ts';

  interface Props {
    user: User;
    activeNav: UserNavKey | null;
    onLogout: () => void | Promise<void>;
    children: Snippet;
  }

  let { user, activeNav, onLogout, children }: Props = $props();

  const ICONS = {
    dashboard: LayoutDashboard,
    tryout: ListChecks,
    transaksi: ReceiptText,
    profil: UserRound
  } as const;

  let mobileOpen = $state(false);
  let collapsed = $state(readUserNavCollapsed(browserStorage()));
  let loggingOut = $state(false);
  let menuButton = $state<HTMLButtonElement | undefined>(undefined);
  const initials = $derived(userInitials(user.name));
  const toggleLabel = $derived(userNavToggleLabel(collapsed));

  function browserStorage(): Storage | null {
    try {
      return typeof window === 'undefined' ? null : window.localStorage;
    } catch {
      return null;
    }
  }

  function toggleDesktopNav(): void {
    collapsed = !collapsed;
    writeUserNavCollapsed(collapsed, browserStorage());
  }

  // Tutup panel mobile setiap pindah rute.
  $effect(() => {
    void activeNav;
    mobileOpen = false;
  });

  async function handleLogout(): Promise<void> {
    if (loggingOut) return;
    loggingOut = true;
    try {
      await onLogout();
    } finally {
      loggingOut = false;
    }
  }

  function closeMobile(restoreFocus = false): void {
    if (!mobileOpen) return;
    mobileOpen = false;
    if (restoreFocus) menuButton?.focus();
  }

  function handleKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape' && mobileOpen) closeMobile(true);
  }

  const LOGOUT_CLASS =
    'inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-lg border border-panel-border px-3 py-2 text-sm font-medium text-panel-foreground transition-colors duration-200 hover:bg-panel-raised disabled:cursor-not-allowed disabled:opacity-60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring-inverse';
</script>

<svelte:window onkeydown={handleKeydown} />

{#snippet navLinks(closeOnClick: boolean, compact = false)}
  <ul class="space-y-1">
    {#each USER_NAV_ITEMS as item (item.key)}
      {@const Icon = ICONS[item.key]}
      {@const active = activeNav === item.key}
      <li>
        <a
          href={item.href}
          aria-current={active ? 'page' : undefined}
          title={compact ? item.label : undefined}
          onclick={() => {
            if (closeOnClick) closeMobile();
          }}
          class={`flex min-h-11 w-full items-center rounded-lg border-l-[3px] py-2.5 text-sm transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring-inverse ${
            compact ? 'justify-center px-2' : 'gap-3 px-3'
          } ${
            active
              ? 'border-secondary bg-panel-raised font-bold text-panel-foreground'
              : 'border-transparent font-medium text-panel-muted hover:bg-panel-raised hover:text-panel-foreground'
          }`}
        >
          <Icon size={18} aria-hidden="true" class="shrink-0" />
          <span class={compact ? 'sr-only' : undefined}>{item.label}</span>
        </a>
      </li>
    {/each}
  </ul>
{/snippet}

{#snippet userSummary(compact = false)}
  {#if compact}
    <div class="flex items-center justify-center gap-3" title={`${user.name} (${user.email})`}>
      <span
        class="flex size-10 shrink-0 items-center justify-center rounded-full bg-panel-raised text-sm font-bold text-panel-foreground"
        aria-hidden="true"
      >
        {initials}
      </span>
      <span class="sr-only">{user.name}, {user.email}</span>
    </div>
  {:else}
    <div class="flex min-w-0 items-center gap-3">
      <span
        class="flex size-10 shrink-0 items-center justify-center rounded-full bg-panel-raised text-sm font-bold text-panel-foreground"
        aria-hidden="true"
      >
        {initials}
      </span>
      <div class="min-w-0">
        <p class="truncate text-sm font-bold text-panel-foreground">{user.name}</p>
        <p class="truncate text-xs text-panel-muted">{user.email}</p>
      </div>
    </div>
  {/if}
{/snippet}

<div class="min-h-dvh bg-surface lg:flex">
  <aside
    class={`hidden bg-panel text-panel-foreground lg:sticky lg:top-0 lg:flex lg:h-dvh lg:shrink-0 lg:flex-col lg:transition-[width] lg:duration-200 lg:ease-out motion-reduce:transition-none ${userNavAsideWidthClass(
      collapsed
    )}`}
    data-surface="dark"
    data-collapsed={collapsed ? 'true' : 'false'}
  >
    <div
      class={`flex gap-2 py-6 ${
        collapsed ? 'flex-col items-center px-3' : 'items-center justify-between px-5'
      }`}
    >
      {#if collapsed}
        <a
          href="/"
          aria-label="Beranda Mahasigma"
          title="Beranda Mahasigma"
          class="inline-flex size-11 shrink-0 items-center justify-center rounded-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring-inverse"
        >
          <BrandMark variant="full" height={28} alt="" loading="eager" />
        </a>
      {:else}
        <div class="flex min-w-0 items-center gap-3">
          <BrandMark
            variant="full"
            height={32}
            href="/"
            linkLabel="Beranda Mahasigma"
            loading="eager"
            class="h-8 w-auto"
          />
          <a
            href="/"
            class="rounded-lg text-xl font-bold tracking-tight text-panel-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring-inverse"
          >
            Mahasigma
          </a>
        </div>
      {/if}

      <button
        type="button"
        data-nav-toggle
        class="inline-flex size-11 shrink-0 items-center justify-center rounded-lg text-panel-muted transition-colors duration-200 hover:bg-panel-raised hover:text-panel-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring-inverse"
        aria-label={toggleLabel}
        aria-expanded={!collapsed}
        aria-controls="user-desktop-nav"
        title={toggleLabel}
        onclick={toggleDesktopNav}
      >
        {#if collapsed}
          <PanelLeftOpen size={20} aria-hidden="true" />
        {:else}
          <PanelLeftClose size={20} aria-hidden="true" />
        {/if}
      </button>
    </div>

    <nav
      id="user-desktop-nav"
      aria-label="Navigasi akun"
      class={`flex-1 py-2 ${collapsed ? 'px-2' : 'px-3'}`}
    >
      {@render navLinks(false, collapsed)}
    </nav>

    <div class={`border-t border-panel-border/50 ${collapsed ? 'p-3' : 'p-4'}`}>
      {@render userSummary(collapsed)}
      <button
        type="button"
        data-logout
        class={`mt-4 ${LOGOUT_CLASS}`}
        disabled={loggingOut}
        onclick={handleLogout}
        title={collapsed ? 'Keluar' : undefined}
      >
        <LogOut size={16} aria-hidden="true" class="shrink-0" />
        {#if collapsed}
          <span class="sr-only">{loggingOut ? 'Keluar…' : 'Keluar'}</span>
        {:else}
          {loggingOut ? 'Keluar…' : 'Keluar'}
        {/if}
      </button>
    </div>
  </aside>

  <div class="min-w-0 flex-1">
    <header class="sticky top-0 z-30 border-b border-border bg-card/95 backdrop-blur lg:hidden">
      <div class="flex h-16 items-center justify-between gap-3 px-4 sm:px-6">
        <a
          href="/"
          aria-label="Beranda Mahasigma"
          class="inline-flex min-h-11 items-center gap-2 rounded-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          <BrandMark variant="full" height={28} loading="eager" alt="" class="h-7 w-auto" />
          <span class="text-lg font-bold tracking-tight text-foreground">Mahasigma</span>
        </a>
        <button
          bind:this={menuButton}
          type="button"
          class="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          aria-expanded={mobileOpen}
          aria-controls="user-mobile-nav"
          aria-label={mobileOpen ? 'Tutup menu navigasi' : 'Buka menu navigasi'}
          onclick={() => (mobileOpen = !mobileOpen)}
        >
          {#if mobileOpen}
            <X size={22} aria-hidden="true" />
          {:else}
            <Menu size={22} aria-hidden="true" />
          {/if}
        </button>
      </div>

      {#if mobileOpen}
        <nav
          id="user-mobile-nav"
          aria-label="Navigasi akun"
          class="border-t border-panel-border/40 bg-panel px-4 py-4 text-panel-foreground"
          data-surface="dark"
        >
          {@render navLinks(true)}
          <div class="mt-4 space-y-4 border-t border-panel-border/50 pt-4">
            {@render userSummary()}
            <button
              type="button"
              data-logout
              class={LOGOUT_CLASS}
              disabled={loggingOut}
              onclick={handleLogout}
            >
              <LogOut size={16} aria-hidden="true" />
              {loggingOut ? 'Keluar…' : 'Keluar'}
            </button>
          </div>
        </nav>
      {/if}
    </header>

    <main class="mx-auto w-full max-w-6xl px-4 py-6 sm:px-6 sm:py-8 lg:px-10 lg:py-10">
      {@render children()}
    </main>
  </div>
</div>
