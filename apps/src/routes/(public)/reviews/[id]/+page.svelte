<script lang="ts">
  import { ArrowLeft } from 'lucide-svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import PageHeader from '#lib/shared/components/PageHeader.svelte';
  import ReviewCard from '#lib/public/components/ReviewCard.svelte';
  import { absoluteUrl, reviewPath, truncateText } from '#lib/public/catalog-helpers.ts';
  import { reveal } from '#lib/shared/motion/in-view.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const review = $derived(data.review);
  const author = $derived(review.author_name?.trim() || 'Peserta Mahasigma');
  const school = $derived(review.author_school?.trim() || null);
  const canonical = $derived(absoluteUrl(reviewPath(review.id)));
  const title = $derived(`Testimoni ${author} | Mahasigma`);
  const description = $derived(
    truncateText(
      review.content,
      160,
      `Testimoni ${author} tentang pengalaman belajar bersama Mahasigma.`
    )
  );
  const breadcrumbs = $derived([
    { label: 'Testimoni', href: '/reviews' },
    { label: author }
  ]);
</script>

<SeoHead {title} {description} {canonical} />

<div class="bg-background">
  <section class="relative overflow-hidden pb-14 pt-24 lg:pb-20 lg:pt-32">
    <div class="grain-texture pointer-events-none absolute inset-0 opacity-40" aria-hidden="true"></div>
    <div
      class="pointer-events-none absolute -left-20 top-20 h-64 w-64 rounded-full bg-secondary/10 blur-3xl"
      aria-hidden="true"
    ></div>
    <div
      class="pointer-events-none absolute bottom-0 right-1/4 h-56 w-56 rounded-full bg-accent/25 blur-3xl"
      aria-hidden="true"
    ></div>
    <div class="container-custom relative" data-reveal {@attach reveal()}>
      <PageHeader
        title="Testimoni peserta"
        titleAccent="Mahasigma."
        description={school ? `Peserta dari ${school}` : 'Peserta Mahasigma'}
        {breadcrumbs}
      />
    </div>
  </section>

  <section class="surface-band py-16 lg:py-24" aria-label={`Testimoni ${author}`}>
    <div class="container-custom">
      <div class="mx-auto min-w-0 max-w-3xl">
        <div data-reveal {@attach reveal()}>
          <ReviewCard review={review} featured headingLevel={2} />
        </div>

        <div class="mt-6">
          <a
            href="/reviews"
            class="inline-flex min-h-11 items-center gap-2 rounded-full px-4 py-2 text-sm font-semibold text-primary underline-offset-4 transition-colors duration-200 hover:bg-card hover:text-primary-hover hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <ArrowLeft size={16} aria-hidden="true" />
            Kembali ke daftar testimoni
          </a>
        </div>
      </div>
    </div>
  </section>
</div>
