<script lang="ts">
	import type { NodeViewProps } from '@tiptap/core';
	import MediaExtended from './MediaExtended.svelte';

	const { ...rest }: NodeViewProps = $props();

	let mediaRef = $state<HTMLElement>();
</script>

<!-- Host security boundary: question API does not permit arbitrary embeds. -->
<MediaExtended bind:mediaRef {...rest}>
	<p class="p-4 text-sm" role="note">Sematan iframe tidak didukung untuk soal. Gunakan gambar atau tautan.</p>
</MediaExtended>
