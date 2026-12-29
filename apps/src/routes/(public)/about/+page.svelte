<script lang="ts">
  import {
    ArrowDown,
    BookOpen,
    Clock3,
    Compass,
    Cookie,
    FileText,
    ShieldCheck,
    Users
  } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import LegalSectionCard from '#lib/public/components/LegalSectionCard.svelte';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import {
    ABOUT_HERO,
    ABOUT_LEGAL_SECTIONS,
    ABOUT_META,
    ABOUT_VALUES,
    type AboutLegalSectionId,
    type AboutValueIcon
  } from '#lib/public/about-content.ts';

  const VALUE_ICONS: Record<AboutValueIcon, typeof Compass> = {
    target: Compass,
    flexible: Clock3,
    together: Users
  };

  const SECTION_ICONS: Record<AboutLegalSectionId, typeof Compass> = {
    privasi: ShieldCheck,
    ketentuan: FileText,
    cookie: Cookie
  };
</script>

<SeoHead
  title={ABOUT_META.title}
  description={ABOUT_META.description}
  canonical={ABOUT_META.canonical}
  image={ABOUT_META.image}
  imageAlt={ABOUT_META.imageAlt}
/>

<div class="bg-background pb-20 pt-24 lg:pb-28 lg:pt-32">
  <section class="container-custom" aria-labelledby="about-heading">
    <div class="grid items-center gap-10 lg:grid-cols-12 lg:gap-14">
      <div class="lg:col-span-7" data-reveal {@attach reveal()}>
        <p class="text-label mb-4 text-muted-foreground">Tentang Mahasigma</p>
        <span class="mb-5 flex w-fit items-center gap-1" aria-hidden="true">
          <span class="h-1 w-10 rounded-full bg-accent"></span>
          <span class="h-1 w-3 rounded-full bg-secondary"></span>
        </span>
        <h1
          id="about-heading"
          class="text-4xl font-bold leading-[1.05] tracking-tight text-foreground sm:text-5xl lg:text-6xl xl:text-7xl"
        >
          {ABOUT_HERO.titleLead}
          <span class="accent-highlight mt-2 block font-light italic">
            {ABOUT_HERO.titleAccent}
          </span>
        </h1>
        <p class="mt-6 max-w-2xl text-lg leading-relaxed text-muted-foreground">
          {ABOUT_HERO.summary}
        </p>
        <p class="mt-4 max-w-2xl leading-relaxed text-muted-foreground">
          {ABOUT_HERO.secondary}
        </p>

        <div class="mt-8 flex flex-wrap gap-3">
          {#each ABOUT_LEGAL_SECTIONS as section, index (section.id)}
            <a
              href={`#${section.id}`}
              class={`inline-flex min-h-11 items-center justify-center gap-2 rounded-full px-5 py-2.5 text-sm font-medium transition-[background-color,color,border-color,transform] duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                index === 0
                  ? 'bg-primary text-primary-foreground hover:bg-primary-hover active:bg-primary-active'
                  : 'border border-input bg-card text-foreground hover:bg-surface'
              }`}
            >
              {section.label}
              <ArrowDown size={15} aria-hidden="true" />
            </a>
          {/each}
        </div>
      </div>

      <div class="lg:col-span-5" data-reveal style="--reveal-delay: 0.1s" {@attach reveal()}>
        <figure class="overflow-hidden rounded-card border border-border/70 bg-card shadow-card">
          <img
            src={ABOUT_HERO.image}
            alt={ABOUT_HERO.imageAlt}
            width="1600"
            height="900"
            loading="eager"
            fetchpriority="high"
            decoding="async"
            class="aspect-[4/3] h-full w-full object-cover sm:aspect-[16/10]"
          />
          <figcaption
            class="flex items-center gap-2.5 border-t border-border/70 bg-card px-5 py-4 text-sm text-muted-foreground"
          >
            <BookOpen size={16} class="shrink-0 text-secondary-strong" aria-hidden="true" />
            {ABOUT_HERO.imageCaption}
          </figcaption>
        </figure>
      </div>
    </div>
  </section>

  <section class="container-custom mt-20 lg:mt-28" aria-labelledby="about-values-heading">
    <div class="mb-10 max-w-2xl" data-reveal {@attach reveal()}>
      <span class="mb-5 flex w-fit items-center gap-1" aria-hidden="true">
        <span class="h-1 w-10 rounded-full bg-accent"></span>
        <span class="h-1 w-3 rounded-full bg-secondary"></span>
      </span>
      <h2
        id="about-values-heading"
        class="text-3xl font-normal tracking-tight text-foreground sm:text-4xl lg:text-5xl"
      >
        Cara kami memandang
        <span class="accent-highlight font-light italic">belajar.</span>
      </h2>
    </div>

    <div class="grid gap-6 md:grid-cols-3 lg:gap-8">
      {#each ABOUT_VALUES as value, index (value.title)}
        {@const ValueIcon = VALUE_ICONS[value.icon]}
        <article
          class="rounded-card border border-border/70 bg-card p-6 shadow-[0_10px_40px_rgba(18,93,114,0.08)] sm:p-7"
          data-reveal
          style={`--reveal-delay: ${index * 0.08}s`}
          {@attach reveal()}
        >
          <span
            class="inline-flex h-12 w-12 items-center justify-center rounded-2xl bg-surface text-primary"
            aria-hidden="true"
          >
            <ValueIcon size={22} />
          </span>
          <h3 class="mt-5 text-xl font-bold tracking-tight text-foreground sm:text-2xl">
            {value.title}
          </h3>
          <p class="mt-3 leading-relaxed text-muted-foreground">{value.description}</p>
        </article>
      {/each}
    </div>
  </section>

  <section class="surface-band mt-20 py-16 lg:mt-28 lg:py-24" aria-label="Informasi legal Mahasigma">
    <div class="container-custom">
      <div class="grid gap-10 lg:grid-cols-12 lg:gap-14">
        <aside class="lg:col-span-3">
          <div
            class="rounded-2xl border border-border/70 bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.08)] lg:sticky lg:top-24"
          >
            <p class="text-label text-muted-foreground">Informasi legal</p>
            <nav aria-label="Bagian kebijakan dan ketentuan" class="mt-4">
              <ul class="space-y-1.5">
                {#each ABOUT_LEGAL_SECTIONS as section (section.id)}
                  {@const SectionIcon = SECTION_ICONS[section.id]}
                  <li>
                    <a
                      href={`#${section.id}`}
                      class="flex min-h-11 items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                      <SectionIcon size={16} class="shrink-0 text-secondary-strong" aria-hidden="true" />
                      <span class="min-w-0 break-words">{section.label}</span>
                    </a>
                  </li>
                {/each}
              </ul>
            </nav>
          </div>
        </aside>

        <div class="min-w-0 space-y-8 lg:col-span-9">
          {#each ABOUT_LEGAL_SECTIONS as section (section.id)}
            <LegalSectionCard {section} />
          {/each}

          <p class="text-sm leading-relaxed text-muted-foreground">
            Terakhir diperbarui: Desember 2026. Halaman ini dapat diperbarui seiring perubahan
            layanan Mahasigma.
          </p>
        </div>
      </div>
    </div>
  </section>
</div>
