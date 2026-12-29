<script lang="ts">
  import BarChart3 from 'lucide-svelte/icons/bar-chart-3';
  import ChevronLeft from 'lucide-svelte/icons/chevron-left';
  import ChevronRight from 'lucide-svelte/icons/chevron-right';
  import BookOpen from 'lucide-svelte/icons/book-open';
  import { goto } from '$app/navigation';
  import { tick } from 'svelte';
  import Button from '#lib/shared/components/Button.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import ReviewQuestionCard from '#lib/user/components/ReviewQuestionCard.svelte';
  import ReviewNavigator from '#lib/user/components/ReviewNavigator.svelte';
  import { attemptProblemCopy, summarizeReviewItems } from '#lib/user/attempt-view.ts';
  import { reviewQuestionHref, selectReviewQuestion } from '#lib/user/review-page.ts';
  import { tryoutDetailHref, tryoutResultHref } from '#lib/user/tryout.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let navigating = $state(false);
  const review = $derived(data.state === 'ready' ? data.review : null);
  const selection = $derived(review
    ? selectReviewQuestion(review, String(review.attempt_id), data.selectedQuestion ?? null, data.selectedNumber === undefined || data.selectedNumber === null ? null : String(data.selectedNumber))
    : null);
  const problemCopy = $derived(data.state === 'problem'
    ? attemptProblemCopy(data.problem, 'review', data.detail)
    : null);
  // Loader memperbarui pilihan setelah URL berubah, termasuk reset subtes.
  async function showQuestion(subtestId: string, number: number): Promise<void> {
    if (!review || navigating) return;
    navigating = true;
    const target = reviewQuestionHref(review.tryout.slug, review.attempt_id, subtestId, number);
    try {
      await goto(target, { reset: false });
      await tick();
      const card = document.getElementById(`soal-${number}`);
      const top = card?.getBoundingClientRect().top;
      // Jumlah soal dapat berubah saat pindah subtes; jangan menumpuk scroll lama.
      if (top !== undefined && (top < 0 || top > window.innerHeight)) {
        window.scrollTo({ top: 0, behavior: 'instant' });
      }
      card?.focus({ preventScroll: true });
    } finally {
      navigating = false;
    }
  }
  function changeSubtest(event: Event): void {
    const subtestId = (event.currentTarget as HTMLSelectElement).value;
    void showQuestion(subtestId, 1);
  }
</script>

<SeoHead
  title={review ? `Pembahasan ${review.tryout.title} | Mahasigma` : 'Pembahasan belum tersedia | Mahasigma'}
  description="Tinjau soal, jawaban, dan pembahasan satu per satu dari attempt yang sudah diselesaikan."
/>
<svelte:head><meta name="robots" content="noindex" /></svelte:head>

