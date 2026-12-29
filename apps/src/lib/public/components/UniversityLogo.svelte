<script lang="ts">
  import { resolveUniversityLogo, universityInitials } from '#lib/public/catalog-helpers.ts';

  interface Props {
    name: string;
    shortName?: string | null;
    logoUrl?: string | null;
    size?: 'md' | 'lg';
    loading?: 'lazy' | 'eager';
    class?: string;
  }

  let {
    name,
    shortName = null,
    logoUrl = null,
    size = 'md',
    loading = 'lazy',
    class: className = ''
  }: Props = $props();

  const src = $derived(resolveUniversityLogo(logoUrl));
  let failedSrc = $state<string | null>(null);
  const showImage = $derived(Boolean(src) && failedSrc !== src);
  const initials = $derived(universityInitials(name, shortName));

  const boxSize = $derived(
    size === 'lg' ? 'h-20 w-20 text-2xl sm:h-24 sm:w-24 sm:text-3xl' : 'h-14 w-14 text-lg'
  );
  const pixelSize = $derived(size === 'lg' ? 96 : 56);

  function handleError(currentSrc: string) {
    failedSrc = currentSrc;
  }
</script>

{#if showImage && src}
  <img
    src={src}
    alt={`Logo ${name}`}
    width={pixelSize}
    height={pixelSize}
    {loading}
    decoding="async"
    class={`${boxSize} shrink-0 rounded-2xl border border-border/70 bg-white object-contain p-1.5 ${className}`}
    onerror={() => handleError(src)}
  />
{:else}
  <span
    aria-hidden="true"
    class={`${boxSize} inline-flex shrink-0 items-center justify-center rounded-2xl border border-border/70 bg-surface font-bold tracking-tight text-primary ${className}`}
  >
    {initials}
  </span>
{/if}
