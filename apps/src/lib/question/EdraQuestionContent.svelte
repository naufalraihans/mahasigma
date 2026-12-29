<script lang="ts">
  import { onMount, type Component } from 'svelte';
  let { html, label = 'Konten soal' }: { html: string; label?: string } = $props();
  let Content = $state<Component<{ html: string; label?: string }> | null>(null);
  let failed = $state(false);
  onMount(() => {
    let active = true;
    import('./EdraContent.svelte').then((module) => { if (active) Content = module.default; }).catch(() => { if (active) failed = true; });
    return () => { active = false; };
  });
</script>

{#if Content}
  <Content {html} {label} />
{:else if failed}
  <p role="alert" class="text-sm text-destructive">Konten soal belum dapat dimuat. Muat ulang halaman tanpa meninggalkan ujian.</p>
{:else}
  <p role="status" class="min-h-8 text-sm text-muted-foreground">Memuat konten soal…</p>
{/if}
