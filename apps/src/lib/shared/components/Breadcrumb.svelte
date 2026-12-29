<script lang="ts">
  import { ChevronRight } from 'lucide-svelte';
  import { withHomeBreadcrumb } from '#lib/public/nav-links.ts';

  interface BreadcrumbItem {
    label: string;
    href?: string;
  }

  interface Props {
    items: BreadcrumbItem[];
    /** Nama aksesibel landmark navigasi. */
    label?: string;
  }

  let { items, label = 'Breadcrumb' }: Props = $props();

  // Semua breadcrumb halaman public diawali "Beranda" → "/" agar mudah kembali ke landing.
  const resolvedItems = $derived(withHomeBreadcrumb(items));
</script>

{#if resolvedItems.length > 0}
  <nav aria-label={label} class="min-w-0">
    <ol class="flex flex-wrap items-center gap-x-1 gap-y-1 text-sm text-muted-foreground">
      {#each resolvedItems as item, index (index)}
        {@const isLast = index === resolvedItems.length - 1}
        <li class="flex min-w-0 items-center gap-1">
          {#if index > 0}
            <ChevronRight size={14} class="shrink-0 text-muted-foreground/70" aria-hidden="true" />
          {/if}
          {#if isLast}
            <span aria-current="page" class="min-w-0 break-words px-0.5 font-medium text-foreground">
              {item.label}
            </span>
          {:else if item.href}
            <a
              href={item.href}
              class="inline-flex min-h-11 min-w-0 items-center break-words rounded-md px-0.5 underline-offset-4 transition-colors duration-200 hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              {item.label}
            </a>
          {:else}
            <span class="min-w-0 break-words px-0.5">{item.label}</span>
          {/if}
        </li>
      {/each}
    </ol>
  </nav>
{/if}
