<script lang="ts">
	import { NodeViewContent, NodeViewWrapper, type NodeViewProps } from '../../tiptap/index.js';

	const { node }: NodeViewProps = $props();

	import Check from '@lucide/svelte/icons/check';
	import Copy from '@lucide/svelte/icons/copy';

	let preRef = $state<HTMLPreElement>();
	let isCopying = $state(false);
	let defaultLanguage = $derived<string>(node.attrs.language ?? 'plaintext');

	function copyCode() {
		if (!preRef) return;
		isCopying = true;
		navigator.clipboard.writeText(preRef.innerText);
		setTimeout(() => {
			isCopying = false;
		}, 1000);
	}

</script>

<NodeViewWrapper class="codeblock-wrapper">
	<div class="codeblock-actions" contenteditable="false">

		<button class="edra-btn edra-btn-ghost edra-btn-icon-xs copy-btn" onclick={copyCode}>
			{#if isCopying}
				<Check class="success-icon" />
			{:else}
				<Copy class="copy-icon" />
			{/if}
		</button>
	</div>
	<pre bind:this={preRef} draggable={false} spellcheck="false" class="codeblock-pre">
		<NodeViewContent as="code" class={`language-${defaultLanguage}`} {...node.attrs} />
	</pre>
</NodeViewWrapper>

<style>
	:global(.codeblock-wrapper) {
		margin-top: 1rem;
		margin-bottom: 1rem;
		border-radius: var(--edra-radius-lg);
		border: 1px solid var(--edra-border);
		background-color: var(--edra-canvas-soft-2);
		padding-bottom: 1rem;
	}
	.codeblock-actions {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		justify-content: flex-end;
		padding: 0.375rem 0.5rem;
	}
	.copy-btn {
		color: var(--edra-mute);
	}
	:global(.sparkle-icon),
	:global(.copy-icon) {
		width: 0.875rem;
		height: 0.875rem;
	}
	:global(.success-icon) {
		color: var(--edra-success) !important;
		width: 0.875rem;
		height: 0.875rem;
	}
	.codeblock-pre {
		margin: 0;
		border-top: 1px solid var(--edra-border);
		border-top-left-radius: 0;
		border-top-right-radius: 0;
	}
	@media print {
		.codeblock-actions {
			display: none;
		}
	}
</style>
