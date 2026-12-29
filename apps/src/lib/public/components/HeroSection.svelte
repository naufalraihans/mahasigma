<script lang="ts">
  import { PackageCheck, Rocket, ShieldCheck } from 'lucide-svelte';
  import AnimatedText from './AnimatedText.svelte';
  import { HERO_CONTENT } from '#lib/public/landing-content.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import { trackScroll } from '#lib/shared/motion/scroll.ts';
  import { DELAY, HERO } from '#lib/shared/motion/transitions.ts';

  function heroParallax(section: HTMLElement) {
    const imageLayer = section.querySelector<HTMLElement>('[data-hero-image]');
    const contentLayer = section.querySelector<HTMLElement>('[data-hero-content]');
    if (!imageLayer || !contentLayer) return;

    return trackScroll(
      section,
      (raw) => {
        const progress = Math.min(1, Math.max(0, raw));
        const scale =
          HERO.imageScale[0] + (HERO.imageScale[1] - HERO.imageScale[0]) * progress;
        const imageY = HERO.imageY[0] + (HERO.imageY[1] - HERO.imageY[0]) * progress;
        imageLayer.style.transform = `translate3d(0, ${imageY}px, 0) scale(${scale})`;
        contentLayer.style.transform = `translate3d(0, ${progress * HERO.contentY[1]}px, 0)`;
        contentLayer.style.opacity = String(Math.max(0, 1 - progress / HERO.contentFadeUntil));
      },
      { offset: [...HERO.scrollOffset], target: section }
    );
  }
</script>

<section
  class="hero-viewport relative overflow-hidden bg-neutral-900"
  aria-labelledby="hero-heading"
  {@attach heroParallax}
>
  <div class="hero-zoom absolute inset-0">
    <div class="absolute inset-0 will-change-transform" data-hero-image>
      <img
        src={HERO_CONTENT.image}
        alt={HERO_CONTENT.imageAlt}
        width="1920"
        height="1080"
        loading="eager"
        fetchpriority="high"
        decoding="async"
        class="h-full w-full object-cover"
      />
    </div>
  </div>
  <div class="hero-scrim pointer-events-none absolute inset-0" aria-hidden="true"></div>

  <div class="relative z-10 flex h-full items-center justify-center" data-hero-content>
    <div class="container-custom pb-28 pt-28 text-center text-white sm:pb-32">
      <div data-reveal {@attach reveal()}>
        <h1
          id="hero-heading"
          class="mb-6 text-4xl font-bold leading-none tracking-tight sm:text-6xl md:text-7xl lg:text-8xl xl:text-9xl"
        >
          <span class="block text-white [text-shadow:0_2px_28px_rgba(0,0,0,0.35)]">
            <AnimatedText text={HERO_CONTENT.titleLine1} delay={DELAY.heroLine1} />
          </span>
          <span
            class="mt-2 block font-light italic text-accent [text-shadow:0_2px_24px_rgba(0,0,0,0.35)] sm:mt-3"
          >
            <AnimatedText text={HERO_CONTENT.titleLine2} delay={DELAY.heroLine2} />
          </span>
        </h1>
      </div>
      <div data-reveal style="--reveal-delay: 0.2s" {@attach reveal()}>
        <p
          class="hero-summary mx-auto max-w-2xl text-lg leading-relaxed text-white/95 [text-shadow:0_1px_12px_rgba(0,0,0,0.4)] md:text-xl"
        >
          {HERO_CONTENT.summary}
        </p>
      </div>
    </div>
  </div>

  <div class="hero-strip absolute inset-x-0 bottom-0 z-20 flex justify-center px-4 sm:px-6">
    <div
      class="mb-6 w-fit max-w-full rounded-2xl border border-white/20 bg-black/35 px-4 py-3 backdrop-blur-md sm:px-6 sm:py-4"
    >
      <ul
        class="flex flex-wrap items-center justify-center gap-x-5 gap-y-2 text-sm text-white/95 sm:gap-x-6"
      >
        {#each HERO_CONTENT.benefits as benefit (benefit.icon)}
          <li class="flex items-center gap-2">
            {#if benefit.icon === 'guide'}
              <PackageCheck size={16} class="shrink-0 text-accent" aria-hidden="true" />
            {:else if benefit.icon === 'material'}
              <Rocket size={16} class="shrink-0 text-secondary" aria-hidden="true" />
            {:else}
              <ShieldCheck size={16} class="shrink-0 text-white" aria-hidden="true" />
            {/if}
            <span>{benefit.label}</span>
          </li>
        {/each}
      </ul>
    </div>
  </div>
</section>

<style>
  .hero-viewport {
    height: 100vh;
    height: 100dvh;
    min-height: 560px;
  }
  [data-hero-image] {
    transform: scale(1.05);
  }
  /* Overlay netral tipis; gradien lokal hanya menguat di area teks, foto tetap berwarna. */
  .hero-scrim {
    background:
      radial-gradient(
        ellipse 72% 62% at 50% 45%,
        rgba(0, 0, 0, 0.5) 0%,
        rgba(0, 0, 0, 0.36) 48%,
        rgba(0, 0, 0, 0.12) 78%,
        rgba(0, 0, 0, 0.04) 100%
      ),
      linear-gradient(
        to bottom,
        rgba(0, 0, 0, 0.28) 0%,
        rgba(0, 0, 0, 0.05) 24%,
        rgba(0, 0, 0, 0.06) 64%,
        rgba(0, 0, 0, 0.34) 100%
      );
  }
  @media (prefers-reduced-motion: no-preference) {
    .hero-zoom {
      animation: hero-zoom 1.2s var(--ease-main) both;
    }
    .hero-summary {
      animation: hero-summary-in 0.8s var(--ease-main) 0.7s both;
    }
    .hero-strip {
      animation: hero-strip-in 0.8s var(--ease-main) 1.2s both;
    }
    @keyframes hero-zoom {
      from {
        transform: scale(1.05);
      }
      to {
        transform: scale(1);
      }
    }
    @keyframes hero-summary-in {
      from {
        opacity: 0;
        transform: translateY(20px);
      }
      to {
        opacity: 1;
        transform: translateY(0);
      }
    }
    @keyframes hero-strip-in {
      from {
        opacity: 0;
        transform: translateY(20px);
      }
      to {
        opacity: 1;
        transform: translateY(0);
      }
    }
  }
  @media (prefers-reduced-motion: reduce) {
    [data-hero-image] {
      transform: none;
    }
  }
</style>
