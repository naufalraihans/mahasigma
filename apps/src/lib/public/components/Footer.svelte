<script lang="ts">
  import { ArrowUpRight } from 'lucide-svelte';
  import BrandMark from '#lib/shared/components/BrandMark.svelte';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import { FOOTER_BOTTOM_LINKS, FOOTER_GROUPS } from '#lib/public/footer-content.ts';

  const year = new Date().getFullYear();
</script>

<footer class="border-t border-border/70 bg-background">
  <h2 class="sr-only">Informasi dan tautan Mahasigma</h2>
  <div class="container-custom py-16 lg:py-20">
    <div class="mb-12 grid grid-cols-1 gap-12 lg:grid-cols-12 lg:gap-16">
      <div class="lg:col-span-4" data-reveal {@attach reveal()}>
        <a
          href="/"
          aria-label="Beranda Mahasigma"
          class="group mb-4 inline-flex min-h-11 items-center gap-3 rounded-xl focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          <BrandMark
            variant="full"
            height={32}
            loading="lazy"
            alt="Mahasigma"
            class="h-8 w-auto transition-transform duration-200 group-hover:scale-[1.03]"
          />
          <span class="text-2xl font-bold tracking-tight text-foreground">Mahasigma</span>
        </a>
        <p class="max-w-sm leading-relaxed text-muted-foreground">
          Belajar terarah, tumbuh berdampak. Temukan ruang belajar yang mendukung langkahmu.
        </p>
      </div>

      <div class="lg:col-span-8">
        <div class="grid grid-cols-1 gap-8 sm:grid-cols-3 lg:gap-12">
          {#each FOOTER_GROUPS as group, index (group.title)}
            <div data-reveal style={`--reveal-delay: ${index * 0.1}s`} {@attach reveal()}>
              <h3 class="mb-2 text-base font-semibold text-foreground">{group.title}</h3>
              <ul>
                {#each group.links as link (link.href)}
                  <li>
                    <a
                      href={link.href}
                      class="group inline-flex min-h-11 items-center text-sm text-muted-foreground transition-colors duration-200 hover:text-foreground lg:text-base"
                    >
                      {link.label}
                      <ArrowUpRight
                        size={14}
                        class="ml-1 text-secondary opacity-0 transition-opacity duration-200 group-hover:opacity-100"
                        aria-hidden="true"
                      />
                    </a>
                  </li>
                {/each}
              </ul>
            </div>
          {/each}
        </div>
      </div>
    </div>

    <div
      class="flex items-center justify-center border-t border-border/70 pb-4 pt-8"
      data-reveal
      style="--reveal-delay: 0.3s"
      {@attach reveal()}
    >
      <div
        class="flex flex-col items-center gap-1 text-center text-sm text-muted-foreground sm:flex-row sm:gap-6"
      >
        <p>&copy; {year} Mahasigma</p>
        <div class="flex flex-wrap items-center justify-center gap-x-4 sm:gap-x-6">
          {#each FOOTER_BOTTOM_LINKS as link (link.href)}
            <a
              href={link.href}
              class="inline-flex min-h-11 items-center transition-colors duration-200 hover:text-foreground"
            >
              {link.label}
            </a>
          {/each}
        </div>
      </div>
    </div>
  </div>
</footer>
