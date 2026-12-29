<script lang="ts">
  import { ChevronLeft, ChevronRight } from 'lucide-svelte';

  interface Props {
    /** Halaman aktif (1-based); nilai di luar rentang akan dijepit. */
    page: number;
    /** Jumlah total halaman dari `meta.total_pages`; kontrol tidak dirender bila <= 1. */
    pageCount: number;
    /**
     * Bila diisi, setiap kontrol halaman menjadi tautan `<a href>` (URL shareable).
     * Bila tidak diisi, kontrol berupa tombol yang memanggil `onChange`.
     */
    hrefFor?: (page: number) => string;
    onChange?: (page: number) => void;
    /** Nama aksesibel landmark navigasi. */
    label?: string;
  }

  let { page, pageCount, hrefFor, onChange, label = 'Paginasi' }: Props = $props();

  type PageItem = number | 'start-ellipsis' | 'end-ellipsis';

  const totalPages = $derived(
    Math.max(1, Math.floor(Number.isFinite(pageCount) ? pageCount : 1))
  );
  const current = $derived(
    Math.min(totalPages, Math.max(1, Math.floor(Number.isFinite(page) ? page : 1)))
  );

  const items = $derived.by<PageItem[]>(() => {
    if (totalPages <= 7) {
      return Array.from({ length: totalPages }, (_, index) => index + 1);
    }

    const result: PageItem[] = [1];
    const start = Math.max(2, current - 1);
    const end = Math.min(totalPages - 1, current + 1);

    if (start > 2) result.push('start-ellipsis');
    for (let p = start; p <= end; p += 1) result.push(p);
    if (end < totalPages - 1) result.push('end-ellipsis');
    result.push(totalPages);
    return result;
  });

  function selectPage(target: number, event: MouseEvent) {
    if (!hrefFor) event.preventDefault();
    if (!onChange || target < 1 || target > totalPages || target === current) return;
    if (!hrefFor) onChange(target);
  }

  const BASE_ITEM =
    'inline-flex h-11 min-w-11 items-center justify-center gap-1.5 rounded-full px-3 text-sm font-semibold transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
  const LINK_ITEM = `${BASE_ITEM} border border-border/70 bg-card text-foreground hover:border-primary/30 hover:bg-surface`;
  const ACTIVE_ITEM = `${BASE_ITEM} bg-primary px-4 text-primary-foreground shadow-sm`;
  const DISABLED_ITEM = `${BASE_ITEM} border border-border/60 bg-card/60 text-muted-foreground opacity-60`;
</script>

{#if totalPages > 1}
  <nav aria-label={label} class="mt-10 flex flex-col items-center gap-3 sm:mt-12">
    <p class="text-sm text-muted-foreground">Halaman {current} dari {totalPages}</p>

    <ul class="flex max-w-full flex-wrap items-center justify-center gap-2">
      <li>
        {#if current > 1}
          {#if hrefFor}
            <a
              href={hrefFor(current - 1)}
              rel="prev"
              aria-label="Halaman sebelumnya"
              class={`${LINK_ITEM} px-4`}
              onclick={(event) => selectPage(current - 1, event)}
            >
              <ChevronLeft size={16} aria-hidden="true" />
              <span class="hidden sm:inline">Sebelumnya</span>
            </a>
          {:else}
            <button
              type="button"
              aria-label="Halaman sebelumnya"
              class={`${LINK_ITEM} px-4`}
              onclick={(event) => selectPage(current - 1, event)}
            >
              <ChevronLeft size={16} aria-hidden="true" />
              <span class="hidden sm:inline">Sebelumnya</span>
            </button>
          {/if}
        {:else}
          <span aria-disabled="true" class={`${DISABLED_ITEM} px-4`}>
            <ChevronLeft size={16} aria-hidden="true" />
            <span class="hidden sm:inline">Sebelumnya</span>
          </span>
        {/if}
      </li>

      {#each items as item (item)}
        <li>
          {#if typeof item === 'number'}
            {#if item === current}
              <span aria-current="page" aria-label={`Halaman ${item}, halaman aktif`} class={ACTIVE_ITEM}>
                {item}
              </span>
            {:else if hrefFor}
              <a
                href={hrefFor(item)}
                aria-label={`Halaman ${item}`}
                class={LINK_ITEM}
                onclick={(event) => selectPage(item, event)}
              >
                {item}
              </a>
            {:else}
              <button
                type="button"
                aria-label={`Halaman ${item}`}
                class={LINK_ITEM}
                onclick={(event) => selectPage(item, event)}
              >
                {item}
              </button>
            {/if}
          {:else}
            <span
              class="inline-flex h-11 w-7 items-center justify-center text-sm text-muted-foreground"
              aria-hidden="true"
            >
              …
            </span>
          {/if}
        </li>
      {/each}

      <li>
        {#if current < totalPages}
          {#if hrefFor}
            <a
              href={hrefFor(current + 1)}
              rel="next"
              aria-label="Halaman berikutnya"
              class={`${LINK_ITEM} px-4`}
              onclick={(event) => selectPage(current + 1, event)}
            >
              <span class="hidden sm:inline">Berikutnya</span>
              <ChevronRight size={16} aria-hidden="true" />
            </a>
          {:else}
            <button
              type="button"
              aria-label="Halaman berikutnya"
              class={`${LINK_ITEM} px-4`}
              onclick={(event) => selectPage(current + 1, event)}
            >
              <span class="hidden sm:inline">Berikutnya</span>
              <ChevronRight size={16} aria-hidden="true" />
            </button>
          {/if}
        {:else}
          <span aria-disabled="true" class={`${DISABLED_ITEM} px-4`}>
            <span class="hidden sm:inline">Berikutnya</span>
            <ChevronRight size={16} aria-hidden="true" />
          </span>
        {/if}
      </li>
    </ul>
  </nav>
{/if}
