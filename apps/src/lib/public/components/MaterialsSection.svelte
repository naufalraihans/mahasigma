<script lang="ts">
  import { Check } from 'lucide-svelte';
  import AnimatedText from './AnimatedText.svelte';
  import { MATERIALS_CONTENT } from '#lib/public/landing-content.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';

  let activeId = $state(MATERIALS_CONTENT.items[0].id);
  const activeItem = $derived(
    MATERIALS_CONTENT.items.find((item) => item.id === activeId) ?? MATERIALS_CONTENT.items[0]
  );
</script>

<section
  id="materials"
  data-surface="dark"
  class="materials-viewport relative flex items-center justify-center overflow-hidden bg-neutral-900"
  aria-labelledby="materials-heading"
>
  <div class="absolute inset-0 z-0" aria-hidden="true">
    {#each MATERIALS_CONTENT.items as item (item.id)}
      <div
        class={`absolute inset-0 transition-opacity duration-[400ms] ease-in-out ${
          item.id === activeId ? 'opacity-100' : 'opacity-0'
        }`}
      >
        <img
          src={item.image}
          alt={item.imageAlt}
          width="1600"
          height="900"
          loading="lazy"
          decoding="async"
          class="h-full w-full object-cover"
        />
      </div>
    {/each}
    <div class="materials-scrim absolute inset-0"></div>
  </div>

  <div class="absolute inset-x-0 top-[120px] z-10">
    <div class="container-custom text-white" data-reveal {@attach reveal()}>
      {#key activeId}
        <div class="materials-text-enter">
          <span class="mb-5 flex w-fit items-center gap-1" aria-hidden="true">
            <span class="h-1 w-10 rounded-full bg-accent"></span>
            <span class="h-1 w-3 rounded-full bg-secondary"></span>
          </span>
          <h2
            id="materials-heading"
            class="mb-6 text-4xl font-bold tracking-tight [text-shadow:0_2px_24px_rgba(0,0,0,0.35)] sm:text-5xl md:text-6xl lg:text-7xl"
          >
            <AnimatedText text={activeItem.name} delay={0.2} />
          </h2>
          <p
            class="max-w-2xl text-lg leading-relaxed text-white/95 [text-shadow:0_1px_12px_rgba(0,0,0,0.45)]"
          >
            {activeItem.description}
          </p>
        </div>
      {/key}
    </div>
  </div>

  <div class="absolute inset-x-0 bottom-8 z-10">
    <div class="container-custom" data-reveal style="--reveal-delay: 0.1s" {@attach reveal()}>
      <div
        role="group"
        aria-label={MATERIALS_CONTENT.pickerLabel}
        class="flex flex-wrap justify-center gap-3"
      >
        {#each MATERIALS_CONTENT.items as item (item.id)}
          {@const active = item.id === activeId}
          <button
            type="button"
            aria-pressed={active}
            onclick={() => (activeId = item.id)}
            class={`inline-flex min-h-11 items-center justify-center gap-2 rounded-full border px-5 py-3 text-sm font-medium backdrop-blur-md transition-[background-color,border-color,color,transform,box-shadow] duration-300 hover:scale-105 active:scale-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring-inverse sm:text-base ${
              active
                ? 'border-accent bg-accent text-primary shadow-[0_10px_28px_rgba(0,0,0,0.22)]'
                : 'border-white/30 bg-white/20 text-white hover:bg-white/30'
            }`}
          >
            <span class="inline-flex h-4 w-4 shrink-0 items-center justify-center" aria-hidden="true">
              <Check
                size={16}
                class={`transition-opacity duration-300 ${active ? 'opacity-100' : 'opacity-0'}`}
              />
            </span>
            {item.name}
          </button>
        {/each}
      </div>
    </div>
  </div>
</section>

<style>
  .materials-viewport {
    min-height: 620px;
    min-height: max(100vh, 620px);
  }

  @supports (height: 100dvh) {
    .materials-viewport {
      min-height: max(100dvh, 620px);
    }
  }

  /* Overlay netral: dasar tipis + gradien lokal di area teks atas dan pill bawah. */
  .materials-scrim {
    background:
      radial-gradient(
        ellipse 70% 52% at 22% 24%,
        rgba(0, 0, 0, 0.36) 0%,
        rgba(0, 0, 0, 0.12) 62%,
        rgba(0, 0, 0, 0) 100%
      ),
      linear-gradient(
        to bottom,
        rgba(0, 0, 0, 0.34) 0%,
        rgba(0, 0, 0, 0.2) 22%,
        rgba(0, 0, 0, 0.04) 46%,
        rgba(0, 0, 0, 0.06) 66%,
        rgba(0, 0, 0, 0.42) 100%
      );
  }

  @media (prefers-reduced-motion: no-preference) {
    .materials-text-enter {
      animation: materials-text-in 0.3s ease-in-out both;
    }

    @keyframes materials-text-in {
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
</style>
