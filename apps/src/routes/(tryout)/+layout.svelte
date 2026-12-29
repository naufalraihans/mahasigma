<script lang="ts">
  import ArrowLeft from 'lucide-svelte/icons/arrow-left';
  import { page } from '$app/state';
  import BrandMark from '#lib/shared/components/BrandMark.svelte';
  import { tryoutDetailHref } from '#lib/user/tryout.ts';

  let { children } = $props();
  const slug = $derived(page.params.slug ?? '');
</script>

<div class="min-h-dvh bg-background text-foreground">
  <a
    href="#konten-tryout"
    class="fixed left-4 top-3 z-50 -translate-y-24 rounded-md bg-primary px-4 py-2.5 text-sm font-medium text-primary-foreground transition-transform focus-visible:translate-y-0"
  >
    Lewati ke konten tryout
  </a>
  <header class="border-b border-border bg-surface">
    <div
      class="mx-auto flex min-h-16 w-full max-w-7xl items-center justify-between gap-3 px-4 sm:px-6 lg:px-8"
      style="padding-top: env(safe-area-inset-top); padding-right: max(1rem, env(safe-area-inset-right)); padding-left: max(1rem, env(safe-area-inset-left));"
    >
      <div class="flex min-w-0 items-center gap-3">
        <BrandMark href={tryoutDetailHref(slug)} />
        <span class="hidden h-5 w-px bg-border sm:block" aria-hidden="true"></span>
        <span class="hidden text-xs font-semibold uppercase tracking-[0.16em] text-muted-foreground sm:block">Ruang fokus</span>
      </div>
      <a
        href={tryoutDetailHref(slug)}
        class="inline-flex min-h-11 shrink-0 items-center justify-center gap-2 rounded-xl border border-border bg-surface px-3 text-sm font-semibold text-foreground transition-colors duration-150 hover:bg-muted sm:px-4"
      >
        <ArrowLeft size={16} aria-hidden="true" />
        <span class="hidden sm:inline">Kembali ke detail</span>
        <span class="sm:hidden">Keluar</span>
      </a>
    </div>
  </header>
  <main id="konten-tryout" tabindex="-1" class="min-w-0 outline-none">
    {@render children()}
  </main>
</div>
