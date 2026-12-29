<script lang="ts">
  import { invalidate } from '$app/navigation';
  import { navigating } from '$app/state';
  import { BookOpen, Edit3, Layers3, LoaderCircle, Plus, Trash2 } from 'lucide-svelte';
  import { deleteAdminChapter, deleteAdminLessonCategory, deleteAdminSubtest } from '#lib/api/endpoints/admin-lessons.ts';
  import type { ChapterAdmin, LessonCategoryAdmin, LessonSubtestAdmin } from '#lib/api/types/admin-lessons.ts';
  import { LESSONS_BUTTON, LESSONS_PRIMARY, lessonEditorError, type LessonKind } from '#lib/admin/lessons-editor-helpers.ts';
  import LessonsEditor from '#lib/admin/components/LessonsEditor.svelte';
  import EmptyState from '#lib/shared/components/EmptyState.svelte';
  import ErrorBanner from '#lib/shared/components/ErrorBanner.svelte';
  import Pagination from '#lib/shared/components/Pagination.svelte';
  import { buildListHref } from '#lib/shared/pagination.ts';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  let editorOpen = $state(false);
  let editorKind = $state<LessonKind>('category');
  let selectedId = $state<number | null>(null);
  let deletingId = $state<number | null>(null);
  let notice = $state('');
  let actionError = $state('');
  const tabs: { id: LessonKind; label: string; icon: typeof Layers3 }[] = [
    { id: 'category', label: 'Kategori', icon: Layers3 },
    { id: 'subtest', label: 'Subtes', icon: BookOpen },
    { id: 'chapter', label: 'Chapter', icon: BookOpen }
  ];
  const pageHref = (page: number) => buildListHref('/admin/lessons', {
    page, perPage: data.query.per_page, filters: { tab: data.tab }
  });
  const title = $derived(data.tab === 'category' ? 'Kategori' : data.tab === 'subtest' ? 'Subtes' : 'Chapter');
  const total = $derived(data.categoryResult?.meta.total ?? data.subtestResult?.meta.total ?? data.chapterResult?.meta.total ?? 0);

  function openEditor(kind: LessonKind, id: number | null = null): void {
    editorKind = kind;
    selectedId = id;
    editorOpen = true;
  }

  async function refresh(): Promise<void> {
    try { await invalidate('admin-lessons:list'); }
    catch { actionError = 'Daftar belum diperbarui. Muat ulang untuk melihat perubahan terakhir.'; }
  }

  function saved(label: string): void {
    notice = `${label} berhasil disimpan; daftar telah diperbarui.`;
    actionError = '';
    void refresh();
  }

  async function remove(item: LessonCategoryAdmin | LessonSubtestAdmin | ChapterAdmin): Promise<void> {
    const kind = data.tab;
    const description = kind === 'category'
      ? `kategori “${(item as LessonCategoryAdmin).name}”`
      : kind === 'subtest' ? `subtes “${(item as LessonSubtestAdmin).name}”` : `chapter “${(item as ChapterAdmin).title}”`;
    const consequence = kind === 'chapter' ? '' : ' Jika masih memiliki data anak, server akan menolak penghapusan.';
    if (deletingId !== null || !window.confirm(`Hapus ${description}?${consequence} Tindakan ini tidak dapat dibatalkan.`)) return;
    deletingId = item.id;
    actionError = '';
    try {
      if (kind === 'category') await deleteAdminLessonCategory(item.id);
      else if (kind === 'subtest') await deleteAdminSubtest(item.id);
      else await deleteAdminChapter(item.id);
      notice = `${title} berhasil dihapus.`;
      await refresh();
    } catch (error) { actionError = lessonEditorError(error, kind); }
    finally { deletingId = null; }
  }
</script>

<svelte:head>
  <title>Materi belajar | Admin Mahasigma</title>
  <meta name="description" content="Kelola kategori, subtes, dan chapter materi belajar." />
</svelte:head>

