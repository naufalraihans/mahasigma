<script lang="ts">
  import { ArrowUpRight, Clock3, ShieldCheck, Star } from 'lucide-svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import { formatScore } from '#lib/shared/format/number.ts';
  import AttemptHistoryTable from '#lib/user/components/AttemptHistoryTable.svelte';
  import AttemptScoreChart from '#lib/user/components/AttemptScoreChart.svelte';
  import ScoreRing from '#lib/user/components/ScoreRing.svelte';
  import SubtestScoreBars from '#lib/user/components/SubtestScoreBars.svelte';
  import { scoredAttempts } from '#lib/user/score-visuals.ts';
  import { formatTryoutDuration } from '#lib/user/tryout.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const dashboard = $derived(data.dashboard);
  const attempts = $derived(dashboard.attempts ?? []);
  const scorePoints = $derived(scoredAttempts(attempts));
  const entitlements = $derived(dashboard.active_entitlements ?? []);
  const subtestScores = $derived(dashboard.subtest_scores ?? []);
  const accessibleTryouts = $derived((data.tryouts ?? []).filter((tryout) => tryout.has_access));
  const primaryTryout = $derived(accessibleTryouts[0] ?? null);

  function tryoutHref(slug: string): string {
    return `/tryout/${encodeURIComponent(slug)}`;
  }

  function expiryLabel(expiresAt: string | null): string {
    return expiresAt
      ? `Berlaku sampai ${formatDateTimeWIB(expiresAt)}`
      : 'Berlaku selamanya';
  }

  const CARD =
    'rounded-2xl border border-border bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.06)]';
  const LINK_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full bg-primary px-5 py-2.5 text-sm font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover active:bg-primary-active focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
  const OUTLINE_BUTTON =
    'inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-input bg-card px-5 py-2.5 text-sm font-medium text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring';
</script>

<SeoHead
  title="Dashboard | Mahasigma"
  description="Pantau progres tryout, skor per subtest, dan akses paket kamu di Mahasigma."
/>

<PageHeader title="Dashboard" titleAccent="belajarmu." />

<section aria-label="Ringkasan progres" class="mt-8 max-w-xl">
  <article class={CARD}>
    <div class="flex items-center justify-between gap-3">
      <p class="text-label text-muted-foreground">Skor terbaik</p>
      <span
        class="flex size-10 shrink-0 items-center justify-center rounded-full bg-surface text-primary"
        aria-hidden="true"
      >
        <Star size={20} />
      </span>
    </div>
    <div class="mt-4 flex flex-wrap items-center gap-x-5 gap-y-4">
      <ScoreRing score={dashboard.best_score} label="Skor terbaik" size={108} strokeWidth={10} />
      <div class="min-w-0 flex-1 basis-40">
        <p class="text-3xl font-bold tabular-nums text-foreground">
          {dashboard.best_score === null ? '-' : formatScore(dashboard.best_score)}
        </p>
        <p class="mt-1 text-sm leading-relaxed text-muted-foreground">
          {dashboard.best_score === null
            ? 'Belum ada attempt final yang dinilai.'
            : 'Skor maksimum dari attempt yang sudah selesai.'}
        </p>
      </div>
    </div>
  </article>
</section>

