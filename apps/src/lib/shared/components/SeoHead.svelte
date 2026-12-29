<script lang="ts">
  interface Props {
    title: string;
    description?: string;
    /** URL absolut (https://...); path relatif tidak dirender. */
    canonical?: string;
    /** Path root-relative atau URL absolut; default /images/og-image.png. */
    image?: string;
    imageAlt?: string;
    siteName?: string;
    siteUrl?: string;
    type?: 'website' | 'article';
  }

  let {
    title,
    description,
    canonical,
    image = '/images/og-image.png',
    imageAlt = 'Mahasigma: Belajar terarah, tumbuh berdampak.',
    siteName = 'Mahasigma',
    siteUrl = 'https://mahasigma.cloud',
    type = 'website'
  }: Props = $props();

  const isAbsoluteUrl = (value: string) => /^https?:\/\//i.test(value);

  const absoluteImage = $derived(
    isAbsoluteUrl(image) ? image : new URL(image, siteUrl.endsWith('/') ? siteUrl : `${siteUrl}/`).toString()
  );
  const absoluteCanonical = $derived(canonical && isAbsoluteUrl(canonical) ? canonical : undefined);
</script>

<svelte:head>
  <title>{title}</title>
  {#if description}
    <meta name="description" content={description} />
  {/if}
  {#if absoluteCanonical}
    <link rel="canonical" href={absoluteCanonical} />
  {/if}
  <meta name="theme-color" content="#125d72" />

  <meta property="og:site_name" content={siteName} />
  <meta property="og:type" content={type} />
  <meta property="og:locale" content="id_ID" />
  <meta property="og:title" content={title} />
  {#if description}
    <meta property="og:description" content={description} />
  {/if}
  <meta property="og:image" content={absoluteImage} />
  <meta property="og:image:width" content="1200" />
  <meta property="og:image:height" content="630" />
  <meta property="og:image:alt" content={imageAlt} />

  <meta name="twitter:card" content="summary_large_image" />
  <meta name="twitter:title" content={title} />
  {#if description}
    <meta name="twitter:description" content={description} />
  {/if}
  <meta name="twitter:image" content={absoluteImage} />
  <meta name="twitter:image:alt" content={imageAlt} />
</svelte:head>
