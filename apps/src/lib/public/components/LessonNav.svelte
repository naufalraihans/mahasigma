<script lang="ts">
  import { Check } from 'lucide-svelte';
  import type { LessonNavItem } from '#lib/public/lesson-helpers.ts';

  interface Props {
    /** Daftar bab dalam urutan tampil, sudah membawa href masing-masing. */
    lessons: LessonNavItem[];
    currentId: number;
    /** Nama aksesibel landmark navigasi. */
    label?: string;
    /** Judul kecil di dalam panel navigasi. */
    title?: string;
  }

  let {
    lessons,
    currentId,
    label = 'Daftar bab materi',
    title = 'Daftar bab'
  }: Props = $props();
</script>

<nav aria-label={label} class="lg:sticky lg:top-24">
  <div
    class="rounded-2xl border border-border/70 bg-card p-4 shadow-[0_10px_40px_rgba(18,93,114,0.08)] sm:p-5"
  >
    <div class="mb-4 flex items-center gap-2.5 px-2">
      <span class="flex items-center gap-1" aria-hidden="true">
        <span class="h-1 w-6 rounded-full bg-accent"></span>
        <span class="h-1 w-2 rounded-full bg-secondary"></span>
      </span>
      <h2 class="text-label text-muted-foreground">{title}</h2>
    </div>

    {#if lessons.length > 0}
      <ol class="space-y-1.5 lg:max-h-[calc(100dvh-12rem)] lg:overflow-y-auto lg:pr-1">
        {#each lessons as lesson, index (lesson.id)}
          {@const isCurrent = lesson.id === currentId}
          <li>
            <a
              href={lesson.href}
              aria-current={isCurrent ? 'page' : undefined}
              class={`flex min-h-11 items-center gap-3 rounded-xl px-3 py-2.5 text-sm transition-colors duration-200 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                isCurrent
                  ? 'bg-primary font-semibold text-primary-foreground shadow-sm'
                  : 'text-muted-foreground hover:bg-surface hover:text-foreground'
              }`}
            >
              <span
                class={`inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-xs font-bold tabular-nums ${
                  isCurrent
                    ? 'bg-white/15 text-primary-foreground'
                    : 'bg-surface text-foreground'
                }`}
                aria-hidden="true"
              >
                {index + 1}
              </span>
              <span class="min-w-0 flex-1 break-words leading-snug">
                {lesson.title}{#if isCurrent}<span class="sr-only"> (sedang dibuka)</span>{/if}
              </span>
              {#if isCurrent}
                <Check size={15} class="shrink-0" aria-hidden="true" />
              {/if}
            </a>
          </li>
        {/each}
      </ol>
    {/if}
  </div>
</nav>
