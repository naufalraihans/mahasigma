<script lang="ts">
  import type { Snippet } from 'svelte';
  import { X } from 'lucide-svelte';
  let { title, eyebrow = 'Manajemen asesmen', busy = false, onclose, panelClass = '', children }: { title: string; eyebrow?: string; busy?: boolean; onclose: () => void; panelClass?: string; children: Snippet } = $props();
  function modal(node: HTMLDialogElement) {
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    node.showModal();
    node.querySelector<HTMLElement>('h2')?.focus();
    return { destroy() { node.close(); previous?.focus(); } };
  }
</script>

<dialog use:modal aria-labelledby="assessment-dialog-title" oncancel={(event) => { event.preventDefault(); if (!busy) onclose(); }} class="assessment-dialog">
  <div class={`assessment-dialog-panel ${panelClass}`}>
    <header class="flex min-w-0 items-start justify-between gap-4">
      <div class="min-w-0"><p class="text-xs font-bold uppercase tracking-[0.15em] text-secondary-strong">{eyebrow}</p><h2 id="assessment-dialog-title" tabindex="-1" class="mt-2 break-words text-2xl font-bold">{title}</h2></div>
      <button type="button" class="as-secondary shrink-0" aria-label="Tutup panel" disabled={busy} onclick={onclose}><X size={18} aria-hidden="true" /></button>
    </header>
    <div class="mt-6 min-w-0">{@render children()}</div>
  </div>
</dialog>
