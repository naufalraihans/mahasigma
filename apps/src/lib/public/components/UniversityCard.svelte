<script lang="ts">
  import { ArrowUpRight, MapPin } from 'lucide-svelte';
  import type { University } from '#lib/api/types.ts';
  import { resolveUniversityLocation, truncateText } from '#lib/public/catalog-helpers.ts';
  import UniversityLogo from './UniversityLogo.svelte';

  interface Props {
    university: University;
    href: string;
    /** Level heading judul kartu; pakai 3 bila berada di bawah heading section h2. */
    headingLevel?: 2 | 3;
  }

  let { university, href, headingLevel = 2 }: Props = $props();

  const location = $derived(resolveUniversityLocation(university.city, university.province));
  const shortName = $derived(university.short_name?.trim() || null);
  const description = $derived(
    truncateText(
      university.description,
      150,
      'Belum ada deskripsi untuk kampus ini. Buka profil untuk melihat informasi yang tersedia.'
    )
  );
  const headingTag = $derived(`h${headingLevel}`);
  const headingClass = $derived(
    headingLevel === 3
      ? 'text-lg font-bold leading-snug tracking-tight text-foreground sm:text-xl'
      : 'text-xl font-bold leading-snug tracking-tight text-foreground sm:text-2xl'
  );
</script>

<article
  class="group relative flex h-full flex-col overflow-hidden rounded-card border border-border/70 bg-card p-6 shadow-[0_10px_40px_rgba(18,93,114,0.08)] transition-[transform,box-shadow,border-color] duration-300 ease-main hover:-translate-y-1 hover:border-primary/25 hover:shadow-card sm:p-7"
>
  <span
    class="pointer-events-none absolute inset-x-0 top-0 h-1.5 bg-gradient-to-r from-secondary via-secondary to-accent"
    aria-hidden="true"
  ></span>

  <div class="mb-5 flex items-start justify-between gap-3">
    <UniversityLogo
      name={university.name}
      shortName={university.short_name}
      logoUrl={university.logo_url}
      size="md"
    />
    <span
      class="inline-flex min-h-7 max-w-[55%] items-center truncate rounded-full bg-surface px-3 py-1 text-label text-foreground"
    >
      {shortName ?? 'Kampus'}
    </span>
  </div>

  <svelte:element this={headingTag} class={headingClass}>
    <a
      {href}
      class="break-words rounded-sm transition-colors duration-200 after:absolute after:inset-0 after:content-[''] group-hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
    >
      {university.name}
    </a>
  </svelte:element>

  <p class="mt-2 flex items-start gap-1.5 text-sm text-muted-foreground">
    <MapPin size={15} class="mt-0.5 shrink-0 text-secondary-strong" aria-hidden="true" />
    <span class="min-w-0 break-words">{location}</span>
  </p>

  <p class="mt-3 flex-1 break-words text-[0.975rem] leading-relaxed text-muted-foreground">
    {description}
  </p>

  <span class="mt-6 inline-flex items-center gap-1.5 text-sm font-semibold text-primary" aria-hidden="true">
    Lihat profil kampus
    <ArrowUpRight
      size={15}
      class="transition-transform duration-300 group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
    />
  </span>
</article>
