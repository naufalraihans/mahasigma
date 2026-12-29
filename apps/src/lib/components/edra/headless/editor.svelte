<script lang="ts">
	import TiptapContent from '../tiptap/components/TiptapContent.svelte';
	import './editor.css';
	import mermaid from 'mermaid';
	import {
		MathBlock,
		Link,
		MathInline,
		TableColMenu,
		TableRowMenu
	} from './components/menu/index.js';
	import { getEditor } from '../tiptap/index.ts';
	const editor = getEditor();

	interface Props {
		class?: string;
	}
	const { class: className = '' }: Props = $props();

	$effect(() => {
		mermaid.initialize({
			startOnLoad: false,
			theme: 'default',
			securityLevel: 'strict',
			secure: ['secure', 'securityLevel', 'startOnLoad', 'maxTextSize', 'suppressErrorRendering'],
			maxTextSize: 50000,
			fontFamily: 'inherit'
		});
	});
</script>

{#if editor.isEditable}
	<Link />
	<MathBlock />
	<MathInline />
	<TableColMenu />
	<TableRowMenu />
{/if}
<div class="edra-editor-root">
	<TiptapContent class={className} />
</div>