<div class="min-w-0 space-y-6 sm:space-y-8">
  <header class="flex min-w-0 flex-col gap-5 sm:flex-row sm:items-end sm:justify-between">
    <div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.16em] text-secondary-strong">Materi belajar</p><h1 class="mt-2 text-3xl font-bold tracking-tight sm:text-4xl">Lessons</h1><p class="mt-2 max-w-2xl text-base leading-relaxed text-muted-foreground">Atur struktur materi dari kategori, subtes, hingga chapter. Konten HTML akan disanitasi server.</p></div>
    <button type="button" onclick={() => openEditor(data.tab)} class={`${LESSONS_PRIMARY} shrink-0`}><Plus size={18} aria-hidden="true" />Tambah {title.toLowerCase()}</button>
  </header>

  <nav aria-label="Jenis materi" class="flex min-w-0 flex-wrap gap-2 rounded-2xl border border-border bg-card p-2">
    {#each tabs as tab (tab.id)}
      {@const Icon = tab.icon}
      <a href={tab.id === 'category' ? '/admin/lessons' : `/admin/lessons?tab=${tab.id}`} aria-current={data.tab === tab.id ? 'page' : undefined} class={`inline-flex min-h-11 items-center gap-2 rounded-xl px-4 text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${data.tab === tab.id ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-surface hover:text-foreground'}`}><Icon size={17} aria-hidden="true" />{tab.label}</a>
    {/each}
  </nav>

  {#if notice}<p role="status" class="break-words rounded-2xl border border-secondary/30 bg-surface px-4 py-3 text-sm font-semibold">{notice}</p>{/if}
  {#if actionError}<ErrorBanner title="Tindakan belum berhasil" message={actionError} />{/if}

  <section aria-label={`Daftar ${title.toLowerCase()}`} aria-busy={Boolean(navigating.to)} class="min-w-0 space-y-4">
    {#if navigating.to}<p role="status" class="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle size={17} class="animate-spin" aria-hidden="true" />Memuat {title.toLowerCase()}…</p>{/if}
    {#if data.errorMessage}
      <ErrorBanner title={`Daftar ${title.toLowerCase()} belum dapat dimuat`} message={data.errorMessage} />
      <button type="button" onclick={() => void refresh()} class={LESSONS_BUTTON}>Coba lagi</button>
    {:else}
      <p class="text-sm text-muted-foreground">{total.toLocaleString('id-ID')} {title.toLowerCase()} ditemukan</p>
      {#if data.tab === 'category' && data.categoryResult}
        {#if data.categoryResult.data.length === 0}
          <EmptyState title={data.query.page > 1 ? 'Halaman ini kosong' : 'Belum ada kategori'} description="Buat kategori pertama untuk mulai menyusun materi belajar.">{#snippet action()}<button type="button" onclick={() => openEditor('category')} class={LESSONS_BUTTON}><Plus size={16} aria-hidden="true" />Tambah kategori</button>{/snippet}</EmptyState>
        {:else}
          <div class="divide-y divide-border overflow-hidden rounded-3xl border border-border bg-card">
            {#each data.categoryResult.data as item (item.id)}
              <article class="flex min-w-0 flex-col gap-4 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-6">
                <div class="min-w-0"><h2 class="break-words text-lg font-bold [overflow-wrap:anywhere]">{item.name}</h2><p class="mt-1 break-words text-sm text-muted-foreground [overflow-wrap:anywhere]">/{item.slug} · Urutan {item.order_index}</p>{#if item.description}<p class="mt-2 break-words text-sm leading-relaxed text-muted-foreground">{item.description}</p>{/if}<p class="mt-2 text-xs text-muted-foreground">Diperbarui {formatDateTimeWIB(item.updated_at)}</p></div>
                <div class="flex shrink-0 flex-wrap gap-2"><button type="button" onclick={() => openEditor('category', item.id)} disabled={deletingId !== null} aria-label={`Edit kategori ${item.name}`} class={LESSONS_BUTTON}><Edit3 size={16} aria-hidden="true" />Edit</button><button type="button" onclick={() => void remove(item)} disabled={deletingId !== null} aria-label={`Hapus kategori ${item.name}`} class={`${LESSONS_BUTTON} border-destructive/30 text-destructive hover:bg-destructive/5`}>{#if deletingId === item.id}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}<Trash2 size={16} aria-hidden="true" />{/if}Hapus</button></div>
              </article>
            {/each}
          </div>
        {/if}
        <Pagination page={data.categoryResult.meta.page} pageCount={data.categoryResult.meta.total_pages} hrefFor={pageHref} label="Paginasi kategori lessons" />
      {:else if data.tab === 'subtest' && data.subtestResult}
        {#if data.subtestResult.data.length === 0}
          <EmptyState title="Belum ada subtes" description="Pilih kategori induk yang sudah tersedia untuk membuat subtes.">{#snippet action()}<button type="button" onclick={() => openEditor('subtest')} class={LESSONS_BUTTON}><Plus size={16} aria-hidden="true" />Tambah subtes</button>{/snippet}</EmptyState>
        {:else}
          <div class="divide-y divide-border overflow-hidden rounded-3xl border border-border bg-card">
            {#each data.subtestResult.data as item (item.id)}
              {@const category = data.parentCategories.find((candidate) => candidate.id === item.category_id)}
              <article class="flex min-w-0 flex-col gap-4 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-6">
                <div class="min-w-0"><p class="text-xs font-bold uppercase tracking-wide text-secondary-strong">{category?.name ?? 'Kategori tidak ditemukan'}</p><h2 class="mt-1 break-words text-lg font-bold [overflow-wrap:anywhere]">{item.name}</h2><p class="mt-1 break-words text-sm text-muted-foreground [overflow-wrap:anywhere]">/{item.slug} · Urutan {item.order_index}</p>{#if item.description}<p class="mt-2 break-words text-sm leading-relaxed text-muted-foreground">{item.description}</p>{/if}<p class="mt-2 text-xs text-muted-foreground">Diperbarui {formatDateTimeWIB(item.updated_at)}</p></div>
                <div class="flex shrink-0 flex-wrap gap-2"><button type="button" onclick={() => openEditor('subtest', item.id)} disabled={deletingId !== null} aria-label={`Edit subtes ${item.name}`} class={LESSONS_BUTTON}><Edit3 size={16} aria-hidden="true" />Edit</button><button type="button" onclick={() => void remove(item)} disabled={deletingId !== null} aria-label={`Hapus subtes ${item.name}`} class={`${LESSONS_BUTTON} border-destructive/30 text-destructive hover:bg-destructive/5`}>{#if deletingId === item.id}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}<Trash2 size={16} aria-hidden="true" />{/if}Hapus</button></div>
              </article>
            {/each}
          </div>
        {/if}
        <Pagination page={data.subtestResult.meta.page} pageCount={data.subtestResult.meta.total_pages} hrefFor={pageHref} label="Paginasi subtes lessons" />
      {:else if data.tab === 'chapter' && data.chapterResult}
        {#if data.chapterResult.data.length === 0}
          <EmptyState title="Belum ada chapter" description="Pilih subtes induk yang tersedia, lalu tambahkan chapter pertamanya.">{#snippet action()}<button type="button" onclick={() => openEditor('chapter')} class={LESSONS_BUTTON}><Plus size={16} aria-hidden="true" />Tambah chapter</button>{/snippet}</EmptyState>
        {:else}
          <div class="divide-y divide-border overflow-hidden rounded-3xl border border-border bg-card">
            {#each data.chapterResult.data as item (item.id)}
              {@const subtest = data.subtests.find((candidate) => candidate.id === item.subtest_id)}
              {@const category = data.parentCategories.find((candidate) => candidate.id === subtest?.category_id)}
              <article class="flex min-w-0 flex-col gap-4 p-4 sm:flex-row sm:items-start sm:justify-between sm:p-6">
                <div class="min-w-0"><p class="break-words text-xs font-bold uppercase tracking-wide text-secondary-strong">{category?.name ?? 'Kategori'} / {subtest?.name ?? 'Subtes'}</p><div class="mt-1 flex flex-wrap items-center gap-2"><h2 class="break-words text-lg font-bold [overflow-wrap:anywhere]">{item.title}</h2><span class={`rounded-full px-2.5 py-1 text-xs font-semibold ${item.is_published ? 'bg-secondary/15 text-secondary-strong' : 'bg-surface text-muted-foreground'}`}>{item.is_published ? 'Terbit' : 'Draft'}</span></div><p class="mt-1 break-words text-sm text-muted-foreground [overflow-wrap:anywhere]">/{item.slug} · Urutan {item.order_index}</p><p class="mt-2 line-clamp-3 break-words text-sm leading-relaxed text-muted-foreground">{item.content.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim() || 'Konten kosong setelah sanitasi.'}</p><p class="mt-2 text-xs text-muted-foreground">Diperbarui {formatDateTimeWIB(item.updated_at)}</p>{#if item.is_published && category && subtest}<a class="mt-2 inline-flex min-h-9 items-center text-sm font-semibold text-secondary-strong underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-ring" href={`/lessons/${encodeURIComponent(category.slug)}/${encodeURIComponent(subtest.slug)}/${encodeURIComponent(item.slug)}`}>Buka chapter publik</a>{/if}</div>
                <div class="flex shrink-0 flex-wrap gap-2"><button type="button" onclick={() => openEditor('chapter', item.id)} disabled={deletingId !== null} aria-label={`Edit chapter ${item.title}`} class={LESSONS_BUTTON}><Edit3 size={16} aria-hidden="true" />Edit</button><button type="button" onclick={() => void remove(item)} disabled={deletingId !== null} aria-label={`Hapus chapter ${item.title}`} class={`${LESSONS_BUTTON} border-destructive/30 text-destructive hover:bg-destructive/5`}>{#if deletingId === item.id}<LoaderCircle size={16} class="animate-spin" aria-hidden="true" />{:else}<Trash2 size={16} aria-hidden="true" />{/if}Hapus</button></div>
              </article>
            {/each}
          </div>
        {/if}
        <Pagination page={data.chapterResult.meta.page} pageCount={data.chapterResult.meta.total_pages} hrefFor={pageHref} label="Paginasi chapter lessons" />
      {/if}
    {/if}
  </section>
</div>

{#if editorOpen}
  <LessonsEditor kind={editorKind} id={selectedId} onclose={() => (editorOpen = false)} onsaved={saved} />
{/if}
