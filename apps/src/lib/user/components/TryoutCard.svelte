<script lang="ts">
  import { ArrowUpRight, Clock3, Lock } from 'lucide-svelte';
  import type { TryoutAccess } from '#lib/api/types.ts';
  import { formatScore } from '#lib/shared/format/number.ts';
  import { attemptStatusLabel } from '#lib/user/helpers.ts';
  import {
    formatTryoutDuration,
    tryoutAccessLabel,
    tryoutActionStatusLabel,
    tryoutCardAction,
    tryoutDetailHref,
    tryoutShopHref,
    tryoutWorkHref
  } from '#lib/user/tryout.ts';

  interface Props {
    tryout: TryoutAccess;
  }

  let { tryout }: Props = $props();

  const action = $derived(tryoutCardAction(tryout));
  const detailHref = $derived(tryoutDetailHref(tryout.slug));
  const actionHref = $derived(
    action === 'continue'
      ? tryoutWorkHref(tryout.slug)
      : action === 'start'
        ? detailHref
        : tryoutShopHref()
  );
  const actionLabel = $derived(
    action === 'continue' ? 'Lanjutkan' : action === 'start' ? 'Mulai' : 'Lihat paket'
  );
  const actionAria = $derived(
    action === 'continue'
      ? `Lanjutkan pengerjaan ${tryout.title}`
      : action === 'start'
        ? `Mulai tryout ${tryout.title}`
        : `Lihat paket untuk tryout ${tryout.title}`
  );
  const statusToneClass = $derived(
    action === 'continue'
      ? 'border-secondary-strong/40 bg-surface text-foreground'
      : action === 'start'
        ? 'border-primary/25 bg-primary/10 text-primary'
        : 'border-accent/70 bg-accent/25 text-accent-foreground'
  );
  const lastAttempt = $derived(tryout.last_attempt);

  const PRIMARY_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-5 py-2.5 text-sm font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
  const OUTLINE_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-input bg-card px-5 py-2.5 text-sm font-medium text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
</script>

<article class="flex h-full flex-col rounded-2xl border border-border bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.06)]">
  <div class="flex items-start justify-between gap-3">
    <div class="min-w-0">
      <p class="text-label text-muted-foreground">{tryoutAccessLabel(tryout.is_free)}</p>
      <h3 class="mt-1 break-words text-lg font-bold leading-snug text-foreground">
        <a
          href={detailHref}
          class="rounded-md underline-offset-4 transition-colors duration-200 hover:text-primary-hover hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          {tryout.title}
        </a>
      </h3>
    </div>
    <span
      class={`inline-flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-semibold ${statusToneClass}`}
    >
      {#if action === 'locked'}
        <Lock size={12} aria-hidden="true" />
      {/if}
      {tryoutActionStatusLabel(action)}
    </span>
  </div>

  {#if tryout.description}
    <p class="mt-2 line-clamp-3 text-sm leading-relaxed text-muted-foreground">
      {tryout.description}
    </p>
  {/if}

  <div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-muted-foreground">
    <span class="inline-flex items-center gap-1.5">
      <Clock3 size={15} class="text-secondary-strong" aria-hidden="true" />
      {formatTryoutDuration(tryout.duration_minutes)}
    </span>
    <span class="rounded-full border border-border bg-background px-3 py-0.5 text-xs font-semibold text-muted-foreground">
      {tryoutAccessLabel(tryout.is_free)}
    </span>
  </div>

  {#if lastAttempt && lastAttempt.status !== 'in_progress'}
    <p class="mt-3 text-xs text-muted-foreground">
      Attempt terakhir: {attemptStatusLabel(lastAttempt.status)} · Skor
      {formatScore(lastAttempt.score, '-')}
    </p>
  {/if}

  <div class="mt-auto flex flex-wrap items-center gap-3 pt-5">
    {#if action === 'locked'}
      <a href={actionHref} aria-label={actionAria} class={OUTLINE_BUTTON}>
        {actionLabel}
        <ArrowUpRight size={16} aria-hidden="true" />
      </a>
      <a
        href={detailHref}
        aria-label={`Lihat detail tryout ${tryout.title}`}
        class="inline-flex min-h-11 items-center rounded-full px-2 text-sm font-semibold text-primary underline-offset-4 transition-colors duration-200 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        Lihat detail
      </a>
    {:else}
      <a href={actionHref} aria-label={actionAria} class={PRIMARY_BUTTON}>
        {actionLabel}
        <ArrowUpRight size={16} aria-hidden="true" />
      </a>
    {/if}
  </div>
</article>
