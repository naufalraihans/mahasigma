<script lang="ts">
  import { ChevronDown } from 'lucide-svelte';
  import { FAQ_CONTENT } from '#lib/public/landing-content.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
</script>

<section id="faq" class="surface-band py-20 lg:py-32" aria-labelledby="faq-heading">
  <div class="container-custom">
    <div class="mx-auto max-w-3xl">
      <div class="mb-10 text-center lg:mb-14" data-reveal {@attach reveal()}>
        <span class="mx-auto mb-5 flex w-fit items-center gap-1" aria-hidden="true">
          <span class="h-1 w-10 rounded-full bg-accent"></span>
          <span class="h-1 w-3 rounded-full bg-secondary"></span>
        </span>
        <h2
          id="faq-heading"
          class="mb-4 text-4xl font-normal tracking-tight text-foreground lg:text-5xl"
        >
          {FAQ_CONTENT.titleLead}{' '}
          <span class="accent-highlight font-light italic">{FAQ_CONTENT.titleAccent}</span>
        </h2>
        <p class="mx-auto max-w-2xl text-lg leading-relaxed text-muted-foreground">
          {FAQ_CONTENT.description}
        </p>
      </div>

      <div class="space-y-3 sm:space-y-4">
        {#each FAQ_CONTENT.items as item, index (item.id)}
          <details
            class="rounded-2xl border border-border/70 bg-card shadow-[0_10px_40px_rgba(18,93,114,0.06)]"
            data-reveal
            style={`--reveal-delay: ${index * 0.05}s`}
            {@attach reveal()}
          >
            <summary
              class="faq-summary flex min-h-11 cursor-pointer list-none items-center justify-between gap-4 rounded-2xl px-5 py-4 text-left transition-colors duration-200 hover:bg-surface/60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:px-6 sm:py-5"
            >
              <h3 class="text-base font-semibold leading-snug text-foreground sm:text-lg">
                {item.question}
              </h3>
              <span class="faq-chevron inline-flex shrink-0 items-center justify-center text-secondary-strong">
                <ChevronDown size={20} aria-hidden="true" />
              </span>
            </summary>
            <div class="px-5 pb-5 sm:px-6 sm:pb-6">
              <p class="text-sm leading-relaxed text-muted-foreground sm:text-base">
                {item.answer}
              </p>
            </div>
          </details>
        {/each}
      </div>
    </div>
  </div>
</section>

<style>
  .faq-summary {
    list-style: none;
  }

  .faq-summary::-webkit-details-marker {
    display: none;
  }

  .faq-chevron {
    transition: transform 0.2s var(--ease-main);
  }

  details[open] .faq-chevron {
    transform: rotate(180deg);
  }

  @media (prefers-reduced-motion: reduce) {
    .faq-chevron {
      transition: none;
    }
  }
</style>
