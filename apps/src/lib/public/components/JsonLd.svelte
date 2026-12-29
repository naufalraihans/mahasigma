<script lang="ts">
  import { serializeJsonLd } from '#lib/public/structured-data.ts';

  interface Props {
    data: unknown;
  }

  let { data }: Props = $props();

  // serializeJsonLd meng-escape `<`, `>`, dan `&`, jadi JSON tidak bisa menutup tag script.
  const jsonLdScript = $derived(
    `<script type="application/ld+json">${serializeJsonLd(data)}<\/script>`
  );
</script>

<svelte:head>
  {@html jsonLdScript}
</svelte:head>
