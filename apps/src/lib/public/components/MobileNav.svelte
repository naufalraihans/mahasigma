<script lang="ts">
  import { ArrowUpRight, X } from 'lucide-svelte';
  import {
    PUBLIC_NAV_CTA,
    PUBLIC_NAV_LINKS,
    PUBLIC_NAV_LOGIN,
    PUBLIC_NAV_REGISTER,
    isNavLinkActive
  } from '#lib/public/nav-links.ts';

  interface Props {
    pathname: string;
    /** restoreFocus=true untuk Escape/tombol tutup/backdrop; false saat link diklik. */
    onClose: (restoreFocus: boolean) => void;
  }

  let { pathname, onClose }: Props = $props();

  const ctaActive = $derived(isNavLinkActive(pathname, PUBLIC_NAV_CTA.href));
  const loginActive = $derived(isNavLinkActive(pathname, PUBLIC_NAV_LOGIN.href));
  const registerActive = $derived(isNavLinkActive(pathname, PUBLIC_NAV_REGISTER.href));

  let panelEl: HTMLElement | undefined = $state();
  let closeButtonEl: HTMLButtonElement | undefined = $state();

  // Fokus awal masuk ke panel saat menu dibuka (komponen hanya ter-mount saat open).
  $effect(() => {
    if (panelEl) closeButtonEl?.focus();
  });

  function handleKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      onClose(true);
      return;
    }

    if (event.key !== 'Tab' || !panelEl) return;

    const focusables = Array.from(
      panelEl.querySelectorAll<HTMLElement>('a[href], button:not([disabled])')
    );
    if (focusables.length === 0) return;

    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (!first || !last) return;

    const active = document.activeElement;
    if (!panelEl.contains(active)) {
      event.preventDefault();
      first.focus();
      return;
    }

    if (event.shiftKey && active === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && active === last) {
      event.preventDefault();
      first.focus();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

<div
  id="public-mobile-nav"
  bind:this={panelEl}
  role="region"
  aria-label="Menu navigasi"
  class="mobile-nav-enter max-h-[calc(100dvh-4.5rem)] overflow-y-auto rounded-2xl border border-border/70 bg-card p-3 text-foreground shadow-card"
>
  <div class="flex items-center justify-between gap-3 px-2 pb-2 pt-1">
    <p class="text-label text-muted-foreground">Menu</p>
    <button
      bind:this={closeButtonEl}
      type="button"
      aria-label="Tutup menu navigasi"
      class="inline-flex h-11 w-11 items-center justify-center rounded-full text-primary transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      onclick={() => onClose(true)}
    >
      <X size={20} aria-hidden="true" />
    </button>
  </div>

  <nav aria-label="Navigasi utama seluler">
    <ul class="space-y-1">
      {#each PUBLIC_NAV_LINKS as link (link.href)}
        {@const active = isNavLinkActive(pathname, link.href)}
        <li>
          <a
            href={link.href}
            aria-current={active ? 'page' : undefined}
            onclick={() => onClose(false)}
            class={`flex min-h-12 items-center rounded-xl px-4 text-base transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
              active
                ? 'bg-surface font-semibold text-primary'
                : 'font-medium text-foreground hover:bg-surface/70'
            }`}
          >
            {link.label}
            {#if active}
              <span class="sr-only"> (halaman aktif)</span>
            {/if}
          </a>
        </li>
      {/each}

      <li>
        <a
          href={PUBLIC_NAV_CTA.href}
          aria-current={ctaActive ? 'page' : undefined}
          onclick={() => onClose(false)}
          class={`flex min-h-12 items-center justify-between gap-2 rounded-xl px-4 text-base transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
            ctaActive
              ? 'bg-surface font-semibold text-primary'
              : 'font-semibold text-primary hover:bg-surface/70'
          }`}
        >
          <span>
            {PUBLIC_NAV_CTA.label}
            {#if ctaActive}
              <span class="sr-only"> (halaman aktif)</span>
            {/if}
          </span>
          <ArrowUpRight size={17} aria-hidden="true" />
        </a>
      </li>
    </ul>
  </nav>

  <div class="mt-3 grid grid-cols-2 gap-2 border-t border-border/70 pt-3">
    <a
      href={PUBLIC_NAV_LOGIN.href}
      aria-current={loginActive ? 'page' : undefined}
      onclick={() => onClose(false)}
      class={`inline-flex min-h-12 items-center justify-center rounded-full border text-base font-semibold transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
        loginActive
          ? 'border-primary bg-surface text-primary'
          : 'border-primary/25 bg-surface/50 text-primary hover:border-primary/40 hover:bg-surface'
      }`}
    >
      {PUBLIC_NAV_LOGIN.label}
      {#if loginActive}
        <span class="sr-only"> (halaman aktif)</span>
      {/if}
    </a>
    <a
      href={PUBLIC_NAV_REGISTER.href}
      aria-current={registerActive ? 'page' : undefined}
      onclick={() => onClose(false)}
      class={`inline-flex min-h-12 items-center justify-center rounded-full bg-accent text-base font-semibold text-accent-foreground shadow-sm transition-[filter] duration-200 hover:brightness-95 active:brightness-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
        registerActive ? 'ring-2 ring-primary/30' : ''
      }`}
    >
      {PUBLIC_NAV_REGISTER.label}
      {#if registerActive}
        <span class="sr-only"> (halaman aktif)</span>
      {/if}
    </a>
  </div>
</div>

<style>
  .mobile-nav-enter {
    animation: mobile-nav-enter 0.22s var(--ease-main) both;
  }

  @keyframes mobile-nav-enter {
    from {
      opacity: 0;
      transform: translateY(-6px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .mobile-nav-enter {
      animation: none;
    }
  }
</style>