<div class="mt-8 grid gap-6 xl:grid-cols-12">
  <section class="min-w-0 xl:col-span-8" aria-labelledby="attempts-heading">
    <div class="mb-4 flex flex-wrap items-end justify-between gap-2">
      <div>
        <p class="text-label text-muted-foreground">Riwayat</p>
        <h2 id="attempts-heading" class="mt-1 text-xl font-bold tracking-tight text-foreground">
          Attempt terbaru
        </h2>
      </div>
      {#if attempts.length > 0}
        <p class="text-sm text-muted-foreground">Menampilkan {attempts.length} attempt terakhir</p>
      {/if}
    </div>

    {#if attempts.length > 0}
      {#if scorePoints.length > 0}
        <div class={`mb-4 ${CARD}`}>
          <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
            <div>
              <p class="text-label text-muted-foreground">Grafik</p>
              <h3 class="mt-1 text-base font-bold tracking-tight text-foreground">
                Tren skor attempt
              </h3>
            </div>
            <p class="text-xs text-muted-foreground">Skala 0-100</p>
          </div>
          <div class="mt-4">
            <AttemptScoreChart points={scorePoints} />
          </div>
        </div>
      {/if}
      <AttemptHistoryTable {attempts} resultLinks />
    {:else}
      {#snippet attemptEmptyAction()}
        <a href="/shop" class={LINK_BUTTON}>
          Lihat paket tryout
          <ArrowUpRight size={16} aria-hidden="true" />
        </a>
      {/snippet}
      <EmptyState
        title="Belum ada attempt"
        description="Kamu belum mengerjakan tryout apa pun. Pilih paket atau tryout gratis untuk mulai mengerjakan, lalu progres dan skormu akan muncul di sini."
        action={attemptEmptyAction}
      />
    {/if}
  </section>

  <section class="min-w-0 xl:col-span-4" aria-labelledby="subtest-heading">
    <div class={CARD}>
      <p class="text-label text-muted-foreground">Analisis</p>
      <h2 id="subtest-heading" class="mt-1 text-xl font-bold tracking-tight text-foreground">
        Skor per subtest
      </h2>
      <div class="mt-4">
        {#if subtestScores.length > 0}
          <SubtestScoreBars scores={subtestScores} />
        {:else}
          <p class="rounded-xl border border-dashed border-border bg-background px-4 py-6 text-sm leading-relaxed text-muted-foreground">
            Belum ada skor subtest. Selesaikan minimal satu tryout agar rata-rata skor per subtest
            tampil di sini.
          </p>
        {/if}
      </div>
    </div>
  </section>
</div>

<section class="mt-10" aria-labelledby="entitlements-heading">
  <div class="mb-4">
    <p class="text-label text-muted-foreground">Akses</p>
    <h2 id="entitlements-heading" class="mt-1 text-xl font-bold tracking-tight text-foreground">
      Entitlement aktif
    </h2>
  </div>

  {#if entitlements.length === 0}
    <div class="rounded-2xl border border-dashed border-border bg-card px-5 py-6">
      <p class="font-semibold text-foreground">Belum ada paket aktif</p>
      <p class="mt-1 max-w-2xl text-sm leading-relaxed text-muted-foreground">
        Paket yang kamu beli atau diberikan admin akan tampil di sini beserta masa berlakunya.
      </p>
      <a href="/shop" class={`mt-4 ${OUTLINE_BUTTON}`}>
        Lihat paket tryout
        <ArrowUpRight size={16} aria-hidden="true" />
      </a>
    </div>
  {:else}
    <div class="grid gap-4 md:grid-cols-2">
      {#each entitlements as entitlement (entitlement.id)}
        <article class={`flex flex-col ${CARD}`}>
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <p class="text-label text-muted-foreground">Paket aktif</p>
              <h3 class="mt-1 break-words text-lg font-bold text-foreground">
                Paket #{entitlement.package_id}
              </h3>
            </div>
            <span
              class="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-primary/25 bg-primary/10 px-3 py-1 text-xs font-semibold text-primary"
            >
              <ShieldCheck size={14} aria-hidden="true" />
              Aktif
            </span>
          </div>

          <dl class="mt-4 space-y-2 text-sm">
            <div class="flex flex-wrap justify-between gap-x-3 gap-y-1">
              <dt class="text-muted-foreground">Diberikan</dt>
              <dd class="text-foreground">
                <time datetime={entitlement.granted_at}>
                  {formatDateTimeWIB(entitlement.granted_at)}
                </time>
              </dd>
            </div>
            <div class="flex flex-wrap justify-between gap-x-3 gap-y-1">
              <dt class="text-muted-foreground">Masa berlaku</dt>
              <dd class="text-right text-foreground">{expiryLabel(entitlement.expires_at)}</dd>
            </div>
          </dl>

          <div class="mt-4 flex flex-wrap gap-3">
            {#if primaryTryout}
              <a
                href={tryoutHref(primaryTryout.slug)}
                aria-label={`Mulai tryout ${primaryTryout.title}`}
                class={LINK_BUTTON}
              >
                Mulai tryout
                <ArrowUpRight size={16} aria-hidden="true" />
              </a>
            {/if}
            {#if entitlement.order_id !== null}
              <a href={`/transaksi?order=${entitlement.order_id}`} class={OUTLINE_BUTTON}>
                Lihat transaksi
              </a>
            {/if}
          </div>
        </article>
      {/each}
    </div>
  {/if}
</section>

{#if accessibleTryouts.length > 0}
  <section class="mt-10" aria-labelledby="tryouts-heading">
    <div class="mb-4">
      <p class="text-label text-muted-foreground">Mulai belajar</p>
      <h2 id="tryouts-heading" class="mt-1 text-xl font-bold tracking-tight text-foreground">
        Tryout bisa dikerjakan
      </h2>
    </div>
    <ul class="grid gap-4 md:grid-cols-2">
      {#each accessibleTryouts as tryout (tryout.id)}
        <li class={`flex flex-col ${CARD}`}>
          <h3 class="break-words text-base font-bold text-foreground">{tryout.title}</h3>
          <p class="mt-1 inline-flex items-center gap-1.5 text-xs text-muted-foreground">
            <Clock3 size={14} aria-hidden="true" />
            {formatTryoutDuration(tryout.duration_minutes)}
          </p>
          <a
            href={tryoutHref(tryout.slug)}
            aria-label={`Mulai tryout ${tryout.title}`}
            class={`mt-4 w-fit ${OUTLINE_BUTTON}`}
          >
            Mulai tryout
            <ArrowUpRight size={16} aria-hidden="true" />
          </a>
        </li>
      {/each}
    </ul>
  </section>
{/if}
