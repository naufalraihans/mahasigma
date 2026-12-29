<script lang="ts">
  import ArrowUpRight from 'lucide-svelte/icons/arrow-up-right';
  import Clock3 from 'lucide-svelte/icons/clock-3';
  import Lock from 'lucide-svelte/icons/lock';
  import ShieldCheck from 'lucide-svelte/icons/shield-check';
  import { invalidateAll, goto } from '$app/navigation';
  import { page } from '$app/state';
  import { startAttempt } from '#lib/api/endpoints/tryout.ts';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import { loginHref } from '#lib/shared/validation/auth.ts';
  import { reset } from '#lib/stores/session.svelte.ts';
  import { clearActiveAttemptId, writeActiveAttemptId } from '#lib/user/active-attempt.ts';
  import AttemptHistoryTable from '#lib/user/components/AttemptHistoryTable.svelte';
  import PembahasanGate from '#lib/user/components/PembahasanGate.svelte';
  import {
    classifyTryoutError,
    formatTryoutDuration,
    orderedPublicSubtests,
    tryoutAccessLabel,
    tryoutActionStatusLabel,
    tryoutDetailAction,
    tryoutResultHref,
    tryoutShopHref,
    tryoutTotalDuration,
    tryoutWorkHref
  } from '#lib/user/tryout.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  const tryout = $derived(data.tryout);
  const slug = $derived(data.slug);
  const action = $derived(tryoutDetailAction(tryout));
  const attempts = $derived(tryout.attempts ?? []);
  const subtests = $derived(orderedPublicSubtests(tryout.subtests));
  const hasSubtests = $derived(subtests.length > 0);
  const totalDuration = $derived(tryoutTotalDuration(tryout));
  let starting = $state(false);
  let startError = $state('');

  const statusToneClass = $derived(
    action === 'continue'
      ? 'border-secondary-strong/40 bg-surface text-foreground'
      : action === 'start'
        ? 'border-primary/25 bg-primary/10 text-primary'
        : 'border-accent/70 bg-accent/25 text-accent-foreground'
  );
  const CARD = 'rounded-2xl border border-border bg-card p-5 shadow-[0_10px_40px_rgba(18,93,114,0.06)]';

  async function goTo(target: string): Promise<void> {
    try {
      await goto(target);
    } catch {
      window.location.assign(target);
    }
  }

  async function handleStart(): Promise<void> {
    if (starting) return;
    starting = true;
    startError = '';
    try {
      const attempt = await startAttempt(slug);
      writeActiveAttemptId(slug, attempt.id);
      if (attempt.status !== 'in_progress') {
        clearActiveAttemptId(slug);
        await goTo(tryoutResultHref(slug, attempt.id));
        return;
      }
      await goTo(tryoutWorkHref(slug));
    } catch (err) {
      const info = classifyTryoutError(err, 'Gagal memulai tryout. Coba lagi ya.');
      if (info.kind === 'unauthorized') {
        reset();
        await goto(loginHref({ next: `${page.url.pathname}${page.url.search}` }), { replace: true });
        return;
      }
      startError = info.message;
      if (info.kind === 'package_required' || info.kind === 'not_found') {
        await invalidateAll().catch(() => {});
      }
    } finally {
      starting = false;
    }
  }
</script>

<SeoHead
  title={`${tryout.title} | Mahasigma`}
  description={tryout.description ?? `Detail tryout ${tryout.title}: durasi, akses, dan pengerjaan.`}
/>
<div class="mx-auto w-full max-w-7xl px-4 py-8 sm:px-6 lg:px-8 lg:py-10">
  <PageHeader
    title={tryout.title}
    breadcrumbs={[{ label: 'Tryout', href: '/tryout' }, { label: tryout.title }]}
  />

