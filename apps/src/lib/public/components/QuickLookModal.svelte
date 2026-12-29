<script lang="ts">
  import { ArrowRight, X } from 'lucide-svelte';
  import type { Package } from '#lib/api/types.ts';
  import { PLACEHOLDER_IMAGE, formatAccessDuration, formatRupiah, localPackageImage, resolvePackageImage } from '#lib/public/package-display.ts';

  interface Props {
    product: Package | null;
    onclose: () => void;
  }
  let { product, onclose }: Props = $props();

  let dialogEl: HTMLDialogElement | undefined = $state();
  let triggerEl: HTMLElement | null = null;
  let fallbackStage = $state(0);

  const primarySrc = $derived(product ? resolvePackageImage(product, 0) : PLACEHOLDER_IMAGE);
  const localSrc = $derived(product ? localPackageImage(product, 0) : PLACEHOLDER_IMAGE);
  const imageSrc = $derived(fallbackStage === 0 ? primarySrc : fallbackStage === 1 ? localSrc : PLACEHOLDER_IMAGE);
  const isFree = $derived(product !== null && product.price <= 0);

  $effect(() => {
    const el = dialogEl;
    const current = product;
    if (!el) return;
    if (current && !el.open) {
      const active = document.activeElement;
      triggerEl = active instanceof HTMLElement && active.dataset.quicklookTrigger
        ? active
        : document.querySelector<HTMLElement>(`[data-quicklook-trigger="${current.id}"]`);
      if (typeof el.showModal === 'function') el.showModal();
      else el.setAttribute('open', '');
    } else if (!current && el.open) {
      el.close();
    }
  });

  $effect(() => {
    product?.id;
    fallbackStage = 0;
  });

  function handleImageError() {
    if (fallbackStage === 0 && primarySrc !== localSrc) fallbackStage = 1;
    else if (fallbackStage < 2) fallbackStage = 2;
  }

  function closeDialog() {
    if (dialogEl?.open) dialogEl.close();
  }

  function handleClose() {
    onclose();
    const target = triggerEl;
    triggerEl = null;
    if (target?.isConnected) target.focus();
  }
</script>

<dialog
  bind:this={dialogEl}
  aria-labelledby="quicklook-title"
  class="landing-dialog m-auto w-[calc(100%-2rem)] max-w-4xl overflow-hidden rounded-2xl border border-border bg-card p-0 text-foreground shadow-card backdrop:bg-black/55 backdrop:backdrop-blur-sm"
  onclose={handleClose}
  onclick={(event) => { if (event.target === dialogEl) closeDialog(); }}
>
  {#if product}
    <div class="grid max-h-[90dvh] grid-cols-1 overflow-y-auto lg:grid-cols-2">
      <div class="relative bg-surface p-4 sm:p-6 lg:p-8">
        <div class="relative aspect-square overflow-hidden rounded-2xl bg-surface">
          <img src={imageSrc} alt={product.name} width="800" height="1000" class="h-full w-full object-cover" onerror={handleImageError} />
        </div>
      </div>
      <div class="flex flex-col p-6 sm:p-8">
        <div class="mb-5 flex items-start justify-between gap-4">
          <div>
            <p class="text-label mb-2 text-muted-foreground">Detail paket</p>
            <h2 id="quicklook-title" class="text-2xl font-bold leading-tight text-foreground sm:text-3xl">{product.name}</h2>
          </div>
          <button type="button" onclick={closeDialog} aria-label="Tutup detail paket" class="inline-flex size-11 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors duration-200 hover:bg-surface hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
            <X size={22} aria-hidden="true" />
          </button>
        </div>
        <div class="flex-1 space-y-6">
          {#if product.description}
            <p class="text-base leading-relaxed text-muted-foreground">{product.description}</p>
          {/if}
          <div class="flex flex-wrap items-baseline gap-3">
            <span class="text-2xl font-bold text-foreground">{formatRupiah(product.price)}</span>
            {#if isFree}
              <span
                class="self-center rounded-full bg-accent px-3 py-1 text-xs font-bold text-accent-foreground"
              >
                Gratis
              </span>
            {/if}
            {#if product.original_price !== null && product.original_price > product.price}
              <span class="text-base text-muted-foreground line-through">{formatRupiah(product.original_price)}</span>
            {/if}
          </div>
          <div>
            <h3 class="text-label mb-3 text-muted-foreground">Akses &amp; isi paket</h3>
            <dl class="grid grid-cols-2 gap-4 text-sm">
              <div class="rounded-xl border border-border/70 bg-surface/70 p-4">
                <dt class="mb-1 text-muted-foreground">Masa akses</dt>
                <dd class="font-bold text-foreground">{formatAccessDuration(product.duration_days)}</dd>
              </div>
              <div class="rounded-xl border border-border/70 bg-surface/70 p-4">
                <dt class="mb-1 text-muted-foreground">Tryout</dt>
                <dd class="font-bold text-foreground">{product.tryout_count} tryout</dd>
              </div>
            </dl>
          </div>
        </div>
        <a href={`/shop/${encodeURIComponent(product.slug)}`} class="mt-8 inline-flex min-h-12 w-full items-center justify-center gap-2 rounded-full bg-primary px-6 py-4 text-base font-medium text-primary-foreground transition-[background-color,transform] duration-200 hover:scale-[1.02] hover:bg-primary-hover active:scale-[0.98] active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
          Lihat detail paket <ArrowRight size={18} aria-hidden="true" />
        </a>
      </div>
    </div>
  {/if}
</dialog>

<style>
  .landing-dialog[open] { animation: landing-dialog-in 0.3s var(--ease-main) both; }
  .landing-dialog[open]::backdrop { animation: landing-backdrop-in 0.2s ease-out both; }
  @keyframes landing-dialog-in { from { opacity: 0; transform: scale(0.9); } to { opacity: 1; transform: scale(1); } }
  @keyframes landing-backdrop-in { from { opacity: 0; } to { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) {
    .landing-dialog[open], .landing-dialog[open]::backdrop { animation: none; }
  }
</style>
