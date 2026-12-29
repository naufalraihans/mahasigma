<script lang="ts">
  import { Search, X } from 'lucide-svelte';

  interface Props {
    q?: string;
    province?: string;
    perPage?: number;
    defaultPerPage?: number;
    /** Href reset; default `/kampus`. */
    resetHref?: string;
  }

  let {
    q = '',
    province = '',
    perPage = 20,
    defaultPerPage = 20,
    resetHref = '/kampus'
  }: Props = $props();

  const hasActiveFilter = $derived(Boolean(q.trim() || province.trim()));
  const keepPerPage = $derived(Number.isFinite(perPage) && perPage !== defaultPerPage);
</script>

<form
  method="GET"
  action="/kampus"
  class="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] md:items-end"
  role="search"
  aria-label="Filter kampus"
>
  <div class="min-w-0">
    <label for="kampus-q" class="mb-2 block text-sm font-medium text-foreground">Cari kampus</label>
    <div class="relative">
      <Search
        size={17}
        class="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-muted-foreground"
        aria-hidden="true"
      />
      <input
        id="kampus-q"
        type="search"
        name="q"
        value={q}
        placeholder="Nama kampus atau singkatan"
        autocomplete="off"
        class="min-h-11 w-full rounded-full border border-input bg-card py-3 pl-11 pr-4 text-base text-foreground placeholder:text-muted-foreground transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      />
    </div>
  </div>

  <div class="min-w-0">
    <label for="kampus-province" class="mb-2 block text-sm font-medium text-foreground">Provinsi</label>
    <input
      id="kampus-province"
      type="text"
      name="province"
      value={province}
      placeholder="Contoh: DKI Jakarta"
      autocomplete="off"
      class="min-h-11 w-full rounded-full border border-input bg-card px-4 py-3 text-base text-foreground placeholder:text-muted-foreground transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    />
  </div>

  {#if keepPerPage}
    <input type="hidden" name="per_page" value={perPage} />
  {/if}

  <div class="flex flex-wrap items-center gap-3 md:justify-end">
    <button
      type="submit"
      class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <Search size={16} aria-hidden="true" />
      Terapkan filter
    </button>

    {#if hasActiveFilter}
      <a
        href={resetHref}
        class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-input bg-card px-5 py-3 font-medium text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <X size={16} aria-hidden="true" />
        Reset filter
      </a>
    {/if}
  </div>
</form>