<div class="mt-6 flex flex-wrap items-center gap-2.5">
  <span class={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-semibold ${statusToneClass}`}>
    {#if action === 'locked'}<Lock size={12} aria-hidden="true" />{/if}
    {tryoutActionStatusLabel(action)}
  </span>
  <span class="inline-flex items-center gap-1.5 rounded-full border border-border bg-card px-3 py-1 text-xs font-semibold text-muted-foreground">
    <Clock3 size={14} class="text-secondary-strong" aria-hidden="true" />
    {hasSubtests ? `Total ${formatTryoutDuration(totalDuration)}` : formatTryoutDuration(totalDuration)}
  </span>
  <span class="inline-flex items-center gap-1.5 rounded-full border border-border bg-card px-3 py-1 text-xs font-semibold text-muted-foreground">{tryoutAccessLabel(tryout.is_free)}</span>
</div>

<div class="mt-8 grid items-start gap-6 lg:grid-cols-12">
  <div class="min-w-0 space-y-6 lg:col-span-8">
    <section class={CARD} aria-labelledby="tryout-description-heading">
      <h2 id="tryout-description-heading" class="text-xl font-bold tracking-tight text-foreground">Tentang tryout</h2>
      <p class="mt-3 whitespace-pre-line break-words text-base leading-relaxed text-muted-foreground">
        {tryout.description ?? 'Belum ada deskripsi untuk tryout ini.'}
      </p>
    </section>

    {#if hasSubtests}
      <section class={CARD} aria-labelledby="tryout-subtests-heading">
        <h2 id="tryout-subtests-heading" class="text-xl font-bold tracking-tight text-foreground">Subtes &amp; durasi</h2>
        <p class="mt-2 text-sm leading-relaxed text-muted-foreground">
          Ditampilkan sesuai urutan pengerjaan. Setiap subtes memiliki durasi tersendiri.
        </p>
        <ol class="mt-4 space-y-2">
          {#each subtests as subtest, index (subtest.name)}
            <li class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-background px-4 py-3">
              <span class="flex min-w-0 items-start gap-3">
                <span class="grid size-7 shrink-0 place-items-center rounded-lg bg-surface text-xs font-bold text-secondary-strong" aria-hidden="true">{index + 1}</span>
                <span class="min-w-0 break-words text-sm font-semibold text-foreground">{subtest.name}</span>
              </span>
              <span class="shrink-0 text-sm font-medium text-muted-foreground">{formatTryoutDuration(subtest.duration_minutes)}</span>
            </li>
          {/each}
        </ol>
      </section>
    {/if}

    <!-- Hanya blok instruksi yang diminta main5 dihapus; workflow pengerjaan tetap di engine. -->
    {#if attempts.length > 0}
      <section aria-labelledby="tryout-attempts-heading">
        <div class="mb-4 flex flex-wrap items-end justify-between gap-2">
          <h2 id="tryout-attempts-heading" class="text-xl font-bold tracking-tight text-foreground">Riwayat pengerjaan</h2>
          <a href="/tryout?tab=riwayat" class="inline-flex min-h-11 items-center rounded-full px-2 text-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">Lihat semua riwayat</a>
        </div>
        <AttemptHistoryTable {attempts} resultLinks />
      </section>
    {/if}
  </div>

  <aside class="min-w-0 lg:col-span-4">
    <section class={`${CARD} lg:sticky lg:top-6`} aria-labelledby="tryout-action-heading">
      <h2 id="tryout-action-heading" class="text-xl font-bold tracking-tight text-foreground">Status pengerjaan</h2>
      <dl class="mt-4 space-y-2 text-sm">
        <div class="flex flex-wrap justify-between gap-x-3 gap-y-1"><dt class="text-muted-foreground">Durasi total</dt><dd class="font-medium text-foreground">{formatTryoutDuration(totalDuration)}</dd></div>
        {#if hasSubtests}<div class="flex flex-wrap justify-between gap-x-3 gap-y-1"><dt class="text-muted-foreground">Subtes</dt><dd class="font-medium text-foreground">{subtests.length} subtes berurutan</dd></div>{/if}
        <div class="flex flex-wrap justify-between gap-x-3 gap-y-1"><dt class="text-muted-foreground">Jenis</dt><dd class="font-medium text-foreground">{tryoutAccessLabel(tryout.is_free)}</dd></div>
        <div class="flex flex-wrap justify-between gap-x-3 gap-y-1"><dt class="text-muted-foreground">Akses</dt><dd class="font-medium text-foreground">{action === 'locked' ? 'Perlu paket aktif' : 'Sudah bisa dikerjakan'}</dd></div>
      </dl>

      {#if action === 'locked'}
        <div class="mt-4 rounded-xl border border-accent/70 bg-accent/25 p-4 text-sm leading-relaxed text-accent-foreground">
          <p class="flex items-start gap-2 font-semibold"><Lock size={16} class="mt-0.5 shrink-0" aria-hidden="true" />Perlu paket aktif</p>
          <p class="mt-1 pl-6">Tryout ini baru bisa dikerjakan setelah kamu punya paket yang mencakupnya.</p>
        </div>
        <a href={tryoutShopHref()} class="mt-4 inline-flex min-h-11 w-full items-center justify-center rounded-full bg-primary px-5 text-sm font-medium text-primary-foreground hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">Lihat paket tryout<ArrowUpRight size={16} class="ml-2" aria-hidden="true" /></a>
      {:else}
        <Button onclick={handleStart} loading={starting} class="mt-4 w-full">
          {action === 'continue' ? 'Lanjutkan pengerjaan' : 'Mulai tryout'}
          <ArrowUpRight size={16} aria-hidden="true" />
        </Button>
        <p class="mt-3 text-xs leading-relaxed text-muted-foreground">
          {action === 'continue' ? 'Lanjutkan attempt dan jawaban tersimpan dari server.' : 'Timer pengerjaan dihitung oleh server.'}
        </p>
      {/if}

      <div class="mt-4 border-t border-border pt-4">
        <PembahasanGate {slug} {attempts} />
      </div>

      {#if startError}<ErrorBanner class="mt-4" title="Tidak bisa memulai" message={startError} />{/if}
      {#if action !== 'locked'}
        <p class="mt-5 flex items-start gap-2 border-t border-border pt-4 text-xs leading-relaxed text-muted-foreground"><ShieldCheck size={14} class="mt-0.5 shrink-0 text-secondary-strong" aria-hidden="true" /><span>Jawaban otomatis tersimpan selama kamu mengerjakan.</span></p>
      {/if}
    </section>
  </aside>
</div>
</div>
