<script lang="ts">
  import { ArrowLeft, Check, Clock3, ListChecks } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import PackagePurchaseButton from '#lib/public/components/PackagePurchaseButton.svelte';
  import { absoluteUrl, packagePath, truncateText } from '#lib/public/catalog-helpers.ts';
  import {
    PLACEHOLDER_IMAGE,
    formatAccessDuration,
    formatRupiah,
    resolvePackageImage
  } from '#lib/public/package-display.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const pkg = $derived(data.pkg);
  const canonical = $derived(absoluteUrl(packagePath(pkg.slug)));
  const title = $derived(`${pkg.name}: Paket Tryout | Mahasigma`);
  const description = $derived(
    truncateText(
      pkg.description,
      160,
      `Detail paket ${pkg.name} di Mahasigma: ${formatAccessDuration(pkg.duration_days)} dengan ${pkg.tryout_count} tryout.`
    )
  );
  const breadcrumbs = $derived([
    { label: 'Paket Tryout', href: '/shop' },
    { label: pkg.name }
  ]);

  const isFree = $derived(pkg.price <= 0);
  const hasOriginalPrice = $derived(
    pkg.original_price !== null && pkg.original_price > pkg.price
  );
  const tryouts = $derived(Array.isArray(pkg.tryouts) ? pkg.tryouts : []);

  let coverFailed = $state(false);
  const coverSrc = $derived(coverFailed ? PLACEHOLDER_IMAGE : resolvePackageImage(pkg, 0));

  $effect(() => {
    pkg.id;
    coverFailed = false;
  });
</script>

<SeoHead {title} {description} {canonical} />

