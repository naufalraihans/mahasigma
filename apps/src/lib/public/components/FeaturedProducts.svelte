<script lang="ts">
  import ProductCard from './ProductCard.svelte';
  import QuickLookModal from './QuickLookModal.svelte';
  import type { Package } from '#lib/api/types.ts';
  import { FEATURED_CONTENT } from '#lib/public/landing-content.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import { revealStagger } from '#lib/shared/motion/stagger.ts';

  interface Props {
    packages: Package[];
  }

  let { packages }: Props = $props();

  const products = $derived(packages.slice(0, 3));
  let selectedPackage = $state<Package | null>(null);

  function staggerGrid(grid: HTMLElement) {
    const count = products.length;
    if (count === 0) return;
    const items = Array.from(grid.querySelectorAll<HTMLElement>('[data-stagger-item]'));
    return revealStagger(grid, items);
  }

  function openQuickLook(pkg: Package) {
    selectedPackage = pkg;
  }

  function closeQuickLook() {
    selectedPackage = null;
  }
</script>

<section
  id="featured-products"
  class="bg-background py-20 lg:py-32"
  aria-labelledby="featured-heading"
>
  <div class="container-custom">
    <div class="mb-16 max-w-3xl" data-reveal {@attach reveal()}>
      <span class="mb-5 flex w-fit items-center gap-1" aria-hidden="true">
        <span class="h-1 w-10 rounded-full bg-accent"></span>
        <span class="h-1 w-3 rounded-full bg-secondary"></span>
      </span>
      <h2
        id="featured-heading"
        class="mb-4 text-4xl font-normal tracking-tight text-foreground lg:text-6xl"
      >
        {FEATURED_CONTENT.titleLead}{' '}
        <span class="accent-highlight font-light italic">{FEATURED_CONTENT.titleAccent}</span>
      </h2>
      <p class="max-w-2xl text-lg leading-relaxed text-muted-foreground">
        {FEATURED_CONTENT.description}
      </p>
    </div>

    {#if products.length === 1}
      <!-- Satu paket: komposisi showcase terpusat di atas panel surface, tanpa kolom kosong. -->
      <div
        class="relative isolate overflow-hidden rounded-[2rem] border border-border/70 bg-surface px-5 py-10 sm:px-10 sm:py-14 lg:py-16"
        {@attach staggerGrid}
      >
        <div
          class="grain-texture pointer-events-none absolute inset-0 opacity-50"
          aria-hidden="true"
        ></div>
        <div
          class="pointer-events-none absolute -left-20 top-1/2 h-64 w-64 -translate-y-1/2 rounded-full bg-secondary/20 blur-3xl"
          aria-hidden="true"
        ></div>
        <div
          class="pointer-events-none absolute -right-12 top-6 h-48 w-48 rounded-full bg-accent/45 blur-3xl"
          aria-hidden="true"
        ></div>
        <div class="relative flex justify-center">
          {#each products as product, index (product.id)}
            <div data-stagger-item class="w-full max-w-[380px] min-w-0">
              <ProductCard {product} {index} onquicklook={openQuickLook} />
            </div>
          {/each}
        </div>
      </div>
    {:else if products.length > 0}
      <div class="flex flex-wrap justify-center gap-8" {@attach staggerGrid}>
        {#each products as product, index (product.id)}
          <div
            data-stagger-item
            class={`min-w-0 ${
              products.length === 2
                ? 'mx-auto w-full max-w-[400px] md:max-w-none md:w-[calc(50%_-_1rem)] lg:w-[calc((100%_-_4rem)/3)]'
                : 'w-full md:w-[calc(50%_-_1rem)] lg:w-[calc((100%_-_4rem)/3)]'
            }`}
          >
            <ProductCard {product} {index} onquicklook={openQuickLook} />
          </div>
        {/each}
      </div>
    {:else}
      <div
        class="rounded-2xl border border-border bg-card p-8 text-center shadow-card sm:p-12"
        data-reveal
        {@attach reveal()}
      >
        <h3 class="text-xl font-semibold text-foreground">{FEATURED_CONTENT.emptyTitle}</h3>
        <p class="mx-auto mt-2 max-w-xl leading-relaxed text-muted-foreground">
          {FEATURED_CONTENT.emptyDescription}
        </p>
        <a
          href={FEATURED_CONTENT.emptyCta.href}
          class="mt-6 inline-flex min-h-11 items-center justify-center rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          {FEATURED_CONTENT.emptyCta.label}
        </a>
      </div>
    {/if}
  </div>

  <QuickLookModal product={selectedPackage} onclose={closeQuickLook} />
</section>
