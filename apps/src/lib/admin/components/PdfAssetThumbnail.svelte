<script lang="ts">
  import { ImageOff, LoaderCircle } from 'lucide-svelte';
  import { downloadPdfJobAsset } from '#lib/api/endpoints/pdf-tools.ts';

  interface Props {
    jobId: number;
    name: string;
    alt?: string;
  }

  let { jobId, name, alt = '' }: Props = $props();
  let objectUrl = $state('');
  let failed = $state(false);
  let loading = $state(true);

  // Aset privat diambil lewat fetch ber-cookie lalu dijadikan object URL;
  // URL lama selalu dicabut saat aset/job berganti atau komponen dilepas.
  $effect(() => {
    const id = jobId;
    const assetName = name;
    let cancelled = false;
    let createdUrl = '';
    objectUrl = '';
    failed = false;
    loading = true;

    void downloadPdfJobAsset(id, assetName)
      .then((blob) => {
        if (cancelled) return;
        createdUrl = URL.createObjectURL(blob);
        objectUrl = createdUrl;
        loading = false;
      })
      .catch(() => {
        if (cancelled) return;
        failed = true;
        loading = false;
      });

    return () => {
      cancelled = true;
      if (createdUrl) URL.revokeObjectURL(createdUrl);
    };
  });
</script>

{#if objectUrl}
  <img src={objectUrl} {alt} loading="lazy" decoding="async" class="block size-full object-contain" />
{:else if failed}
  <span
    class="flex size-full flex-col items-center justify-center gap-1 bg-background px-2 text-center text-[11px] font-medium text-muted-foreground"
    role="img"
    aria-label={`${alt || name} gagal dimuat`}
  >
    <ImageOff size={16} aria-hidden="true" />
    Gagal dimuat
  </span>
{:else if loading}
  <span
    class="flex size-full items-center justify-center bg-background text-muted-foreground"
    role="status"
    aria-label={`Memuat ${alt || name}`}
  >
    <LoaderCircle size={16} class="motion-safe:animate-spin" aria-hidden="true" />
  </span>
{/if}
