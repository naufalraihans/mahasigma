<script lang="ts">
  import {
    BarChart3,
    BookOpen,
    GraduationCap,
    MessageSquareQuote,
    PackageCheck,
    Timer
  } from 'lucide-svelte';
  import {
    WHY_MAHASIGMA_CONTENT,
    type WhyPointIcon
  } from '#lib/public/landing-content.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';

  const ICONS: Record<WhyPointIcon, typeof Timer> = {
    tryout: Timer,
    analysis: BarChart3,
    materials: BookOpen,
    campus: GraduationCap,
    package: PackageCheck,
    review: MessageSquareQuote
  };
</script>

<section
  id="kenapa-mahasigma"
  class="bg-background py-20 lg:py-32"
  aria-labelledby="why-heading"
>
  <div class="container-custom">
    <div class="mb-12 max-w-3xl lg:mb-16" data-reveal {@attach reveal()}>
      <span class="mb-5 flex w-fit items-center gap-1" aria-hidden="true">
        <span class="h-1 w-10 rounded-full bg-accent"></span>
        <span class="h-1 w-3 rounded-full bg-secondary"></span>
      </span>
      <h2
        id="why-heading"
        class="mb-4 text-4xl font-normal tracking-tight text-foreground lg:text-6xl"
      >
        {WHY_MAHASIGMA_CONTENT.titleLead}{' '}
        <span class="accent-highlight font-light italic">
          {WHY_MAHASIGMA_CONTENT.titleAccent}
        </span>
      </h2>
      <p class="max-w-2xl text-lg leading-relaxed text-muted-foreground">
        {WHY_MAHASIGMA_CONTENT.description}
      </p>
    </div>

    <ul class="grid grid-cols-1 gap-5 md:grid-cols-2 lg:grid-cols-3 lg:gap-6">
      {#each WHY_MAHASIGMA_CONTENT.items as item, index (item.icon)}
        {@const Icon = ICONS[item.icon]}
        <li
          class="h-full"
          data-reveal
          style={`--reveal-delay: ${index * 0.06}s`}
          {@attach reveal()}
        >
          <article
            class="flex h-full flex-col rounded-card border border-border/70 bg-card p-6 shadow-card sm:p-7"
          >
            <span
              class="inline-flex size-12 shrink-0 items-center justify-center rounded-2xl bg-surface text-primary"
              aria-hidden="true"
            >
              <Icon size={22} />
            </span>
            <h3 class="mt-5 text-lg font-bold leading-snug tracking-tight text-foreground sm:text-xl">
              {item.title}
            </h3>
            <p class="mt-3 text-sm leading-relaxed text-muted-foreground sm:text-base">
              {item.description}
            </p>
          </article>
        </li>
      {/each}
    </ul>

    <p
      class="mt-8 rounded-2xl border border-border/70 bg-surface/70 px-5 py-4 text-center text-sm leading-relaxed text-muted-foreground sm:px-6 sm:text-base"
      data-reveal
      {@attach reveal()}
    >
      {WHY_MAHASIGMA_CONTENT.closing}
    </p>
  </div>
</section>