<div class="bg-background">
  <section class="relative overflow-hidden pb-14 pt-24 lg:pb-20 lg:pt-32">
    <div class="grain-texture pointer-events-none absolute inset-0 opacity-40" aria-hidden="true"></div>
    <div
      class="pointer-events-none absolute -left-20 top-20 h-64 w-64 rounded-full bg-secondary/10 blur-3xl"
      aria-hidden="true"
    ></div>
    <div
      class="pointer-events-none absolute bottom-0 right-1/4 h-56 w-56 rounded-full bg-accent/25 blur-3xl"
      aria-hidden="true"
    ></div>
    <div class="container-custom relative" data-reveal {@attach reveal()}>
      <PageHeader
        title={pkg.name}
        description={`${formatAccessDuration(pkg.duration_days)} · ${pkg.tryout_count} tryout`}
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-label={`Detail paket ${pkg.name}`}>
    <div class="container-custom">
      <div class="grid gap-8 lg:grid-cols-12 lg:gap-10">
        <div class="min-w-0 space-y-8 lg:col-span-7 xl:col-span-8">
          <figure
            class="overflow-hidden rounded-card border border-border/70 bg-card shadow-card"
            data-reveal
            {@attach reveal()}
          >
            <img
              src={coverSrc}
              alt={`Sampul paket ${pkg.name}`}
              width="1200"
              height="675"
              loading="eager"
              decoding="async"
              class="aspect-[16/9] w-full object-cover"
              onerror={() => {
                coverFailed = true;
              }}
            />
          </figure>

          <section
            class="rounded-card border border-border/70 bg-card p-6 shadow-[0_10px_40px_rgba(18,93,114,0.08)] sm:p-8"
            aria-labelledby="tentang-paket-heading"
            data-reveal
            style="--reveal-delay: 0.06s"
            {@attach reveal()}
          >
            <span class="mb-4 flex w-fit items-center gap-1" aria-hidden="true">
              <span class="h-1 w-10 rounded-full bg-accent"></span>
              <span class="h-1 w-3 rounded-full bg-secondary"></span>
            </span>
            <h2
              id="tentang-paket-heading"
              class="text-2xl font-normal tracking-tight text-foreground sm:text-3xl"
            >
              Tentang <span class="accent-highlight font-light italic">paket.</span>
            </h2>
            <p class="mt-4 break-words text-base leading-relaxed text-muted-foreground sm:text-lg">
              {pkg.description?.trim() || 'Belum ada deskripsi untuk paket ini.'}
            </p>
          </section>

          <section
            aria-labelledby="isi-paket-heading"
            data-reveal
            style="--reveal-delay: 0.12s"
            {@attach reveal()}
          >
            <div class="mb-5 flex flex-wrap items-end justify-between gap-3">
              <div>
                <span class="mb-4 flex w-fit items-center gap-1" aria-hidden="true">
                  <span class="h-1 w-10 rounded-full bg-accent"></span>
                  <span class="h-1 w-3 rounded-full bg-secondary"></span>
                </span>
                <h2
                  id="isi-paket-heading"
                  class="text-2xl font-normal tracking-tight text-foreground sm:text-3xl"
                >
                  Tryout di <span class="accent-highlight font-light italic">dalam paket.</span>
                </h2>
              </div>
              <p
                class="inline-flex items-center gap-2 rounded-full border border-border/70 bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
              >
                <ListChecks size={16} class="text-secondary-strong" aria-hidden="true" />
                {pkg.tryout_count} tryout
              </p>
            </div>

            {#if tryouts.length > 0}
              <ol class="space-y-3">
                {#each tryouts as tryout, index (tryout.id)}
                  <li
                    class="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-border/70 bg-card p-4 shadow-[0_6px_24px_rgba(18,93,114,0.06)] sm:p-5"
                  >
                    <div class="flex min-w-0 items-start gap-3">
                      <span
                        class="inline-flex h-7 w-8 shrink-0 items-center justify-center rounded-lg bg-surface text-xs font-bold tabular-nums text-foreground"
                        aria-hidden="true"
                      >
                        {String(index + 1).padStart(2, '0')}
                      </span>
                      <span class="min-w-0 break-words font-medium leading-snug text-foreground">
                        {tryout.title}
                      </span>
                    </div>
                    {#if tryout.is_free}
                      <span
                        class="inline-flex min-h-7 shrink-0 items-center gap-1 rounded-full bg-accent px-3 py-1 text-xs font-bold text-accent-foreground"
                      >
                        <Check size={13} aria-hidden="true" />
                        Gratis
                      </span>
                    {:else}
                      <span
                        class="inline-flex min-h-7 shrink-0 items-center rounded-full bg-surface px-3 py-1 text-xs font-semibold text-foreground"
                      >
                        Termasuk paket
                      </span>
                    {/if}
                  </li>
                {/each}
              </ol>
            {:else}
              <div
                class="rounded-card border border-dashed border-border bg-card px-6 py-8 text-center shadow-[0_10px_40px_rgba(18,93,114,0.06)]"
              >
                <p class="font-semibold text-foreground">Belum ada tryout di paket ini</p>
                <p class="mx-auto mt-2 max-w-md text-sm leading-relaxed text-muted-foreground">
                  Daftar tryout yang termasuk dalam paket ini belum tersedia.
                </p>
              </div>
            {/if}
          </section>
        </div>

        <aside class="min-w-0 lg:col-span-5 xl:col-span-4">
          <div
            class="rounded-card border border-border/70 bg-card p-6 shadow-card sm:p-7 lg:sticky lg:top-24"
            data-reveal
            style="--reveal-delay: 0.1s"
            {@attach reveal()}
          >
            <p class="text-label text-muted-foreground">Ringkasan paket</p>
            <h2 class="mt-3 break-words text-xl font-bold leading-snug tracking-tight text-foreground">
              {pkg.name}
            </h2>

            <div class="mt-5 flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <span class="text-3xl font-bold tracking-tight text-foreground">
                {formatRupiah(pkg.price)}
              </span>
              {#if hasOriginalPrice && pkg.original_price !== null}
                <span class="text-base text-muted-foreground">
                  <span class="sr-only">Harga normal </span>
                  <span class="line-through" aria-hidden="true">
                    {formatRupiah(pkg.original_price)}
                  </span>
                </span>
              {/if}
              {#if isFree}
                <span
                  class="rounded-full bg-accent px-3 py-1 text-xs font-bold text-accent-foreground"
                >
                  Gratis
                </span>
              {/if}
            </div>

            <dl class="mt-6 space-y-3 border-t border-border/70 pt-5 text-sm">
              <div class="flex items-start justify-between gap-4">
                <dt class="inline-flex items-center gap-2 text-muted-foreground">
                  <Clock3 size={16} class="shrink-0 text-secondary-strong" aria-hidden="true" />
                  Masa akses
                </dt>
                <dd class="min-w-0 break-words text-right font-semibold text-foreground">
                  {formatAccessDuration(pkg.duration_days)}
                </dd>
              </div>
              <div class="flex items-start justify-between gap-4">
                <dt class="inline-flex items-center gap-2 text-muted-foreground">
                  <ListChecks size={16} class="shrink-0 text-secondary-strong" aria-hidden="true" />
                  Jumlah tryout
                </dt>
                <dd class="min-w-0 break-words text-right font-semibold text-foreground">
                  {pkg.tryout_count} tryout
                </dd>
              </div>
            </dl>

            <div class="mt-6 border-t border-border/70 pt-5">
              <PackagePurchaseButton packageId={pkg.id} packageSlug={pkg.slug} />
            </div>
          </div>
        </aside>
      </div>

      <div class="mt-8">
        <a
          href="/shop"
          class="inline-flex min-h-11 items-center gap-2 rounded-full px-4 py-2 text-sm font-semibold text-primary underline-offset-4 transition-colors duration-200 hover:bg-card hover:text-primary-hover hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          <ArrowLeft size={16} aria-hidden="true" />
          Kembali ke katalog paket
        </a>
      </div>
    </div>
  </section>
</div>