{#if data.state !== 'ready' || !selection || !review}
  <div class="mx-auto w-full max-w-4xl px-4 py-10 sm:px-6">
    <PageHeader title="Pembahasan tryout" breadcrumbs={[{ label: 'Tryout', href: '/tryout' }, { label: 'Pembahasan' }]} />
    <ErrorBanner title={problemCopy?.title ?? 'Pembahasan belum tersedia'} message={problemCopy?.description ?? 'Muat ulang atau kembali ke detail tryout.'} />
    <a class="mt-6 inline-flex min-h-11 items-center rounded-full border border-input px-5 text-sm font-semibold" href={tryoutDetailHref(data.slug ?? '')}>Kembali ke detail tryout</a>
  </div>
{:else if selection.state !== 'ready'}
  <div class="mx-auto w-full max-w-4xl px-4 py-10 sm:px-6">
    <ErrorBanner
      title={selection.state === 'empty' ? 'Belum ada soal untuk dibahas' : 'Attempt tidak cocok'}
      message={selection.state === 'empty' ? 'Server belum mengembalikan soal untuk attempt final ini.' : 'Parameter attempt tidak valid. Buka ulang pembahasan dari detail untuk menggunakan attempt finalmu.'}
    />
    <a class="mt-6 inline-flex min-h-11 items-center rounded-full border border-input px-5 text-sm font-semibold" href={tryoutDetailHref(data.slug ?? '')}>Kembali ke detail tryout</a>
  </div>
{:else}
  {@const summary = summarizeReviewItems(review.items)}
  {#snippet resultAction()}
    <a href={tryoutResultHref(review.tryout.slug, review.attempt_id)} class="inline-flex min-h-11 items-center justify-center gap-2 rounded-full border border-input bg-card px-5 py-2.5 text-sm font-medium text-foreground hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"><BarChart3 size={16} aria-hidden="true" /> Lihat hasil</a>
  {/snippet}
  {@const activeItems = selection.group.items}
  <div class="mx-auto w-full max-w-7xl px-4 py-8 sm:px-6 lg:px-8 lg:py-10">
    <PageHeader
      title="Pembahasan tryout"
      description={`${review.tryout.title} · Evaluasi jawabanmu satu soal dalam satu waktu.`}
      breadcrumbs={[
        { label: 'Tryout', href: '/tryout' },
        { label: review.tryout.title, href: tryoutDetailHref(review.tryout.slug) },
        { label: 'Pembahasan' }
      ]}
      actions={resultAction}
    />

    <section class="mt-6 rounded-2xl border border-border bg-surface p-5" aria-label="Ringkasan attempt">
      <div class="flex flex-wrap items-center gap-x-5 gap-y-2 text-xs text-muted-foreground">
        <span class="font-semibold text-foreground">Attempt #{review.attempt_id} sudah selesai</span>
        <span>{summary.total} soal</span>
        <span>{summary.correct} benar</span>
        <span>{summary.wrong} salah</span>
        <span>{summary.empty} kosong</span>
      </div>
      <p class="mt-2 text-xs leading-relaxed text-muted-foreground">Kunci dan pembahasan hanya tersedia dari respons attempt final. Jawaban di halaman ini tidak dapat diubah.</p>
    </section>

    <section class="mt-5" aria-label="Pilih subtes pembahasan">
      <div class="mb-3 flex items-center justify-between gap-4">
        <h2 class="text-sm font-semibold text-foreground">Subtes</h2>
        <span class="text-xs text-muted-foreground">{selection.groups.length} subtes · {review.items.length} soal</span>
      </div>
      <div class="hidden gap-2 overflow-x-auto pb-1 lg:flex" role="group" aria-label="Subtes yang ditinjau">
        {#each selection.groups as group (group.id)}
          <button
            type="button"
            aria-pressed={selection.group.id === group.id}
            onclick={() => void showQuestion(group.id, 1)}
            class={`min-h-11 shrink-0 rounded-xl border px-4 text-sm font-semibold transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${selection.group.id === group.id ? 'border-primary bg-primary text-primary-foreground' : 'border-border bg-surface text-foreground hover:bg-muted'}`}
          >{group.name} <span class={`ml-1 text-xs ${selection.group.id === group.id ? 'text-primary-foreground/80' : 'text-muted-foreground'}`}>{group.items.length} soal</span></button>
        {/each}
      </div>
      <label class="block text-xs font-semibold text-muted-foreground lg:hidden">
        Subtes aktif
        <select value={selection.group.id} onchange={changeSubtest} class="mt-2 block min-h-11 w-full rounded-xl border border-border bg-surface px-3 text-sm text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
          {#each selection.groups as group (group.id)}<option value={group.id}>{group.name} · {group.items.length} soal</option>{/each}
        </select>
      </label>
    </section>

    <div class="mt-5 grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_280px]">
      <div class="min-w-0">
        <div class="mb-4 rounded-2xl border border-border bg-surface p-4 sm:p-5">
          <div class="flex flex-wrap justify-between gap-3 text-sm">
            <span class="font-bold text-foreground">Soal {selection.number} dari {activeItems.length}</span>
          </div>
          <p class="mt-1 text-xs text-muted-foreground">{selection.group.name} · soal {selection.globalIndex + 1} dari {review.items.length} seluruh tryout</p>
          <progress value={selection.number} max={activeItems.length} aria-label={`Kemajuan subtes ${selection.group.name}`} class="mt-3 h-2 w-full overflow-hidden rounded-full [&::-moz-progress-bar]:rounded-full [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:rounded-full [&::-webkit-progress-bar]:bg-background [&::-webkit-progress-value]:rounded-full [&::-webkit-progress-value]:bg-primary"></progress>
        </div>

        {#key `${review.attempt_id}-${selection.item.question_id}`}
          <ReviewQuestionCard item={selection.item} number={selection.number} />
        {/key}

        <div class="mt-5 flex gap-3">
          <Button variant="outline" class="flex-1 sm:flex-none sm:px-5" disabled={navigating || selection.number <= 1} onclick={() => void showQuestion(selection.group.id, selection.number - 1)}>
            <ChevronLeft size={16} aria-hidden="true" /><span class="hidden sm:inline">Soal sebelumnya</span><span class="sm:hidden">Sebelumnya</span>
          </Button>
          <Button class="flex-1 sm:ml-auto sm:flex-none sm:px-5" disabled={navigating || selection.number >= activeItems.length} onclick={() => void showQuestion(selection.group.id, selection.number + 1)}>
            {selection.number >= activeItems.length ? 'Akhir subtes' : 'Soal berikutnya'}<ChevronRight size={16} aria-hidden="true" />
          </Button>
        </div>
        <p class="mt-3 text-xs leading-relaxed text-muted-foreground">Berpindah soal tidak mengubah jawaban, nilai, atau status attempt.</p>
      </div>

      <aside class="min-w-0 rounded-2xl border border-border bg-surface p-5 lg:sticky lg:top-6" aria-labelledby="review-navigation-heading">
        <div class="flex items-start gap-3">
          <span class="mt-0.5 shrink-0 text-primary"><BookOpen size={17} aria-hidden="true" /></span>
          <div><h2 id="review-navigation-heading" class="text-sm font-bold text-foreground">Navigasi soal</h2><p class="mt-1 text-xs text-muted-foreground">{selection.group.name}</p></div>
        </div>
        <div class="mt-4">
          <ReviewNavigator items={activeItems} currentIndex={selection.number - 1} label={`Navigasi soal ${selection.group.name}`} onselect={(index) => void showQuestion(selection.group.id, index + 1)} />
        </div>
        <ul class="mt-5 grid gap-2 border-t border-border pt-4 text-xs text-muted-foreground" aria-label="Legenda status jawaban">
          <li><span class="mr-2 text-primary" aria-hidden="true">✓</span>Benar</li>
          <li><span class="mr-2 text-destructive" aria-hidden="true">✕</span>Salah (nomor)</li>
          <li><span class="mr-2" aria-hidden="true">●</span>Kosong</li>
        </ul>
      </aside>
    </div>
  </div>
{/if}
