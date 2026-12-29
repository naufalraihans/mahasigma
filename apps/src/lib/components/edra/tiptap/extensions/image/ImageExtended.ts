import type { Node, NodeViewProps } from '@tiptap/core';
import Image, { type ImageOptions } from '@tiptap/extension-image';
import { SvelteNodeViewRenderer } from '../../index.ts';
import type { Component } from 'svelte';

export const ImageExtended = (component: Component<NodeViewProps>, questionSafe = false): Node<ImageOptions, unknown> => {
	return Image.extend({
		addAttributes() {
			const attributes = {
				src: {
					default: null
				},
				alt: {
					default: null
				},
				 title: {
					default: null
				},
			};
			if (questionSafe) return attributes;
			return {
				...attributes,
				width: { default: '100%' },
				height: { default: null },
				align: { default: 'left' }
			};
		},
		addNodeView: () => {
			return SvelteNodeViewRenderer(component);
		}
	}).configure({
		allowBase64: false
	});
};
