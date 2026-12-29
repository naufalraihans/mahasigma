import type { EditorOptions } from '@tiptap/core';
import { browser } from '$app/env';

import { Editor } from '../Editor.ts';

export const useEditor = (options: Partial<EditorOptions> = {}) => {
	let editor: Editor | undefined = undefined;

	if (browser) {
		editor = new Editor(options);
	}

	$effect(() => {
		return () => {
			if (editor) {
				editor.destroy();
			}
		};
	});

	return editor;
};
