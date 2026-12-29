import {
	AIHighlight,
	Callout,
	IFrameExtended,
	ImageExtended,
	Mermaid,
	SlashCommand,
	SvelteNodeViewRenderer,
	useEditor,
	VideoExtended
} from '../tiptap/index.ts';
import { all, createLowlight } from 'lowlight';
import { getDefaultExtensions } from '../extensions.ts';
import type { EditorOptions, Extensions } from '@tiptap/core';
const lowlight = createLowlight(all);
import CodeBlockLowlight from '@tiptap/extension-code-block-lowlight';
import CodeBlock from './components/CodeBlock.svelte';
import { MediaPlaceholder } from '../tiptap/extensions/MediaPlaceHolder.ts';
import MediaPlaceholderComp from './components/MediaPlaceHolder.svelte';
import ImageExtendedComp from './components/ImageExtended.svelte';
import VideoExtendedComp from './components/VideoExtended.svelte';
import IFrameComp from './components/IFrame.svelte';
import MermaidComp from './components/Mermaid.svelte';
import SlashCommandComp from './components/SlashCommand.svelte';
import CalloutComp from './components/Callout.svelte';

export interface EdraEditorProps {
	/** Host lifecycle/content options; the extension set remains Edra's own. */
	editorOptions?: Partial<EditorOptions>;
	extensions?: Extensions;
	onUpdate?: () => void;
	collaborative?: boolean;
	/**
	 * Callback function to handle file uploads when a user drags/drops, pastes,
	 * or selects a media file (image, video, audio) to insert.
	 * It should upload the file to your storage (e.g., S3, Vercel Blob, etc.)
	 * and return a promise resolving to the public URL of the uploaded file.
	 *
	 * @param file The file to be uploaded.
	 * @returns A promise resolving to the uploaded file's URL.
	 */
	onFileUpload?: (file: File) => Promise<string>;
	callAI?: (
		prompt: string,
		onChunk: (chunk: string) => void,
		onError: (error: Error) => void
	) => Promise<void>;
	/** Use the question HTML profile, which excludes controls the sanitizer removes. */
	questionSafe?: boolean;
}

export const createEditor = (props?: EdraEditorProps) =>
	useEditor({
		...props?.editorOptions,
		extensions: [
			...getDefaultExtensions({ undoRedo: !props?.collaborative, questionSafe: props?.questionSafe }),
			...(props?.extensions || []),
			CodeBlockLowlight.configure({
				lowlight
			}).extend({
				addNodeView() {
					return SvelteNodeViewRenderer(CodeBlock);
				}
			}),
			MediaPlaceholder(MediaPlaceholderComp).configure({
				onUpload: props?.onFileUpload,
				questionSafe: props?.questionSafe ?? false
			}),
			ImageExtended(ImageExtendedComp, props?.questionSafe),
			...(props?.questionSafe ? [] : [VideoExtended(VideoExtendedComp), IFrameExtended(IFrameComp), Mermaid(MermaidComp)]),
			SlashCommand(SlashCommandComp, { questionSafe: props?.questionSafe }),
			Callout(CalloutComp),
			...(props?.questionSafe ? [] : [AIHighlight.configure({
				callAI: props?.callAI || null
			})])
		],
		onUpdate: props?.onUpdate || (() => {})
	});
