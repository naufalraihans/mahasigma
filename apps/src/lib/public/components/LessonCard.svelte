<script lang="ts">
  import { ArrowUpRight } from 'lucide-svelte';
  import {
    resolveLessonDescription,
    type LessonCardItem
  } from '#lib/public/lesson-helpers.ts';

  interface Props {
    lesson: LessonCardItem;
    href: string;
    /** Label jenis materi di badge kartu, misal "Kategori" atau "Subtes". */
    label?: string;
    /** Posisi 0-based untuk nomor urut kartu; opsional. */
    index?: number;
  }

  let { lesson, href, label = 'Materi', index }: Props = $props();

  const numberLabel = $derived(
    typeof index === 'number' ? String(index + 1).padStart(2, '0') : null
  );
  const description = $derived(
    resolveLessonDescription(
      lesson.description,
      'Belum ada deskripsi untuk materi ini. Buka untuk melihat subtes dan bab yang tersedia.'
    )
  );
</script>

<article
  class="group relative flex h-full flex-col overflow-hidden rounded-card border border-border/70 bg-card p-6 shadow-[0_10px_40px_rgba(18,93,114,0.08)] transition-[transform,box-shadow,border-color] duration-300 ease-main hover:-translate-y-1 hover:border-primary/25 hover:shadow-card sm:p-7"
>
  <span
    class="pointer-events-none absolute inset-x-0 top-0 h-1.5 bg-gradient-to-r from-secondary via-secondary to-accent"
    aria-hidden="true"
  ></span>

  <div class="mb-5 flex items-center justify-between gap-3">
    <span
      class="inline-flex min-h-7 items-center gap-2 rounded-full bg-surface px-3 py-1 text-label text-foreground"
    >
      {#if numberLabel}
        <span class="tabular-nums">{numberLabel}</span>
        <span class="h-3 w-px bg-primary/20" aria-hidden="true"></span>
      {/if}
      {label}
    </span>
    <span
      class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full border border-border/70 bg-background text-primary transition-[background-color,color,border-color] duration-300 group-hover:border-primary group-hover:bg-primary group-hover:text-primary-foreground"
      aria-hidden="true"
    >
      <ArrowUpRight size={17} />
    </span>
  </div>

  <h2 class="text-xl font-bold leading-snug tracking-tight text-foreground sm:text-2xl">
    <a
      {href}
      class="break-words rounded-sm transition-colors duration-200 after:absolute after:inset-0 after:content-[''] group-hover:text-primary-hover focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
    >
      {lesson.name}
    </a>
  </h2>

  <p class="mt-3 flex-1 break-words text-[0.975rem] leading-relaxed text-muted-foreground">
    {description}
  </p>

  <span
    class="mt-6 inline-flex items-center gap-1.5 text-sm font-semibold text-primary"
    aria-hidden="true"
  >
    Buka materi
    <ArrowUpRight
      size={15}
      class="transition-transform duration-300 group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
    />
  </span>
</article>
