<script lang="ts">
  import { browser } from '$app/env';
  import { page } from '$app/state';
  import { tick } from 'svelte';
  import { ArrowUpRight, Menu, X } from 'lucide-svelte';
  import BrandMark from '#lib/shared/components/BrandMark.svelte';
  import MobileNav from './MobileNav.svelte';
  import {
    PUBLIC_NAV_CTA,
    PUBLIC_NAV_LEFT_LINKS,
    PUBLIC_NAV_LOGIN,
    PUBLIC_NAV_REGISTER,
    PUBLIC_NAV_RIGHT_LINKS,
    isNavLinkActive,
    type PublicNavLink
  } from '#lib/public/nav-links.ts';

  let isScrolled = $state(false);
  let menuOpen = $state(false);
  let menuButtonEl: HTMLButtonElement | undefined = $state();

  const pathname = $derived(page.url.pathname || '/');
  // Di landing top, teks nav putih di atas foto hero; halaman public lain top & semua state scroll memakai primary.
  const onDarkTop = $derived(pathname === '/' && !isScrolled);

  $effect(() => {
    if (!browser) return;

    const handleScroll = () => {
      isScrolled = window.scrollY > 20;
    };

    handleScroll();
    window.addEventListener('scroll', handleScroll, { passive: true });
    return () => window.removeEventListener('scroll', handleScroll);
  });

  // Tutup menu saat rute berubah (termasuk tombol back/forward browser).
  $effect(() => {
    void pathname;
    menuOpen = false;
  });

  async function closeMenu(restoreFocus = false) {
    if (!menuOpen) return;
    menuOpen = false;
    if (restoreFocus) {
      await tick();
      menuButtonEl?.focus();
    }
  }

  function toggleMenu() {
    menuOpen = !menuOpen;
  }

  function desktopLinkClass(active: boolean, compact = false): string {
    return `inline-flex min-h-11 items-center whitespace-nowrap rounded-full text-sm font-medium transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 ${
      compact ? 'px-2 xl:px-4' : 'px-3 xl:px-4'
    } ${
      onDarkTop
        ? active
          ? 'bg-white/15 text-white [text-shadow:0_1px_10px_rgba(0,0,0,0.45)] focus-visible:outline-ring-inverse'
          : 'text-white hover:bg-white/15 hover:text-white [text-shadow:0_1px_10px_rgba(0,0,0,0.45)] focus-visible:outline-ring-inverse'
        : active
          ? 'bg-surface text-primary focus-visible:outline-ring'
          : 'text-primary hover:bg-surface/80 hover:text-primary-hover focus-visible:outline-ring'
    }`;
  }

  // Paket Tryout tetap link nav dengan ikon panah; hanya Daftar yang menjadi pill accent agar tidak ramai.
  function desktopCtaClass(active: boolean): string {
    return `inline-flex min-h-11 items-center justify-center gap-1 whitespace-nowrap rounded-full px-2 text-sm font-semibold transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 xl:px-4 ${
      onDarkTop
        ? active
          ? 'bg-white/15 text-white [text-shadow:0_1px_10px_rgba(0,0,0,0.45)] focus-visible:outline-ring-inverse'
          : 'text-white hover:bg-white/15 hover:text-white [text-shadow:0_1px_10px_rgba(0,0,0,0.45)] focus-visible:outline-ring-inverse'
        : active
          ? 'bg-surface text-primary focus-visible:outline-ring'
          : 'text-primary hover:bg-surface/80 hover:text-primary-hover focus-visible:outline-ring'
    }`;
  }

  function loginClass(active: boolean): string {
    const base =
      'inline-flex min-h-11 shrink-0 items-center justify-center whitespace-nowrap rounded-full border px-2.5 text-sm font-semibold transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 xl:px-4';
    if (onDarkTop) {
      return `${base} ${
        active
          ? 'border-white bg-white/25 text-white'
          : 'border-white/60 bg-white/10 text-white hover:border-white/80 hover:bg-white/20'
      } [text-shadow:0_1px_10px_rgba(0,0,0,0.45)] focus-visible:outline-ring-inverse`;
    }
    return `${base} ${
      active
        ? 'border-primary bg-surface text-primary'
        : 'border-primary/25 bg-white/70 text-primary hover:border-primary/40 hover:bg-surface'
    } focus-visible:outline-ring`;
  }

  function registerClass(active: boolean): string {
    return `inline-flex min-h-11 shrink-0 items-center justify-center whitespace-nowrap rounded-full bg-accent px-3 text-sm font-semibold text-accent-foreground shadow-sm transition-[filter] duration-200 hover:brightness-95 active:brightness-90 focus-visible:outline-2 focus-visible:outline-offset-2 xl:px-5 ${
      onDarkTop ? 'focus-visible:outline-ring-inverse' : 'focus-visible:outline-ring'
    } ${active ? (onDarkTop ? 'ring-2 ring-white/80' : 'ring-2 ring-primary/30') : ''}`;
  }

  const ctaActive = $derived(isNavLinkActive(pathname, PUBLIC_NAV_CTA.href));
  const loginActive = $derived(isNavLinkActive(pathname, PUBLIC_NAV_LOGIN.href));
  const registerActive = $derived(isNavLinkActive(pathname, PUBLIC_NAV_REGISTER.href));
  const logoFocusRing = $derived(
    onDarkTop ? 'focus-visible:outline-ring-inverse' : 'focus-visible:outline-ring'
  );
