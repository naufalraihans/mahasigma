<script lang="ts">
  import { ArrowRight } from 'lucide-svelte';
  import type { LessonChapterSummary } from '#lib/api/types.ts';

  interface Props {
    /** Bab dalam urutan dari API; jangan disortir ulang. */
    chapters: LessonChapterSummary[];
    /** Path dasar subtes, misal `/lessons/persiapan-snbt/penalaran-umum`. */
    basePath: string;
    /** Id bab yang sedang dibuka, bila daftar dipakai di halaman detail. */
    currentId?: number | null;
  }

  let { chapters, basePath, currentId = null }: Props = $props();

  const normalizedBase = $derived(basePath.replace(/\/+$/, ''));
</script>

{#if chapters.length > 0}
  <ol class="space-y-3">
    {#each chapters as chapter, index (chapter.id)}
      {@const href = `${normalizedBase}/${encodeURIComponent(chapter.slug)}`}
      {@const isCurrent = currentId !== null && chapter.id === currentId}
      <li>
        <a
          {href}
          aria-current={isCurrent ? 'page' : undefined}
          class={`group flex min-h-14 items-center gap-4 rounded-2xl border px-4 py-3.5 transition-[background-color,border-color,box-shadow,transform] duration-200 ease-main focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:px-5 ${
            isCurrent
              ? 'border-primary bg-surface shadow-sm'
              : 'border-border/70 bg-card shadow-[0_6px_24px_rgba(18,93,114,0.06)] hover:border-primary/25 hover:bg-surface/50'
          }`}
        >
          <span
            class={`inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-xl text-sm font-bold tabular-nums transition-colors duration-200 ${
              isCurrent
                ? 'bg-primary text-primary-foreground'
                : 'bg-surface text-foreground group-hover:bg-primary group-hover:text-primary-foreground'
            }`}
            aria-hidden="true"
          >
            {String(index + 1).padStart(2, '0')}
          </span>

          <span class="min-w-0 flex-1">
            <span class="block text-xs font-medium uppercase tracking-[0.12em] text-muted-foreground">
              Bab {index + 1}{#if isCurrent} · Sedang dibuka{/if}
            </span>
            <span
              class="mt-1 block break-words text-base font-semibold leading-snug text-foreground sm:text-lg"
            >
              {chapter.title}
            </span>
          </span>

          <span
            class="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full border border-border/70 bg-background text-primary transition-[background-color,color,border-color] duration-200 group-hover:border-primary group-hover:bg-primary group-hover:text-primary-foreground"
            aria-hidden="true"
          >
            <ArrowRight size={16} />
          </span>
        </a>
      </li>
    {/each}
  </ol>
{/if}
