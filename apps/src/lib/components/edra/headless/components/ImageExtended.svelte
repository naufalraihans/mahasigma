<script lang="ts">
	import type { NodeViewProps } from '@tiptap/core';
	import MediaExtended from './MediaExtended.svelte';
	import { API_BASE_URL } from '#lib/api/env.ts';
	import { resolveQuestionImageUrl } from '#lib/question/content.ts';

	const { ...rest }: NodeViewProps = $props();

	let mediaRef = $state<HTMLElement>();
	const src = $derived.by(() => { try { return resolveQuestionImageUrl(rest.node.attrs.src || '', API_BASE_URL); } catch { return undefined; } });
</script>

<MediaExtended bind:mediaRef {...rest}>
	{@const node = rest.node}
	<img
		bind:this={mediaRef}
		{src}
		alt={node.attrs.alt}
		title={node.attrs.title}
		class="img-custom"
	/>
</MediaExtended>

<style>
	.img-custom {
		margin: 0;
		width: 100%;
		border-radius: var(--edra-radius-md);
		object-fit: cover;
	}
</style>
