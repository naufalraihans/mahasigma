<script lang="ts">
  type Variant = 'mono-light' | 'mono-dark' | 'full';

  interface Props {
    /** full = logo M full-color asli (dipakai header/footer/error); mono untuk kegunaan lain. */
    variant?: Variant;
    /** Tinggi render dalam px; lebar diturunkan dari rasio aset dan ditulis eksplisit. */
    height?: number;
    /** Bila diisi, mark dibungkus tautan dengan aria-label. */
    href?: string;
    alt?: string;
    /** Label aksesibel tautan; dipakai hanya saat href diisi. */
    linkLabel?: string;
    loading?: 'eager' | 'lazy';
    class?: string;
  }

  const ASSETS: Record<Variant, { src: string; width: number; height: number }> = {
    'mono-light': { src: '/brand/mahasigma-mark-mono-light.png', width: 512, height: 428 },
    'mono-dark': { src: '/brand/mahasigma-mark-mono-dark.png', width: 512, height: 428 },
    full: { src: '/brand/mahasigma-mark-512.png', width: 512, height: 512 }
  };

  let {
    variant = 'full',
    height = 32,
    href,
    alt = 'Mahasigma',
    linkLabel,
    loading = 'lazy',
    class: className = ''
  }: Props = $props();

  const asset = $derived(ASSETS[variant]);
  const width = $derived(Math.round(height * (asset.width / asset.height)));
  const isDecorative = $derived(alt.trim() === '');
</script>

{#snippet mark()}
  <img
    src={asset.src}
    {width}
    {height}
    alt={alt}
    {loading}
    decoding="async"
    draggable="false"
    aria-hidden={isDecorative ? 'true' : undefined}
    class={`select-none ${className}`}
  />
{/snippet}

{#if href}
  <a
    {href}
    aria-label={linkLabel ?? alt}
    class="inline-flex min-h-11 min-w-11 items-center justify-center"
  >
    {@render mark()}
  </a>
{:else}
  {@render mark()}
{/if}
