<script lang="ts">
  import type { Snippet } from 'svelte';
  import Breadcrumb from './Breadcrumb.svelte';

  interface BreadcrumbItem {
    label: string;
    href?: string;
  }

  interface Props {
    title: string;
    /** Bagian judul dengan bobot ringan italic + highlight accent, mengikuti pola heading landing. */
    titleAccent?: string;
    description?: string;
    breadcrumbs?: BreadcrumbItem[];
    actions?: Snippet;
  }

  let {
    title,
    titleAccent,
    description,
    breadcrumbs = [],
    actions
  }: Props = $props();
</script>

<header class="min-w-0">
  {#if breadcrumbs.length > 0}
    <div class="mb-5">
      <Breadcrumb items={breadcrumbs} />
    </div>
  {/if}

  <div class="flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
    <div class="min-w-0 max-w-3xl">
      <span class="mb-5 flex w-fit items-center gap-1" aria-hidden="true">
        <span class="h-1 w-10 rounded-full bg-accent"></span>
        <span class="h-1 w-3 rounded-full bg-secondary"></span>
      </span>
      <h1
        class="break-words text-4xl font-bold leading-tight tracking-tight text-foreground sm:text-5xl lg:text-6xl"
      >
        {title}{#if titleAccent}{' '}<span class="accent-highlight font-light italic">{titleAccent}</span>{/if}
      </h1>
      {#if description}
        <p class="mt-4 max-w-2xl text-lg leading-relaxed text-muted-foreground">{description}</p>
      {/if}
    </div>

    {#if actions}
      <div class="flex shrink-0 flex-wrap items-center gap-3">
        {@render actions()}
      </div>
    {/if}
  </div>
</header>
