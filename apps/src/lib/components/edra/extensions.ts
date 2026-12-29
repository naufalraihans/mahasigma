import type { Extensions } from '@tiptap/core';
import StarterKit from '@tiptap/starter-kit';
import { CharacterCount, Placeholder } from '@tiptap/extensions';
import strings from './strings.ts';
import Highlight from '@tiptap/extension-highlight';
import { Color, FontSize, TextStyle } from '@tiptap/extension-text-style';
import Typography from '@tiptap/extension-typography';
import Subscript from '@tiptap/extension-subscript';
import TextAlign from '@tiptap/extension-text-align';
import SuperScript from '@tiptap/extension-superscript';
import {
	Audio,
	ColorHighlighter,
	SelectAcrossAtoms,
	Table,
	TableCell,
	TableHeader,
	TableRow,
	QuestionTable
} from './tiptap/index.ts';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { Markdown } from '@tiptap/markdown';
import Mathematics from '@tiptap/extension-mathematics';

export interface DefaultExtensionsOptions {
	/** Whether to enable history (undo/redo). Disabled for collaboration (Yjs) */
	undoRedo?: boolean;
	/** Question HTML profile: only features retained by QuestionHTML. */
	questionSafe?: boolean;
}

export function getDefaultExtensions(options: DefaultExtensionsOptions = {}): Extensions {
	const { undoRedo = true, questionSafe = false } = options;
	return [
		StarterKit.configure({
			undoRedo: undoRedo ? undefined : false,
			underline: questionSafe ? false : undefined,
			orderedList: {
				HTMLAttributes: questionSafe ? {} : { class: 'list-decimal' }
			},
			bulletList: {
				HTMLAttributes: questionSafe ? {} : { class: 'list-disc' }
			},
			heading: {
				levels: [1, 2, 3, 4]
			},
			link: {
				openOnClick: false,
				autolink: true,
				linkOnPaste: true,
				HTMLAttributes: questionSafe ? { target: null, rel: null, class: null } : {
					target: '_blank',
					rel: 'noopener noreferrer nofollow'
				}
			},
			codeBlock: false
		}),
		...(questionSafe ? [] : [Audio]),
		CharacterCount,
		...(questionSafe ? [] : [Highlight.configure({ multicolor: true })]),
		Placeholder.configure({
			emptyEditorClass: 'is-empty',
			// Use a placeholder:
			// Use different placeholders depending on the node type:
			placeholder: ({ node }) => {
				if (node.type.name === 'heading') {
					return strings.editor.headingPlaceholder;
				}
				if (node.type.name === 'paragraph') {
					return strings.editor.paragraphPlaceholder;
				}
				return '';
			}
		}),
		...(questionSafe ? [] : [Color, Subscript, SuperScript, Typography, ColorHighlighter, TextStyle, FontSize, TextAlign.configure({ types: ['heading', 'paragraph'] }), TaskList, TaskItem.configure({ nested: true })]),
		// SearchAndReplace,
		questionSafe ? QuestionTable : Table,
		TableHeader,
		TableRow,
		TableCell,
		Markdown,
		Mathematics.configure({
			// Options for the KaTeX renderer. See here: https://katex.org/docs/options.html
			katexOptions: {
				throwOnError: false, // invalid formulas remain visible without breaking question rendering
				trust: false,
				maxExpand: 100,
				maxSize: 10,
				macros: {
					'\\R': '\\mathbb{R}', // add a macro for the real numbers
					'\\N': '\\mathbb{N}' // add a macro for the natural numbers
				}
			}
		}),
		// Drag-select across images/math/media; decorate selected atoms; keep selection on right-click
		SelectAcrossAtoms
	] as Extensions;
}

export default getDefaultExtensions();
