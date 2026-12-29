<script lang="ts">
  import { ArrowLeft, ExternalLink } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import UniversityLogo from '#lib/public/components/UniversityLogo.svelte';
  import {
    absoluteUrl,
    formatPassingGrade,
    resolveUniversityLocation,
    safeHttpUrl,
    truncateText,
    universityPath
  } from '#lib/public/catalog-helpers.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const university = $derived(data.university);
  const majors = $derived(Array.isArray(university.majors) ? university.majors : []);
  const shortName = $derived(university.short_name?.trim() || null);
  const location = $derived(resolveUniversityLocation(university.city, university.province));
  const websiteUrl = $derived(safeHttpUrl(university.website_url));

  const canonical = $derived(absoluteUrl(universityPath(university.slug)));
  const title = $derived(`${university.name}: Profil Kampus | Mahasigma`);
  const description = $derived(
    truncateText(
      university.description,
      160,
      `Profil ${university.name}: lokasi, program studi, dan informasi kampus di Mahasigma.`
    )
  );
  const breadcrumbs = $derived([
    { label: 'Kampus', href: '/kampus' },
    { label: university.name }
  ]);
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
        title={university.name}
        description={shortName ? `${shortName} · ${location}` : location}
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-label={`Profil ${university.name}`}>
    <div class="container-custom">
      <div class="grid gap-8 lg:grid-cols-12 lg:gap-10">
        <div class="min-w-0 space-y-8 lg:col-span-8">
          <section
            class="rounded-card border border-border/70 bg-card p-6 shadow-[0_10px_40px_rgba(18,93,114,0.08)] sm:p-8"
            aria-labelledby="tentang-kampus-heading"
            data-reveal
            {@attach reveal()}
          >
            <span class="mb-4 flex w-fit items-center gap-1" aria-hidden="true">
              <span class="h-1 w-10 rounded-full bg-accent"></span>
              <span class="h-1 w-3 rounded-full bg-secondary"></span>
            </span>
            <h2
              id="tentang-kampus-heading"
              class="text-2xl font-normal tracking-tight text-foreground sm:text-3xl"
            >
              Tentang <span class="accent-highlight font-light italic">kampus.</span>
            </h2>
            <p class="mt-4 break-words text-base leading-relaxed text-muted-foreground sm:text-lg">
              {university.description?.trim() || 'Belum ada deskripsi untuk kampus ini.'}
            </p>
          </section>

          <section
            aria-labelledby="program-studi-heading"
            data-reveal
            style="--reveal-delay: 0.06s"
            {@attach reveal()}
          >
            <div class="mb-5 flex flex-wrap items-end justify-between gap-3">
              <div>
                <span class="mb-4 flex w-fit items-center gap-1" aria-hidden="true">
                  <span class="h-1 w-10 rounded-full bg-accent"></span>
                  <span class="h-1 w-3 rounded-full bg-secondary"></span>
                </span>
                <h2
                  id="program-studi-heading"
                  class="text-2xl font-normal tracking-tight text-foreground sm:text-3xl"
                >
                  Program <span class="accent-highlight font-light italic">studi.</span>
                </h2>
              </div>
              <p
                class="inline-flex items-center rounded-full border border-border/70 bg-card px-4 py-2 text-sm font-medium text-muted-foreground"
              >
                {majors.length} program studi
              </p>
            </div>

            {#if majors.length > 0}
              <ul class="grid gap-4 sm:grid-cols-2">
                {#each majors as major (major.id)}
                  {@const passingGrade = formatPassingGrade(major.passing_grade)}
                  <li
                    class="flex min-w-0 flex-col rounded-2xl border border-border/70 bg-card p-5 shadow-[0_6px_24px_rgba(18,93,114,0.06)]"
                  >
                    <div class="flex flex-wrap items-center justify-between gap-2">
                      <span
                        class="inline-flex min-h-7 items-center rounded-full bg-surface px-3 py-1 text-label text-foreground"
                      >
                        {major.degree}
                      </span>
                      <span class="text-xs font-medium text-muted-foreground">
                        {passingGrade
                          ? `Passing grade ${passingGrade}`
                          : 'Passing grade belum tersedia'}
                      </span>
                    </div>
                    <h3 class="mt-3 break-words text-lg font-bold leading-snug text-foreground">
                      {major.name}
                    </h3>
                    <p class="mt-2 break-words text-sm leading-relaxed text-muted-foreground">
                      {major.description?.trim() || 'Belum ada deskripsi program studi.'}
                    </p>
                  </li>
                {/each}
              </ul>
            {:else}
              <div
                class="rounded-card border border-dashed border-border bg-card px-6 py-10 text-center shadow-[0_10px_40px_rgba(18,93,114,0.06)]"
              >
                <p class="text-lg font-semibold text-foreground">Belum ada data program studi</p>
                <p class="mx-auto mt-2 max-w-md text-sm leading-relaxed text-muted-foreground">
                  Informasi program studi untuk kampus ini belum tersedia.
                </p>
              </div>
            {/if}
          </section>

          <div>
            <a
              href="/kampus"
              class="inline-flex min-h-11 items-center gap-2 rounded-full px-4 py-2 text-sm font-semibold text-primary underline-offset-4 transition-colors duration-200 hover:bg-card hover:text-primary-hover hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              <ArrowLeft size={16} aria-hidden="true" />
              Kembali ke daftar kampus
            </a>
          </div>
        </div>

        <aside class="min-w-0 lg:col-span-4">
          <div
            class="rounded-card border border-border/70 bg-card p-6 shadow-card lg:sticky lg:top-24"
            data-reveal
            style="--reveal-delay: 0.1s"
            {@attach reveal()}
          >
            <div class="flex flex-col items-center rounded-2xl bg-surface px-4 py-6 text-center">
              <UniversityLogo
                name={university.name}
                shortName={university.short_name}
                logoUrl={university.logo_url}
                size="lg"
                loading="eager"
              />
              <p class="mt-4 break-words text-base font-bold leading-snug text-foreground">
                {university.name}
              </p>
              {#if shortName}
                <p class="mt-1 text-sm text-muted-foreground">{shortName}</p>
              {/if}
            </div>

            <dl class="mt-6 space-y-3 text-sm">
              <div class="flex items-start justify-between gap-4">
                <dt class="shrink-0 text-muted-foreground">Kota</dt>
                <dd class="min-w-0 break-words text-right font-medium text-foreground">
                  {university.city?.trim() || 'Belum tersedia'}
                </dd>
              </div>
              <div class="flex items-start justify-between gap-4">
                <dt class="shrink-0 text-muted-foreground">Provinsi</dt>
                <dd class="min-w-0 break-words text-right font-medium text-foreground">
                  {university.province?.trim() || 'Belum tersedia'}
                </dd>
              </div>
              <div class="flex items-start justify-between gap-4">
                <dt class="shrink-0 text-muted-foreground">Singkatan</dt>
                <dd class="min-w-0 break-words text-right font-medium text-foreground">
                  {shortName ?? 'Belum tersedia'}
                </dd>
              </div>
            </dl>

            <div class="mt-6 border-t border-border/70 pt-5">
              {#if websiteUrl}
                <a
                  href={websiteUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  class="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-full bg-primary px-5 py-3 text-center text-sm font-semibold text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                >
                  Kunjungi situs resmi
                  <ExternalLink size={16} class="shrink-0" aria-hidden="true" />
                  <span class="sr-only">(membuka situs eksternal di tab baru)</span>
                </a>
              {:else}
                <p
                  class="rounded-2xl border border-dashed border-border bg-background p-4 text-sm leading-relaxed text-muted-foreground"
                >
                  Situs resmi belum tersedia.
                </p>
              {/if}
            </div>
          </div>
        </aside>
      </div>
    </div>
  </section>
</div>
