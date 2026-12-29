<script lang="ts">
  import { MoveHorizontal } from 'lucide-svelte';
  import { COLLECTION_CONTENT } from '#lib/public/landing-content.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import { attachDragX } from '#lib/shared/motion/drag.ts';

  const HINT_ID = 'collection-hint';

  // Overflow nyata diukur di klien lewat ResizeObserver (attachDragX):
  // drag, keyboard, region, dan hint hanya aktif saat track benar-benar overflow.
  let hasOverflow = $state(false);
  let dragActive = $state(false);

  function trackDrag(track: HTMLElement) {
    const viewport = track.closest<HTMLElement>('[data-collection-viewport]');
    if (!viewport) return;

    return attachDragX(track, viewport, {
      elastic: 0.1,
      onOverflowChange: (overflow) => {
        hasOverflow = overflow > 0;
      },
      onDragModeChange: (active) => {
        dragActive = active;
      }
    });
  }
</script>

<section class="surface-band overflow-hidden py-20 lg:py-32" aria-labelledby="collection-heading">
  <div class="mb-12">
    <div class="container-custom text-center" data-reveal {@attach reveal()}>
      <span class="mx-auto mb-5 flex w-fit items-center gap-1" aria-hidden="true">
        <span class="h-1 w-10 rounded-full bg-accent"></span>
        <span class="h-1 w-3 rounded-full bg-secondary"></span>
      </span>
      <h2
        id="collection-heading"
        class="mb-4 text-4xl font-normal tracking-tight text-foreground lg:text-6xl"
      >
        {COLLECTION_CONTENT.titleLead}{' '}
        <span class="accent-highlight font-light italic">{COLLECTION_CONTENT.titleAccent}</span>
      </h2>
      <p class="mx-auto max-w-2xl text-lg leading-relaxed text-muted-foreground">
        {COLLECTION_CONTENT.description}
      </p>
    </div>
  </div>

  <div class="relative">
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (region scroll horizontal harus bisa difokus untuk navigasi keyboard) -->
    <div
      data-collection-viewport
      role={hasOverflow ? 'region' : undefined}
      aria-label={hasOverflow ? 'Daftar topik belajar' : undefined}
      aria-describedby={hasOverflow ? HINT_ID : undefined}
      tabindex={hasOverflow ? 0 : undefined}
      class="overscroll-x-contain py-2 focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
      class:overflow-hidden={dragActive}
      class:overflow-x-auto={!dragActive}
      class:overflow-y-hidden={!dragActive}
    >
      <ul
        data-collection-track
        class={`flex w-max gap-6 px-6 will-change-transform sm:gap-8 sm:px-8 lg:px-12 ${
          hasOverflow ? '' : 'mx-auto'
        }`}
        {@attach trackDrag}
      >
        {#each COLLECTION_CONTENT.topics as topic (topic.id)}
          <li class="w-80 max-w-[80vw] shrink-0">
            <article class="group">
              <div
                class="relative mb-4 aspect-[4/5] overflow-hidden rounded-2xl bg-surface transition-transform duration-300 ease-main group-hover:scale-[1.02]"
              >
                <img
                  src={topic.image}
                  alt={topic.imageAlt}
                  width="800"
                  height="1000"
                  loading="lazy"
                  decoding="async"
                  draggable="false"
                  class="h-full w-full object-cover"
                />
                <!-- Overlay netral tipis ala template; foto tetap dominan. -->
                <div
                  class="absolute inset-0 bg-black/20 transition-colors duration-300 group-hover:bg-black/30"
                  aria-hidden="true"
                ></div>
                <span
                  class="absolute left-3 top-3 z-10 rounded-full bg-accent px-2.5 py-1 text-[11px] font-bold tracking-wider text-accent-foreground shadow-sm"
                >
                  {topic.code}
                </span>
                <div class="absolute inset-0 flex items-center justify-center p-6">
                  <div
                    class="text-center text-white opacity-90 transition-all duration-300 ease-main group-hover:scale-105 group-hover:opacity-100"
                  >
                    <h3
                      class="mb-2.5 text-2xl font-bold leading-tight tracking-wide drop-shadow-[0_2px_12px_rgba(0,0,0,0.55)] sm:text-3xl"
                    >
                      {topic.name}
                    </h3>
                    <p
                      class="inline-flex items-center rounded-full border border-white/25 bg-black/35 px-3 py-1 text-xs font-medium tracking-wide text-white backdrop-blur-sm sm:text-sm"
                    >
                      {topic.group} · {topic.questionCount} soal
                    </p>
                  </div>
                </div>
              </div>
            </article>
          </li>
        {/each}
      </ul>
    </div>
  </div>

  {#if hasOverflow}
    <div class="container-custom mt-6 text-center">
      <p
        id={HINT_ID}
        class="inline-flex items-center gap-2 rounded-full border border-border bg-white/70 px-4 py-2 text-sm text-muted-foreground"
      >
        <MoveHorizontal size={16} class="text-secondary" aria-hidden="true" />
        {COLLECTION_CONTENT.hint}
      </p>
    </div>
  {/if}
</section>
