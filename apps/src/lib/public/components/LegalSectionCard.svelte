<script lang="ts">
  import { Cookie, FileText, ShieldCheck } from 'lucide-svelte';
  import type { AboutLegalSectionId } from '#lib/public/about-content.ts';
  import type { AboutLegalSection } from '#lib/public/about-content.ts';

  interface Props {
    section: AboutLegalSection;
  }

  let { section }: Props = $props();

  const SECTION_ICONS: Record<AboutLegalSectionId, typeof ShieldCheck> = {
    privasi: ShieldCheck,
    ketentuan: FileText,
    cookie: Cookie
  };

  const SectionIcon = $derived(SECTION_ICONS[section.id]);
</script>

<section
  id={section.id}
  aria-labelledby={`${section.id}-heading`}
  class="scroll-mt-24 rounded-card border border-border/70 bg-card p-6 shadow-[0_10px_40px_rgba(18,93,114,0.07)] sm:p-8 lg:scroll-mt-28 lg:p-10"
>
  <div class="flex items-start gap-4">
    <span
      class="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-surface text-primary"
      aria-hidden="true"
    >
      <SectionIcon size={20} />
    </span>
    <div class="min-w-0">
      <p class="text-label text-muted-foreground">{section.label}</p>
      <h2
        id={`${section.id}-heading`}
        class="mt-2 text-2xl font-bold tracking-tight text-foreground sm:text-3xl"
      >
        {section.title}
        <span class="accent-highlight font-light italic">{section.titleAccent}</span>
      </h2>
      <p class="mt-3 leading-relaxed text-muted-foreground">{section.summary}</p>
    </div>
  </div>

  <div class="mt-7 space-y-7">
    {#each section.blocks as block, blockIndex (blockIndex)}
      <div class="space-y-3">
        {#if block.heading}
          <h3 class="text-lg font-bold tracking-tight text-foreground">{block.heading}</h3>
        {/if}

        {#each block.paragraphs ?? [] as paragraph (paragraph)}
          <p class="leading-relaxed text-muted-foreground">{paragraph}</p>
        {/each}

        {#if block.items?.length}
          <ul class="space-y-2.5">
            {#each block.items as item (item)}
              <li class="flex gap-3 leading-relaxed text-muted-foreground">
                <span
                  class="mt-2.5 h-1.5 w-1.5 shrink-0 rounded-full bg-secondary-strong"
                  aria-hidden="true"
                ></span>
                <span class="min-w-0 break-words">{item}</span>
              </li>
            {/each}
          </ul>
        {/if}

        {#if block.codes?.length}
          <ul class="space-y-3">
            {#each block.codes as item (item.name)}
              <li class="rounded-2xl border border-border/70 bg-background p-4 sm:p-5">
                <code
                  class="inline-block rounded-md bg-surface px-2.5 py-1 font-mono text-sm font-semibold text-foreground"
                >
                  {item.name}
                </code>
                <p class="mt-3 break-words leading-relaxed text-muted-foreground">
                  {item.description}
                </p>
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {/each}
  </div>
</section>