</script>

{#if menuOpen}
  <button
    type="button"
    tabindex="-1"
    aria-label="Tutup menu navigasi"
    class="fixed inset-0 z-40 cursor-default bg-primary/35 backdrop-blur-sm lg:hidden"
    onclick={() => closeMenu(true)}
  ></button>
{/if}

<header
  class={`header-enter fixed inset-x-0 top-0 z-50 border-b transition-[background-color,border-color,box-shadow] duration-300 ${
    isScrolled
      ? 'border-border/70 bg-white/85 shadow-[0_1px_18px_rgba(18,93,114,0.06)] backdrop-blur-xl'
      : 'border-transparent bg-transparent'
  }`}
>
  <div class="container-custom">
    <div class="grid h-12 grid-cols-[1fr_auto_1fr] items-center lg:h-16">
      <div class="flex min-w-0 items-center justify-start lg:justify-end">
        <button
          bind:this={menuButtonEl}
          type="button"
          class={`inline-flex h-11 w-11 items-center justify-center rounded-full transition-[background-color,color] duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 lg:hidden ${
            onDarkTop
              ? 'text-white hover:bg-white/15 focus-visible:outline-ring-inverse [filter:drop-shadow(0_1px_8px_rgba(0,0,0,0.45))]'
              : 'text-primary hover:bg-surface focus-visible:outline-ring'
          }`}
          aria-expanded={menuOpen}
          aria-controls="public-mobile-nav"
          aria-label={menuOpen ? 'Tutup menu navigasi' : 'Buka menu navigasi'}
          onclick={toggleMenu}
        >
          {#if menuOpen}
            <X size={22} aria-hidden="true" />
          {:else}
            <Menu size={22} aria-hidden="true" />
          {/if}
        </button>

        <nav aria-label="Navigasi utama" class="hidden items-center gap-0.5 lg:flex">
          {#each PUBLIC_NAV_LEFT_LINKS as link (link.href)}
            {@const active = isNavLinkActive(pathname, link.href)}
            {@render desktopLink(link, active)}
          {/each}
        </nav>
      </div>

      <div class="flex items-center justify-center">
        <a
          href="/"
          aria-label="Beranda Mahasigma"
          class={`group inline-flex h-full min-h-11 min-w-11 items-center justify-center rounded-xl px-1 focus-visible:outline-2 focus-visible:outline-offset-2 ${logoFocusRing}`}
        >
          <span
            class={`inline-flex h-9 w-9 items-center justify-center rounded-xl backdrop-blur-md transition-[background-color,border-color,box-shadow,transform] duration-300 group-hover:scale-[1.03] lg:h-11 lg:w-11 ${
              isScrolled
                ? 'border border-transparent bg-transparent'
                : 'border border-white/60 bg-white/85 shadow-[0_4px_18px_rgba(0,0,0,0.14)]'
            }`}
          >
            <BrandMark
              variant="full"
              height={28}
              loading="eager"
              alt="Mahasigma"
              class="h-6 w-auto lg:h-7"
            />
          </span>
        </a>
      </div>

      <div class="flex min-w-0 items-center justify-end lg:justify-start">
        <nav aria-label="Navigasi utama kanan" class="hidden items-center gap-0.5 lg:flex">
          {#each PUBLIC_NAV_RIGHT_LINKS as link (link.href)}
            {@const active = isNavLinkActive(pathname, link.href)}
            {@render desktopLink(link, active, true)}
          {/each}

          <a
            href={PUBLIC_NAV_CTA.href}
            aria-current={ctaActive ? 'page' : undefined}
            class={desktopCtaClass(ctaActive)}
          >
            {PUBLIC_NAV_CTA.label}
            <ArrowUpRight size={15} aria-hidden="true" />
          </a>
        </nav>

        <span
          aria-hidden="true"
          class={`mx-1 hidden h-5 w-px lg:block xl:mx-1.5 ${onDarkTop ? 'bg-white/35' : 'bg-border'}`}
        ></span>

        <div class="hidden items-center gap-1 lg:flex xl:gap-1.5">
          <a
            href={PUBLIC_NAV_LOGIN.href}
            aria-current={loginActive ? 'page' : undefined}
            class={loginClass(loginActive)}
          >
            {PUBLIC_NAV_LOGIN.label}
          </a>
          <a
            href={PUBLIC_NAV_REGISTER.href}
            aria-current={registerActive ? 'page' : undefined}
            class={registerClass(registerActive)}
          >
            {PUBLIC_NAV_REGISTER.label}
          </a>
        </div>
      </div>
    </div>
  </div>

  {#if menuOpen}
    <div class="absolute inset-x-0 top-full z-50 lg:hidden">
      <div class="container-custom pt-2">
        <MobileNav {pathname} onClose={closeMenu} />
      </div>
    </div>
  {/if}
</header>

{#snippet desktopLink(link: PublicNavLink, active: boolean, compact = false)}
  <a
    href={link.href}
    aria-current={active ? 'page' : undefined}
    class={desktopLinkClass(active, compact)}
  >
    {link.label}
  </a>
{/snippet}

<style>
  .header-enter {
    animation: header-enter 0.6s var(--ease-main) both;
  }

  @keyframes header-enter {
    from {
      transform: translateY(-100%);
    }
    to {
      transform: translateY(0);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .header-enter {
      animation: none;
    }
  }
</style>
