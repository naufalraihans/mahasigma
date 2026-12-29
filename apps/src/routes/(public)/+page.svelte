<script lang="ts">
  import SeoHead from '#lib/shared/components/SeoHead.svelte';
  import HeroSection from '#lib/public/components/HeroSection.svelte';
  import FeaturedProducts from '#lib/public/components/FeaturedProducts.svelte';
  import CollectionStrip from '#lib/public/components/CollectionStrip.svelte';
  import MaterialsSection from '#lib/public/components/MaterialsSection.svelte';
  import WhyMahasigma from '#lib/public/components/WhyMahasigma.svelte';
  import FaqSection from '#lib/public/components/FaqSection.svelte';
  import NewsletterSection from '#lib/public/components/NewsletterSection.svelte';
  import JsonLd from '#lib/public/components/JsonLd.svelte';
  import { LANDING_META } from '#lib/public/landing-content.ts';
  import { buildLandingJsonLd } from '#lib/public/structured-data.ts';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const landingJsonLd = buildLandingJsonLd();
</script>

<SeoHead
  title={LANDING_META.title}
  description={LANDING_META.description}
  canonical={LANDING_META.canonical}
  image={LANDING_META.image}
  imageAlt={LANDING_META.imageAlt}
/>
<JsonLd data={landingJsonLd} />

<HeroSection />
<FeaturedProducts packages={data.packages} />
<CollectionStrip />
<MaterialsSection />
<WhyMahasigma />
<FaqSection />
<NewsletterSection />
