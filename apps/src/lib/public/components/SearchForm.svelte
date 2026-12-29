<script lang="ts">
  import { Search, X } from 'lucide-svelte';

  interface Props {
    /** Endpoint form GET, misal `/blog`. */
    action: string;
    query?: string;
    label?: string;
    placeholder?: string;
    submitLabel?: string;
    /** Nilai query tambahan yang dipertahankan (misal `per_page`). */
    hidden?: Record<string, string | number | undefined | null>;
    /** Href tombol reset; null/undefined menyembunyikan tombol reset. */
    clearHref?: string | null;
    clearLabel?: string;
    id?: string;
    name?: string;
  }

  let {
    action,
    query = '',
    label = 'Cari',
    placeholder = 'Tulis kata kunci',
    submitLabel = 'Cari',
    hidden = {},
    clearHref = null,
    clearLabel = 'Reset',
    id = 'search-query',
    name = 'q'
  }: Props = $props();

  const hiddenEntries = $derived(
    Object.entries(hidden).filter(
      (entry): entry is [string, string | number] =>
        entry[1] !== undefined && entry[1] !== null && String(entry[1]).trim() !== ''
    )
  );
</script>

<form method="GET" {action} class="flex flex-col gap-3 sm:flex-row sm:items-end" role="search">
  <div class="min-w-0 flex-1">
    <label for={id} class="mb-2 block text-sm font-medium text-foreground">{label}</label>
    <div class="relative">
      <Search
        size={17}
        class="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <input
        {id}
        type="search"
        {name}
        value={query}
        {placeholder}
        autocomplete="off"
        class="min-h-11 w-full rounded-full border border-input bg-card py-3 pl-11 pr-4 text-base text-foreground placeholder:text-muted-foreground transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      />
    </div>
  </div>

  {#each hiddenEntries as [key, value] (key)}
    <input type="hidden" name={key} value={String(value)} />
  {/each}

  <div class="flex flex-wrap items-center gap-3">
    <button
      type="submit"
      class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <Search size={16} aria-hidden="true" />
      {submitLabel}
    </button>

    {#if clearHref}
      <a
        href={clearHref}
        class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-input bg-card px-5 py-3 font-medium text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <X size={16} aria-hidden="true" />
        {clearLabel}
      </a>
    {/if}
  </div>
</form>
