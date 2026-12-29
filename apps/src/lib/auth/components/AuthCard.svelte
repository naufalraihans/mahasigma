<script lang="ts">
  import type { Snippet } from 'svelte';
  import BrandMark from '#lib/shared/components/BrandMark.svelte';

  interface Props {
    title: string;
    /** Bagian judul dengan bobot ringan italic + highlight kuning (pola landing). */
    titleAccent?: string;
    description?: string;
    children: Snippet;
    footer?: Snippet;
  }

  let { title, titleAccent, description, children, footer }: Props = $props();
</script>

<section class="w-full max-w-md" aria-labelledby="auth-heading">
  <div
    class="relative overflow-hidden rounded-card border border-border/70 bg-card p-6 shadow-card sm:p-8"
  >
    <div
      class="pointer-events-none absolute inset-x-0 top-0 h-1.5 bg-gradient-to-r from-primary via-secondary to-accent"
      aria-hidden="true"
    ></div>

    <div class="mb-6 flex flex-col items-center text-center sm:mb-7">
      <a
        href="/"
        aria-label="Beranda Mahasigma"
        class="inline-flex min-h-11 min-w-11 items-center justify-center rounded-2xl px-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <BrandMark
          variant="full"
          height={56}
          loading="eager"
          alt="Mahasigma"
          class="h-14 w-auto"
        />
      </a>

      <span class="mb-4 mt-1 flex w-fit items-center gap-1" aria-hidden="true">
        <span class="h-1 w-8 rounded-full bg-accent"></span>
        <span class="h-1 w-2.5 rounded-full bg-secondary"></span>
      </span>

      <h1
        id="auth-heading"
        class="text-balance text-2xl font-bold tracking-tight text-foreground sm:text-3xl"
      >
        {title}{#if titleAccent}{' '}<span class="accent-highlight font-light italic"
            >{titleAccent}</span
          >{/if}
      </h1>

      {#if description}
        <p class="mt-2.5 max-w-sm text-pretty text-sm leading-relaxed text-muted-foreground sm:text-base">
          {description}
        </p>
      {/if}
    </div>

    {@render children()}

    {#if footer}
      <div class="mt-6 border-t border-border pt-5 text-center text-sm leading-relaxed text-muted-foreground">
        {@render footer()}
      </div>
    {/if}
  </div>
</section>
