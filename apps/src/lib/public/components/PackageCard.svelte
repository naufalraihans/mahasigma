<script lang="ts">
  import { ArrowRight, Clock3, ListChecks } from 'lucide-svelte';
  import type { Package } from '#lib/api/types.ts';
  import { PLACEHOLDER_IMAGE, formatAccessDuration, formatRupiah, resolvePackageImage } from '#lib/public/package-display.ts';
  import { truncateText } from '#lib/public/catalog-helpers.ts';

  interface Props {
    package: Package;
    href: string;
    featured?: boolean;
    headingLevel?: 2 | 3;
    /** Urutan kartu untuk memilih gambar fallback lokal. */
    index?: number;
  }

  let {
    package: pkg,
    href,
    featured = false,
    headingLevel = 2,
    index = 0
  }: Props = $props();

  let failed = $state(false);
  const baseSrc = $derived(resolvePackageImage(pkg, index));
  const imageSrc = $derived(failed ? PLACEHOLDER_IMAGE : baseSrc);
  const isFree = $derived(pkg.price <= 0);
  const hasOriginalPrice = $derived(
    pkg.original_price !== null && pkg.original_price > pkg.price
  );
  const description = $derived(
    truncateText(pkg.description, 150, 'Paket belajar Mahasigma untuk mendukung persiapan SNBT-UTBK.')
  );

  const headingTag = $derived(`h${headingLevel}`);
  const headingClass = $derived(
    headingLevel === 3
      ? 'text-lg font-bold leading-snug tracking-tight text-foreground sm:text-xl'
      : 'text-xl font-bold leading-snug tracking-tight text-foreground sm:text-2xl'
  );

  $effect(() => {
    pkg.id;
    failed = false;
  });
</script>

<article
  class={`group flex h-full flex-col overflow-hidden rounded-card border bg-card shadow-[0_10px_40px_rgba(18,93,114,0.08)] transition-[transform,box-shadow,border-color] duration-300 ease-main hover:-translate-y-1 hover:shadow-card ${
    featured ? 'border-secondary/40' : 'border-border/70 hover:border-primary/25'
  }`}
>
  <div class="relative aspect-[16/9] overflow-hidden bg-surface">
    <img
      src={imageSrc}
      alt={`Sampul paket ${pkg.name}`}
      width="800"
      height="450"
      loading="lazy"
      decoding="async"
      class="h-full w-full object-cover transition-transform duration-300 ease-out group-hover:scale-[1.02]"
      onerror={() => {
        failed = true;
      }}
    />
    {#if isFree}
      <span
        class="absolute left-4 top-4 rounded-full bg-accent px-3 py-1 text-xs font-bold text-accent-foreground shadow-sm"
      >
        Gratis
      </span>
    {/if}
  </div>

  <div class="flex flex-1 flex-col p-6 sm:p-7">
    <div class="mb-3 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
      <span class="inline-flex min-h-7 items-center gap-1.5 rounded-full bg-surface px-3 py-1 font-medium text-foreground">
        <Clock3 size={14} class="shrink-0 text-secondary-strong" aria-hidden="true" />
        {formatAccessDuration(pkg.duration_days)}
      </span>
      <span class="inline-flex min-h-7 items-center gap-1.5 rounded-full bg-surface px-3 py-1 font-medium text-foreground">
        <ListChecks size={14} class="shrink-0 text-secondary-strong" aria-hidden="true" />
        {pkg.tryout_count} tryout
      </span>
    </div>

    <svelte:element this={headingTag} class={headingClass}>
      <a
        {href}
        class="inline-flex min-h-11 max-w-full items-center break-words rounded-sm transition-colors duration-200 hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
      >
        {pkg.name}
      </a>
    </svelte:element>

    <p class="mt-3 flex-1 break-words text-[0.975rem] leading-relaxed text-muted-foreground">
      {description}
    </p>

    <div class="mt-5 flex flex-wrap items-baseline gap-x-3 gap-y-1">
      <span class="text-2xl font-bold tracking-tight text-foreground">{formatRupiah(pkg.price)}</span>
      {#if hasOriginalPrice && pkg.original_price !== null}
        <span class="text-sm text-muted-foreground">
          <span class="sr-only">Harga normal </span>
          <span class="line-through" aria-hidden="true">{formatRupiah(pkg.original_price)}</span>
        </span>
      {/if}
    </div>

    <a
      {href}
      class="mt-5 inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-full bg-primary px-5 py-3 text-sm font-semibold text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      Lihat paket
      <ArrowRight
        size={16}
        aria-hidden="true"
        class="transition-transform duration-300 group-hover:translate-x-0.5"
      />
    </a>
  </div>
</article>
