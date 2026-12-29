<script lang="ts">
  import { ArrowUpRight } from 'lucide-svelte';
  import type { Package } from '#lib/api/types.ts';
  import {
    PLACEHOLDER_IMAGE,
    formatAccessDuration,
    formatRupiah,
    localPackageImage,
    resolvePackageImage
  } from '#lib/public/package-display.ts';

  interface Props {
    product: Package;
    index?: number;
    onquicklook: (product: Package) => void;
  }

  let { product, index = 0, onquicklook }: Props = $props();

  let fallbackStage = $state(0);
  const primarySrc = $derived(resolvePackageImage(product, index));
  const localSrc = $derived(localPackageImage(product, index));
  const imageSrc = $derived(
    fallbackStage === 0 ? primarySrc : fallbackStage === 1 ? localSrc : PLACEHOLDER_IMAGE
  );
  const isFree = $derived(product.price <= 0);
  const metaLine = $derived(
    product.tryout_count > 0
      ? `${formatAccessDuration(product.duration_days)} · ${product.tryout_count} tryout`
      : formatAccessDuration(product.duration_days)
  );

  $effect(() => {
    product.id;
    fallbackStage = 0;
  });

  function handleImageError() {
    if (fallbackStage === 0 && primarySrc !== localSrc) {
      fallbackStage = 1;
    } else if (fallbackStage < 2) {
      fallbackStage = 2;
    }
  }
</script>

<article class="group relative overflow-hidden rounded-card bg-card shadow-card">
  {#if isFree}
    <div class="absolute left-4 top-4 z-20">
      <span
        class="rounded-full bg-accent px-3 py-1 text-xs font-bold text-accent-foreground shadow-sm"
      >
        Gratis
      </span>
    </div>
  {/if}

  <div class="relative overflow-hidden" style="aspect-ratio: 25 / 36">
    <img
      src={imageSrc}
      alt={product.name}
      width="800"
      height="1000"
      loading="lazy"
      decoding="async"
      class="card-image h-full w-full object-cover transition-transform duration-300 ease-out group-hover:scale-[1.02]"
      onerror={handleImageError}
    />

    <!-- Overlay ringkas: gradien netral tipis + blur halus di pita bawah, bukan scrim navy penuh. -->
    <div class="pointer-events-none absolute inset-x-0 bottom-0 z-10 text-white">
      <div class="card-blur-soft absolute inset-0" aria-hidden="true"></div>
      <div class="card-blur-strong absolute inset-0" aria-hidden="true"></div>
      <div class="card-gradient absolute inset-0" aria-hidden="true"></div>
      <div class="relative p-3.5 sm:p-4 xl:p-5">
        <h3 class="line-clamp-2 text-base font-semibold leading-snug text-white drop-shadow-sm">
          {product.name}
        </h3>
        <p class="mt-1 text-xs text-white/85 sm:text-[13px]">{metaLine}</p>
        <div class="mt-3 flex items-center justify-between gap-2">
          <span class="text-lg font-bold leading-none text-white sm:text-xl">
            {formatRupiah(product.price)}
          </span>
          <button
            type="button"
            data-quicklook-trigger={product.id}
            onclick={() => onquicklook(product)}
            aria-label={`Lihat detail paket ${product.name}`}
            class="pointer-events-auto inline-flex min-h-11 shrink-0 items-center justify-center gap-1.5 rounded-full bg-white/95 px-4 text-sm font-medium text-primary shadow-sm backdrop-blur-sm transition-[background-color,transform] duration-200 hover:bg-surface active:scale-[0.98] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring-inverse"
          >
            Lihat detail
            <ArrowUpRight size={15} aria-hidden="true" />
          </button>
        </div>
      </div>
    </div>
  </div>
</article>

<style>
  .card-image {
    animation: card-image-in 0.6s ease-out both;
  }

  @keyframes card-image-in {
    from {
      opacity: 0;
    }
    to {
      opacity: 1;
    }
  }

  .card-blur-soft,
  .card-blur-strong {
    -webkit-backdrop-filter: blur(4px);
    backdrop-filter: blur(4px);
  }

  .card-blur-soft {
    -webkit-mask-image: linear-gradient(to top, black 0%, black 55%, transparent 100%);
    mask-image: linear-gradient(to top, black 0%, black 55%, transparent 100%);
  }

  .card-blur-strong {
    -webkit-backdrop-filter: blur(10px);
    backdrop-filter: blur(10px);
    -webkit-mask-image: linear-gradient(to top, black 0%, black 28%, transparent 78%);
    mask-image: linear-gradient(to top, black 0%, black 28%, transparent 78%);
  }

  .card-gradient {
    background: linear-gradient(
      to top,
      rgba(0, 0, 0, 0.6) 0%,
      rgba(0, 0, 0, 0.4) 48%,
      rgba(0, 0, 0, 0.14) 80%,
      rgba(0, 0, 0, 0) 100%
    );
  }

  @media (prefers-reduced-motion: reduce) {
    .card-image {
      animation: none;
    }
  }
</style>
