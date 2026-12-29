<script lang="ts">
  import { Mail } from 'lucide-svelte';
  import AnimatedText from './AnimatedText.svelte';
  import { NEWSLETTER_CONTENT } from '#lib/public/landing-content.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
</script>

<section class="relative overflow-hidden bg-background py-20 lg:py-32" aria-labelledby="newsletter-heading">
  <div class="pointer-events-none absolute inset-0" aria-hidden="true">
    <div
      class="absolute left-1/2 top-1/2 h-[26rem] w-[min(92vw,52rem)] -translate-x-1/2 -translate-y-1/2 rounded-[3rem] bg-surface blur-2xl"
    ></div>
    <div class="absolute left-[10%] top-[16%] h-32 w-32 rounded-full bg-secondary/15 blur-2xl"></div>
    <div class="absolute bottom-[14%] right-[12%] h-28 w-28 rounded-full bg-accent/45 blur-2xl"></div>
  </div>

  <div class="container-custom relative">
    <div class="mx-auto max-w-2xl" data-reveal {@attach reveal()}>
      <div class="grain-texture rounded-2xl bg-white/55 p-8 backdrop-blur-md lg:p-12">
        <div class="mb-8 text-center">
          <span class="mx-auto mb-5 flex w-fit items-center gap-1" aria-hidden="true">
            <span class="h-1 w-10 rounded-full bg-accent"></span>
            <span class="h-1 w-3 rounded-full bg-secondary"></span>
          </span>
          <h2
            id="newsletter-heading"
            class="mb-4 text-3xl font-bold tracking-tight text-foreground lg:text-4xl"
          >
            <AnimatedText text={NEWSLETTER_CONTENT.titleLead} delay={0.2} />{' '}
            <span class="accent-highlight font-light italic">
              <AnimatedText text={NEWSLETTER_CONTENT.titleAccent} delay={0.5} />
            </span>
          </h2>
          <p class="text-lg leading-relaxed text-muted-foreground">
            {NEWSLETTER_CONTENT.description}
          </p>
        </div>

        <form method="GET" action={NEWSLETTER_CONTENT.action} class="space-y-4">
          <div>
            <label for="newsletter-email" class="sr-only">{NEWSLETTER_CONTENT.label}</label>
            <div class="relative">
              <span
                class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-4 text-secondary"
                aria-hidden="true"
              >
                <Mail size={20} />
              </span>
              <input
                id="newsletter-email"
                name="email"
                type="email"
                required
                autocomplete="email"
                placeholder={NEWSLETTER_CONTENT.placeholder}
                class="min-h-12 w-full rounded-full border border-border bg-white/80 py-4 pl-12 pr-4 text-base text-foreground backdrop-blur-sm transition-colors duration-200 placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              />
            </div>
          </div>

          <button
            type="submit"
            class="min-h-12 w-full rounded-full bg-primary px-6 py-4 text-base font-medium text-primary-foreground transition-[background-color,transform] duration-200 hover:scale-[1.02] hover:bg-primary-hover active:scale-[0.98] active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            {NEWSLETTER_CONTENT.submit}
          </button>
        </form>

        <p class="mt-6 text-center text-xs leading-relaxed text-muted-foreground">
          {NEWSLETTER_CONTENT.privacyPrefix}
          <a
            href={NEWSLETTER_CONTENT.privacyHref}
            class="font-medium underline underline-offset-2 transition-colors duration-200 hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            {NEWSLETTER_CONTENT.privacyLinkLabel}
          </a>{NEWSLETTER_CONTENT.privacySuffix}
        </p>
      </div>
    </div>
  </div>
</section>
