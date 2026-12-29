import { MarkdownManager } from '@tiptap/markdown';
import { Node } from '@tiptap/core';
import StarterKit from '@tiptap/starter-kit';
import Image from '@tiptap/extension-image';
import { Mathematics } from '@tiptap/extension-mathematics';
import { Table, TableCell, TableHeader, TableRow } from '@tiptap/extension-table';
import type { AdminQuestionInput, QuestionStatus } from '#lib/api/types/admin.ts';
import type { QuestionType } from '#lib/api/types.ts';
import {
  isQuestionUploadUrl,
  questionContentValidationMessage,
  submitQuestionContentIfSafe,
  validateQuestionImage,
  type QuestionContentField
} from '#lib/question/content.ts';

export const QUESTION_MARKDOWN_FORMAT = 'mahasigma-questions';
export const QUESTION_MARKDOWN_VERSION = '1';
export const MAX_QUESTION_MARKDOWN_BYTES = 1_000_000;
export const QUESTION_MARKDOWN_ASSET_REF_PATTERN = /^assets\/[a-z0-9][a-z0-9._-]*\.(?:png|jpe?g|webp)$/i;

/** Only converter-local asset refs with no traversal, URL, or data URI are accepted. */
export function isQuestionMarkdownAssetRef(ref: string): boolean {
  return QUESTION_MARKDOWN_ASSET_REF_PATTERN.test(ref) && !ref.includes('..');
}

/** UTF-8 size used by the API contract, not JavaScript UTF-16 string length. */
export function questionMarkdownUtf8ByteLength(source: string): number {
  return new TextEncoder().encode(source).byteLength;
}

export function questionMarkdownSizeError(source: string): string {
  const bytes = questionMarkdownUtf8ByteLength(source);
  return bytes > MAX_QUESTION_MARKDOWN_BYTES
    ? `Markdown berukuran ${bytes.toLocaleString('id-ID')} byte UTF-8; maksimum ${MAX_QUESTION_MARKDOWN_BYTES.toLocaleString('id-ID')} byte.`
    : '';
}

/** Stable, in-memory-only fingerprint. The source itself is never persisted. */
export async function questionMarkdownSourceFingerprint(source: string): Promise<string> {
  const bytes = new TextEncoder().encode(source);
  const digest = await crypto.subtle.digest('SHA-256', bytes);
  const hex = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, '0')).join('');
  return `${bytes.byteLength}:${hex}`;
}

export type ImportDiagnostic = {
  line: number;
  message: string;
};

export type MarkdownImportOption = {
  label: string;
  content: string;
  is_correct: boolean;
  order_index: number;
  line: number;
};

export type MarkdownImportQuestion = {
  key: string;
  sourceIndex: number;
  line: number;
  subtest: string;
  type: QuestionType | '';
  stem: string;
  explanation: string;
  short_answer: string;
  options: MarkdownImportOption[];
  errors: ImportDiagnostic[];
  warnings: string[];
  incomplete: string[];
  status: QuestionStatus;
  statusExplicit: boolean;
  importable: boolean;
  ready: boolean;
};

export type MarkdownImportResult = {
  title: string;
  source: string;
  questions: MarkdownImportQuestion[];
  diagnostics: ImportDiagnostic[];
  readyCount: number;
  draftCount: number;
  reviewCount: number;
};

type MarkdownNode = {
  type?: string;
  text?: string;
  attrs?: Record<string, unknown>;
  marks?: Array<{ type: string; attrs?: Record<string, unknown> }>;
  content?: MarkdownNode[];
};

const calloutExtension = Node.create({
  name: 'callout',
  group: 'block',
  content: 'paragraph+',
  addAttributes() {
    return { emoji: { default: '💡' } };
  },
  markdownTokenizer: {
    name: 'callout',
    level: 'block',
    start: (source: string) => source.indexOf('$callout'),
    tokenize: (source, _tokens, lexer) => {
      const match = /^\$callout\s*([^\n]*)\n([\s\S]*?)\n\$(?:\n|$)/.exec(source);
      if (!match) return undefined;
      return {
        type: 'callout',
        raw: match[0],
        emoji: match[1]?.trim() || '💡',
        tokens: lexer.blockTokens(match[2])
      };
    }
  },
  parseMarkdown: (token, helpers) => ({
    type: 'callout',
    attrs: { emoji: token.emoji || '💡' },
    content: helpers.parseChildren(token.tokens ?? [])
  })
});

const markdown = new MarkdownManager({
  extensions: [
    StarterKit.configure({
      heading: { levels: [1, 2, 3, 4] },
      codeBlock: { HTMLAttributes: {} },
      link: { openOnClick: false, HTMLAttributes: { target: null, rel: null, class: null } }
    }),
    Mathematics.configure({
      katexOptions: { throwOnError: false, trust: false, maxExpand: 100, maxSize: 10 }
    }),
    Table.configure({ resizable: false, lastColumnResizable: false, allowTableNodeSelection: true }),
    TableRow,
    TableHeader,
    TableCell,
    Image.configure({ inline: true, allowBase64: false, HTMLAttributes: {}, resize: false }),
    calloutExtension
  ]
});

function escapeHtml(value: string): string {
  return value.replace(/[&<>"']/g, (character) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
  })[character]!);
}

function renderMark(node: MarkdownNode, content: string): string {
  let result = content;
  for (const mark of node.marks ?? []) {
    switch (mark.type) {
      case 'bold': result = `<strong>${result}</strong>`; break;
      case 'italic': result = `<em>${result}</em>`; break;
      case 'strike': result = `<s>${result}</s>`; break;
      case 'code': result = `<code>${result}</code>`; break;
      case 'link': {
        const href = typeof mark.attrs?.href === 'string' ? mark.attrs.href : '';
        const title = typeof mark.attrs?.title === 'string' ? ` title="${escapeHtml(mark.attrs.title)}"` : '';
        result = `<a href="${escapeHtml(href)}"${title}>${result}</a>`;
        break;
      }
      default: throw new Error(`Mark Markdown “${mark.type}” belum didukung untuk soal.`);
    }
  }
  return result;
}

function renderMarkdownNode(node: MarkdownNode): string {
  const children = (node.content ?? []).map(renderMarkdownNode).join('');
  switch (node.type) {
    case 'doc': return children;
    case 'text': return renderMark(node, escapeHtml(node.text ?? ''));
    case 'paragraph': return `<p>${children}</p>`;
    case 'heading': {
      const level = Number(node.attrs?.level ?? 1);
      if (!Number.isInteger(level) || level < 1 || level > 4) throw new Error('Heading hanya mendukung tingkat 1 sampai 4.');
      return `<h${level}>${children}</h${level}>`;
    }
    case 'bulletList': return `<ul>${children}</ul>`;
    case 'orderedList': {
      if (node.attrs?.start !== undefined && Number(node.attrs.start) !== 1) throw new Error('Daftar bernomor harus dimulai dari 1.');
      return `<ol>${children}</ol>`;
    }
    case 'listItem': return `<li>${children}</li>`;
    case 'blockquote': return `<blockquote>${children}</blockquote>`;
    case 'horizontalRule': return '<hr>';
    case 'hardBreak': return '<br>';
    case 'codeBlock': return `<pre><code>${(node.content ?? []).map((part) => escapeHtml(part.text ?? '')).join('')}</code></pre>`;
    case 'inlineMath': return `<span data-type="inline-math" data-latex="${escapeHtml(String(node.attrs?.latex ?? ''))}"></span>`;
    case 'blockMath': return `<div data-type="block-math" data-latex="${escapeHtml(String(node.attrs?.latex ?? ''))}"></div>`;
    case 'table': return `<table><tbody>${children}</tbody></table>`;
    case 'tableRow': return `<tr>${children}</tr>`;
    case 'tableHeader': return `<th scope="col">${children}</th>`;
    case 'tableCell': return `<td>${children}</td>`;
    case 'callout': {
      const emoji = String(node.attrs?.emoji ?? '💡');
      return `<div class="callout" emoji="${escapeHtml(emoji)}">${children}</div>`;
    }
    case 'image': {
      const src = typeof node.attrs?.src === 'string' ? node.attrs.src : '';
      if (!isQuestionUploadUrl(src)) throw new Error('Gambar harus berasal dari upload admin (/uploads/).');
      const alt = escapeHtml(typeof node.attrs?.alt === 'string' ? node.attrs.alt : '');
      const titleValue = typeof node.attrs?.title === 'string' ? node.attrs.title : '';
      const title = titleValue ? ` title="${escapeHtml(titleValue)}"` : '';
      return `<img src="${escapeHtml(src)}" alt="${alt}"${title}>`;
    }
    default: throw new Error(`Blok Markdown “${node.type ?? 'tidak dikenal'}” belum didukung untuk soal.`);
  }
}

function collectMarkdownImageRefs(node: MarkdownNode, refs: string[], seen: Set<string>): void {
  if (node.type === 'image') {
    const src = typeof node.attrs?.src === 'string' ? node.attrs.src : '';
    if (!seen.has(src)) {
      seen.add(src);
      refs.push(src);
    }
  }
  for (const child of node.content ?? []) collectMarkdownImageRefs(child, refs, seen);
}

/** Image hrefs parsed from Markdown body only (metadata and code fences are excluded). */
export function questionMarkdownAssetReferences(source: string): string[] {
  const cleanSource = source.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n');
  const lines = cleanSource.split('\n');
  let body = cleanSource;
  if (lines[0]?.trim() === '---') {
    const endMetadata = lines.findIndex((line, index) => index > 0 && line.trim() === '---');
    if (endMetadata > 0) body = lines.slice(endMetadata + 1).join('\n');
  }
  try {
    const parsed = markdown.parse(body) as MarkdownNode;
    const refs: string[] = [];
    collectMarkdownImageRefs(parsed, refs, new Set());
    return refs;
  } catch {
    return [];
  }
}

function resolveMarkdownImages(node: MarkdownNode, imageUrls: Record<string, string>): number {
  let count = 0;
  if (node.type === 'image') {
    count += 1;
    const sourceRef = typeof node.attrs?.src === 'string' ? node.attrs.src : '';
    if (!isQuestionMarkdownAssetRef(sourceRef)) {
      throw new Error(`Referensi gambar “${sourceRef || '(kosong)'}” tidak didukung; gunakan path relatif assets/<nama>.png|.jpg|.jpeg|.webp tanpa URL eksternal, data URI, atau path traversal.`);
    }
    const mapped = Object.prototype.hasOwnProperty.call(imageUrls, sourceRef) ? imageUrls[sourceRef] : '';
    if (!mapped) {
      throw new Error(`Gambar “${sourceRef}” belum dipetakan ke hasil upload admin; pilih aset gambar yang dirujuk sebelum impor.`);
    }
    if (!isQuestionUploadUrl(mapped)) {
      throw new Error(`URL hasil upload untuk gambar “${sourceRef}” tidak aman; hanya URL /uploads/... yang diizinkan.`);
    }
    node.attrs = { ...node.attrs, src: mapped };
  }
  for (const child of node.content ?? []) count += resolveMarkdownImages(child, imageUrls);
  return count;
}

export function markdownQuestionContentToHtml(source: string, imageUrls: Record<string, string> = {}): string {
  const outsideFences = sourceOutsideCodeFences(source);
  const checks: Array<[RegExp, string]> = [
    [/^\s*[-*+]\s+\[[ xX]\]/m, 'Task list/checkbox tidak didukung untuk soal.'],
    [/<\s*\/?\s*[a-z][^>]*>/i, 'HTML mentah tidak didukung; gunakan Markdown biasa atau editor Edra.']
  ];
  for (const [pattern, message] of checks) if (pattern.test(outsideFences)) throw new Error(message);
  if (/^\s*(`{3,}|~{3,})\s*mermaid\b/im.test(source)) throw new Error('Diagram Mermaid tidak didukung untuk soal.');

  const fenceScan = fencedLines(source.split('\n'));
  if (fenceScan.unclosedLine !== null) throw new Error(`Code fence dibuka pada baris ${fenceScan.unclosedLine} tetapi belum ditutup.`);
  if (hasUnbalancedDollarOutsideFences(source)) throw new Error('Delimiter Math “$” di luar code fence tidak berpasangan; lengkapi rumus sebelum mengimpor.');

  const parsed = markdown.parse(source) as MarkdownNode;
  const imageNodeCount = resolveMarkdownImages(parsed, imageUrls);
  const imageMarkerCount = (stripInlineCodeSpans(outsideFences).match(/!\[/g) ?? []).length;
  if (imageMarkerCount !== imageNodeCount) {
    throw new Error('Format gambar Markdown tidak valid; gunakan ![keterangan](assets/nama-file.png) dengan aset lokal yang dipetakan.');
  }
  return renderMarkdownNode(parsed);
}

function addError(question: MarkdownImportQuestion, line: number, message: string): void {
  if (!question.errors.some((error) => error.message === message)) question.errors.push({ line, message });
}

function addIncomplete(question: MarkdownImportQuestion, message: string): void {
  if (!question.incomplete.includes(message)) question.incomplete.push(message);
}

function contentFields(question: MarkdownImportQuestion): QuestionContentField[] {
  return [
    { label: 'Stem soal', html: question.stem },
    ...question.options.map((option) => ({ label: `Opsi ${option.label}`, html: option.content })),
    { label: 'Pembahasan', html: question.explanation }
  ];
}

type Fence = { marker: '`' | '~'; length: number };

function fenceAt(line: string): Fence | null {
  const match = /^\s*(`{3,}|~{3,})(?:[^`]*)?$/.exec(line);
  if (!match) return null;
  return { marker: match[1][0] as '`' | '~', length: match[1].length };
}

function closesFence(line: string, fence: Fence): boolean {
  const pattern = new RegExp(`^\\s*${fence.marker}{${fence.length},}\\s*$`);
  return pattern.test(line);
}

/** Marks fence delimiters and their contents as opaque to the record grammar. */
function fencedLines(lines: string[]): { opaque: boolean[]; unclosedLine: number | null } {
  const opaque = lines.map(() => false);
  let fence: Fence | null = null;
  let unclosedLine: number | null = null;
  for (let index = 0; index < lines.length; index += 1) {
    const line = lines[index];
    if (!fence) {
      const opening = fenceAt(line);
      if (opening) {
        opaque[index] = true;
        fence = opening;
        unclosedLine = index + 1;
      }
      continue;
    }
    opaque[index] = true;
    if (closesFence(line, fence)) {
      fence = null;
      unclosedLine = null;
    }
  }
  return { opaque, unclosedLine };
}

function hasUnbalancedDollarOutsideFences(source: string): boolean {
  const lines = source.split('\n');
  const { opaque } = fencedLines(lines);
  let count = 0;
  for (const [index, line] of lines.entries()) {
    if (opaque[index]) continue;
    for (let cursor = 0; cursor < line.length; cursor += 1) {
      if (line[cursor] === '$' && line[cursor - 1] !== '\\') count += 1;
    }
  }
  return count % 2 !== 0;
}

function sourceOutsideCodeFences(source: string): string {
  const lines = source.split('\n');
  const { opaque } = fencedLines(lines);
  return lines.map((line, index) => opaque[index] ? '' : line).join('\n');
}

/** Hide CommonMark-style backtick code spans (including multiline spans) from marker counting. */
function stripInlineCodeSpans(text: string): string {
  const characters = text.split('');
  let index = 0;
  while (index < characters.length) {
    if (characters[index] === '\\') {
      index += 2;
      continue;
    }
    if (characters[index] !== '`') {
      index += 1;
      continue;
    }
    let runEnd = index;
    while (runEnd < characters.length && characters[runEnd] === '`') runEnd += 1;
    const fenceLength = runEnd - index;
    let search = runEnd;
    let closingEnd = -1;
    while (search < characters.length) {
      if (characters[search] === '\n') {
        let next = search + 1;
        while (next < characters.length && (characters[next] === ' ' || characters[next] === '\t')) next += 1;
        if (next < characters.length && characters[next] === '\n') break;
        search += 1;
        continue;
      }
      if (characters[search] !== '`') {
        search += 1;
        continue;
      }
      let end = search;
      while (end < characters.length && characters[end] === '`') end += 1;
      if (end - search === fenceLength) {
        closingEnd = end;
        break;
      }
      search = end;
    }
    if (closingEnd < 0) {
      index = runEnd;
      continue;
    }
    for (let cursor = index; cursor < closingEnd; cursor += 1) {
      if (characters[cursor] !== '\n') characters[cursor] = ' ';
    }
    index = closingEnd;
  }
  return characters.join('');
}

function parseQuestionContent(question: MarkdownImportQuestion, lines: string[], sections: Map<string, { start: number; end: number }>, imageUrls: Record<string, string>): void {
  const convert = (name: string): string => {
    const section = sections.get(name);
    if (!section) return '';
    const raw = lines.slice(section.start, section.end).join('\n').trim();
    if (!raw) return '';
    try {
      return markdownQuestionContentToHtml(raw, imageUrls);
    } catch (error) {
      addError(question, section.start + 1, error instanceof Error ? error.message : 'Markdown tidak dapat dikonversi dengan aman.');
      return '';
    }
  };

  question.stem = convert('Stem');
  question.explanation = convert('Explanation');
  if (!question.stem) addError(question, sections.get('Stem')?.start ?? question.line, 'Stem wajib diisi dengan Markdown yang valid.');

  const optionSection = sections.get('Options');
  if (optionSection) {
    const optionLines = lines.slice(optionSection.start, optionSection.end);
    const seen = new Set<string>();
    const parsedOptions: Array<{ label: string; isCorrect: boolean; text: string[]; line: number }> = [];
    let activeOption: (typeof parsedOptions)[number] | null = null;
    for (const [offset, sourceLine] of optionLines.entries()) {
      if (!sourceLine.trim()) continue;
      const match = /^\s*-\s+\[([xX ])\]\s+([A-E])\.\s+(.+?)\s*$/i.exec(sourceLine);
      if (!match) {
        if (/^\s{2,}\S/.test(sourceLine) && activeOption) {
          activeOption.text.push(sourceLine.trim());
          continue;
        }
        addError(question, optionSection.start + offset + 1, 'Opsi harus berbentuk “- [x] A. isi” atau “- [ ] B. isi” dengan label A–E.');
        activeOption = null;
        continue;
      }
      const label = match[2].toUpperCase();
      if (seen.has(label)) {
        addError(question, optionSection.start + offset + 1, `Label opsi ${label} duplikat.`);
        activeOption = null;
        continue;
      }
      seen.add(label);
      activeOption = { label, isCorrect: match[1].toLowerCase() === 'x', text: [match[3]], line: optionSection.start + offset + 1 };
      parsedOptions.push(activeOption);
    }
    for (const option of parsedOptions) {
      try {
        const content = markdownQuestionContentToHtml(option.text.join('\n'), imageUrls);
        if (!content.trim()) throw new Error('Isi opsi wajib diisi.');
        question.options.push({ label: option.label, content, is_correct: option.isCorrect, order_index: question.options.length, line: option.line });
      } catch (error) {
        addError(question, option.line, error instanceof Error ? error.message : 'Isi opsi tidak dapat dikonversi.');
      }
    }
  }

  const answerSection = sections.get('Answer');
  const answer = answerSection ? lines.slice(answerSection.start, answerSection.end).join('\n').trim() : '';
  if (question.type === 'single_choice' || question.type === 'multi_choice') {
    if (answerSection) addError(question, answerSection.start, 'Question pilihan tidak boleh memakai “### Answer”; tandai kunci hanya dengan [x] pada “### Options”.');
    if (!optionSection) addIncomplete(question, 'Bagian “### Options” belum ada.');
    if (question.options.length < 2) addIncomplete(question, 'Pilihan ganda membutuhkan minimal dua opsi lengkap.');
    const correctCount = question.options.filter((option) => option.is_correct).length;
    if (correctCount === 0) addIncomplete(question, 'Kunci jawaban belum ditandai; tidak ada kunci yang akan ditebak otomatis.');
    if (question.type === 'single_choice' && correctCount > 1) addError(question, optionSection?.start ?? question.line, 'Pilihan tunggal harus memiliki tepat satu opsi berkunci.');
  } else {
    if (optionSection && lines.slice(optionSection.start, optionSection.end).some((line) => line.trim())) {
      addError(question, optionSection.start + 1, 'Bagian “### Options” hanya berlaku untuk single_choice dan multi_choice.');
    }
    if (!answerSection || !answer) addIncomplete(question, 'Bagian “### Answer” belum diisi.');
    else if (question.type === 'true_false') {
      const normalized = answer.toLowerCase();
      if (normalized !== 'true' && normalized !== 'false') addError(question, answerSection.start + 1, 'Jawaban true_false harus berupa “true” atau “false”.');
      else question.short_answer = normalized;
    } else if (question.type === 'short_text') {
      if (questionMarkdownUtf8ByteLength(answer) > 200) addError(question, answerSection.start + 1, 'Jawaban short_text maksimal 200 byte UTF-8.');
      else question.short_answer = answer;
    }
  }

  const contentError = questionContentValidationMessage(contentFields(question));
  if (contentError) {
    for (const line of [sections.get('Stem')?.start, sections.get('Options')?.start, sections.get('Explanation')?.start]) {
      if (line !== undefined) addError(question, line + 1, contentError);
    }
  }
}

export type QuestionMarkdownParseOptions = {
  imageUrls?: Record<string, string>;
  /** Bila diisi, setiap record wajib memakai nama subtes yang terdaftar (setelah trim). */
  allowedSubtests?: readonly string[];
};

const SUBTEST_NOT_CONFIGURED_MARKER = 'tidak terdaftar pada konfigurasi subtes tryout';

function subtestMismatchMessage(name: string, allowed: ReadonlySet<string>): string {
  const available = allowed.size > 0
    ? ` (tersedia: ${[...allowed].join(', ')})`
    : '; belum ada subtes terkonfigurasi pada tryout';
  return `Subtes “${name}” ${SUBTEST_NOT_CONFIGURED_MARKER}${available}.`;
}

export function parseQuestionMarkdown(source: string, options: QuestionMarkdownParseOptions = {}): MarkdownImportResult {
  const imageUrls = options.imageUrls ?? {};
  const allowedSubtests = options.allowedSubtests
    ? new Set(options.allowedSubtests.map((name) => name.trim()).filter((name) => name.length > 0))
    : null;
  const cleanSource = source.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n');
  const lines = cleanSource.split('\n');
  const diagnostics: ImportDiagnostic[] = [];
  const result: MarkdownImportResult = { title: '', source: '', questions: [], diagnostics, readyCount: 0, draftCount: 0, reviewCount: 0 };
  if (lines[0]?.trim() !== '---') {
    diagnostics.push({ line: 1, message: 'File harus diawali front matter canonical Markdown (---), format mahasigma-questions versi 1.' });
    result.reviewCount = 1;
    return result;
  }

  const endMetadata = lines.findIndex((line, index) => index > 0 && line.trim() === '---');
  if (endMetadata < 0) {
    diagnostics.push({ line: 1, message: 'Front matter tidak ditutup dengan ---.' });
    result.reviewCount = 1;
    return result;
  }
  const metadata = new Map<string, string>();
  for (let index = 1; index < endMetadata; index += 1) {
    const line = lines[index];
    if (!line.trim()) continue;
    const match = /^([a-z][a-z0-9_-]*):\s*(.*?)\s*$/.exec(line);
    if (!match) {
      diagnostics.push({ line: index + 1, message: 'Metadata harus berbentuk “key: value”.' });
      continue;
    }
    if (metadata.has(match[1])) diagnostics.push({ line: index + 1, message: `Metadata “${match[1]}” duplikat.` });
    metadata.set(match[1], match[2]);
  }
  if (metadata.get('format') !== QUESTION_MARKDOWN_FORMAT) diagnostics.push({ line: 2, message: `Metadata format harus “${QUESTION_MARKDOWN_FORMAT}”.` });
  if (metadata.get('version') !== QUESTION_MARKDOWN_VERSION) diagnostics.push({ line: 2, message: `Versi format harus “${QUESTION_MARKDOWN_VERSION}”.` });
  for (const [key, value] of metadata) {
    if (!['format', 'version', 'title', 'source', 'page'].includes(key)) diagnostics.push({ line: 2, message: `Metadata “${key}” tidak dikenal; hapus atau dokumentasikan di luar file.` });
    if (key === 'title') result.title = value;
    if (key === 'source') result.source = value;
  }

  const bodyLines = lines.slice(endMetadata + 1);
  const bodyFenceScan = fencedLines(bodyLines);
  if (bodyFenceScan.unclosedLine !== null) diagnostics.push({
    line: endMetadata + bodyFenceScan.unclosedLine + 1,
    message: 'Code fence harus ditutup sebelum akhir file.'
  });

  const boundaryPattern = /^## Question:\s*([A-Za-z0-9_-]+)\s*$/;
  const boundaries: Array<{ index: number; key: string }> = [];
  for (let index = endMetadata + 1; index < lines.length; index += 1) {
    if (bodyFenceScan.opaque[index - endMetadata - 1]) continue;
    const match = boundaryPattern.exec(lines[index]);
    if (match) boundaries.push({ index, key: match[1] });
  }
  if (!boundaries.length) diagnostics.push({ line: endMetadata + 2, message: 'Tidak ada question boundary “## Question: key”.' });

  for (const [questionIndex, boundary] of boundaries.entries()) {
    const stop = boundaries[questionIndex + 1]?.index ?? lines.length;
    const question: MarkdownImportQuestion = {
      key: boundary.key,
      sourceIndex: questionIndex,
      line: boundary.index + 1,
      subtest: '',
      type: '',
      stem: '',
      explanation: '',
      short_answer: '',
      options: [],
      errors: [],
      warnings: [],
      incomplete: [],
      status: 'ready',
      statusExplicit: false,
      importable: false,
      ready: false
    };
    const sections = new Map<string, { start: number; end: number }>();
    const propertyLines: Array<{ index: number; line: string }> = [];
    let currentSection = '';
    const questionLines = lines.slice(boundary.index, stop);
    const questionFences = fencedLines(questionLines);
    for (let index = boundary.index + 1; index < stop; index += 1) {
      if (questionFences.opaque[index - boundary.index]) {
        if (currentSection) {
          const section = sections.get(currentSection);
          if (section) section.end = index + 1;
        }
        continue;
      }
      const line = lines[index];
      const sectionHeading = /^###\s+(.+?)\s*$/.exec(line);
      if (sectionHeading) {
        const previous = sections.get(currentSection);
        if (previous) previous.end = index;
        const name = sectionHeading[1];
        if (!['Stem', 'Options', 'Answer', 'Explanation'].includes(name)) addError(question, index + 1, `Section “${name}” tidak dikenal.`);
        if (sections.has(name)) addError(question, index + 1, `Section “${name}” muncul lebih dari sekali.`);
        else sections.set(name, { start: index + 1, end: stop });
        currentSection = name;
        continue;
      }
      if (/^##\s+/.test(line)) {
        addError(question, index + 1, 'Heading “##” hanya boleh menjadi boundary “## Question: key”.');
        continue;
      }
      if (currentSection) {
        const section = sections.get(currentSection);
        if (section) section.end = index + 1;
        continue;
      }
      if (line.trim()) propertyLines.push({ index, line });
    }

    for (const item of propertyLines) {
      const match = /^([a-z][a-z0-9_-]*):\s*(.*?)\s*$/.exec(item.line);
      if (!match) {
        addError(question, item.index + 1, 'Sebelum section gunakan metadata question berbentuk “subtest: …”, “type: …”, “status: …”, “source: …”, atau “page: …”.');
        continue;
      }
      const [, key, value] = match;
      if (key === 'subtest') {
        if (question.subtest) addError(question, item.index + 1, 'Metadata subtest duplikat.');
        question.subtest = value;
      } else if (key === 'type') {
        if (question.type) addError(question, item.index + 1, 'Metadata type duplikat.');
        if (['single_choice', 'multi_choice', 'true_false', 'short_text'].includes(value)) question.type = value as QuestionType;
        else addError(question, item.index + 1, `Tipe “${value}” tidak dikenal.`);
      } else if (key === 'status') {
        if (question.statusExplicit) addError(question, item.index + 1, 'Metadata status duplikat.');
        question.statusExplicit = true;
        if (value === 'draft' || value === 'ready') question.status = value;
        else addError(question, item.index + 1, 'Status harus draft atau ready.');
      } else if (!['source', 'page'].includes(key)) {
        addError(question, item.index + 1, `Metadata question “${key}” tidak dikenal.`);
      }
    }
    if (!question.subtest.trim()) addError(question, question.line, 'Subtes wajib diisi.');
    else if (allowedSubtests) {
      const name = question.subtest.trim();
      if (!allowedSubtests.has(name)) {
        addError(question, question.line, subtestMismatchMessage(name, allowedSubtests));
      }
    }
    if (!question.type) addError(question, question.line, 'Type wajib diisi.');

    parseQuestionContent(question, lines, sections, imageUrls);
    result.questions.push(question);
  }

  if (diagnostics.length) {
    for (const question of result.questions) {
      for (const diagnostic of diagnostics) addError(question, diagnostic.line, `Metadata/file: ${diagnostic.message}`);
    }
  }

  const seen = new Map<string, string>();
  const keyCounts = new Map<string, number>();
  for (const question of result.questions) keyCounts.set(question.key, (keyCounts.get(question.key) ?? 0) + 1);
  for (const question of result.questions) {
    if ((keyCounts.get(question.key) ?? 0) > 1) addError(question, question.line, `Question key “${question.key}” duplikat; semua record dengan key ini diblokir.`);
    const signature = JSON.stringify({
      subtest: question.subtest.trim().toLowerCase(),
      type: question.type,
      stem: question.stem,
      options: question.options.map(({ label, content, is_correct }) => ({ label, content, is_correct })),
      short_answer: question.short_answer
    });
    const existing = seen.get(signature);
    if (existing) question.warnings.push(`Konten duplikat dengan question “${existing}” dalam file ini; periksa sebelum impor.`);
    else seen.set(signature, question.key);
    if (!question.statusExplicit && question.incomplete.length) question.status = 'draft';
    if (question.status === 'ready' && question.incomplete.length) {
      addError(question, question.line, 'Status ready memerlukan opsi/kunci jawaban yang lengkap; gunakan status draft untuk disimpan tanpa menebak kunci.');
    }
    question.importable = question.errors.length === 0;
    question.ready = question.importable && question.status === 'ready';
  }
  result.readyCount = result.questions.filter((question) => question.ready).length;
  result.draftCount = result.questions.filter((question) => question.importable && question.status === 'draft').length;
  result.reviewCount = result.questions.filter((question) => !question.importable).length + (diagnostics.length && result.questions.length === 0 ? 1 : 0);
  return result;
}

export function markdownImportQuestionInput(question: MarkdownImportQuestion): AdminQuestionInput {
  return {
    subtest: question.subtest.trim(),
    type: question.type as QuestionType,
    status: question.status,
    stem: question.stem,
    explanation: question.explanation || null,
    short_answer: question.type === 'single_choice' || question.type === 'multi_choice' ? null : question.short_answer || null,
    options: question.type === 'single_choice' || question.type === 'multi_choice'
      ? question.options.map(({ label, content, is_correct }, order_index) => ({ label, content, is_correct, order_index }))
      : []
  };
}

export function questionMarkdownUsesImageUrl(question: MarkdownImportQuestion, url: string): boolean {
  const marker = `src="${url}"`;
  return question.stem.includes(marker)
    || question.explanation.includes(marker)
    || question.options.some((option) => option.content.includes(marker));
}

/** Only a created question that kept its rich content can confirm an upload is attached. */
export function questionMarkdownUploadConfirmed(
  url: string,
  questions: MarkdownImportQuestion[],
  created: Record<string, { richContentLost?: boolean }>
): boolean {
  return questions.some((question) =>
    created[question.key]?.richContentLost === false && questionMarkdownUsesImageUrl(question, url)
  );
}

export type QuestionMarkdownAssetCandidate = {
  name: string;
  type: string;
  size: number;
  webkitRelativePath?: string;
};

export type QuestionMarkdownAssetPlanItem<T extends QuestionMarkdownAssetCandidate = QuestionMarkdownAssetCandidate> = {
  ref: string;
  status: 'ready' | 'missing' | 'ambiguous' | 'invalid';
  file?: T;
  message: string;
};

export type QuestionMarkdownAssetPlan<T extends QuestionMarkdownAssetCandidate = QuestionMarkdownAssetCandidate> = {
  items: Array<QuestionMarkdownAssetPlanItem<T>>;
  unreferencedFiles: T[];
  missingRefs: string[];
  allReferencedReady: boolean;
  hasBlockingSelectionError: boolean;
};

const QUESTION_MARKDOWN_ASSET_FILENAME_PATTERN = /^[a-z0-9][a-z0-9._-]*\.(?:png|jpe?g|webp)$/i;

/** Browser paths are normalized to a basename; any traversal segment is rejected. */
export function questionMarkdownAssetBasename(value: string): string {
  const normalized = value.replace(/\\/g, '/').replace(/^\.\/+/, '');
  const segments = normalized.split('/').filter((segment) => segment.length > 0 && segment !== '.');
  if (!segments.length || segments.some((segment) => segment === '..')) return '';
  return segments.at(-1) ?? '';
}

export function planQuestionMarkdownAssets<T extends QuestionMarkdownAssetCandidate>(
  references: string[],
  files: T[]
): QuestionMarkdownAssetPlan<T> {
  const candidatesByBasename = new Map<string, T[]>();
  for (const file of files) {
    const basename = questionMarkdownAssetBasename(file.webkitRelativePath || file.name);
    if (!basename || basename.includes('..') || !QUESTION_MARKDOWN_ASSET_FILENAME_PATTERN.test(basename)) continue;
    const key = basename.toLowerCase();
    const existing = candidatesByBasename.get(key) ?? [];
    existing.push(file);
    candidatesByBasename.set(key, existing);
  }
  const uniqueReferences = [...new Set(references)];
  const referencedBasenames = new Set<string>();
  const items = uniqueReferences.map((ref): QuestionMarkdownAssetPlanItem<T> => {
    if (!isQuestionMarkdownAssetRef(ref)) {
      const external = /^(?:https?:)?\/\//i.test(ref) || /^data:/i.test(ref);
      return {
        ref,
        status: 'invalid',
        message: external
          ? `Gambar eksternal/data URI “${ref}” tidak didukung; gunakan aset lokal assets/...`
          : `Referensi gambar “${ref || '(kosong)'}” tidak didukung; gunakan path relatif assets/<nama>.png|.jpg|.jpeg|.webp tanpa path traversal.`
      };
    }
    const basename = ref.slice('assets/'.length);
    const key = basename.toLowerCase();
    referencedBasenames.add(key);
    const candidates = candidatesByBasename.get(key) ?? [];
    if (!candidates.length) {
      return { ref, status: 'missing', message: `Gambar “${ref}” belum dipilih; pilih file aset yang dirujuk.` };
    }
    if (candidates.length > 1) {
      return {
        ref,
        status: 'ambiguous',
        message: `Nama file “${basename}” ganda/ambigu di pilihan aset; pilih hanya satu file dengan nama tersebut.`
      };
    }
    const file = candidates[0];
    try {
      validateQuestionImage(file);
    } catch (error) {
      return {
        ref,
        status: 'invalid',
        file,
        message: `Gambar “${ref}” tidak valid: ${error instanceof Error ? error.message : 'format atau ukuran tidak didukung.'}`
      };
    }
    return { ref, status: 'ready', file, message: 'Siap diunggah saat impor.' };
  });
  const unreferencedFiles = files.filter((file) => {
    const basename = questionMarkdownAssetBasename(file.webkitRelativePath || file.name);
    if (!basename || !QUESTION_MARKDOWN_ASSET_FILENAME_PATTERN.test(basename)) return true;
    return !referencedBasenames.has(basename.toLowerCase());
  });
  return {
    items,
    unreferencedFiles,
    missingRefs: items.filter((item) => item.status === 'missing').map((item) => item.ref),
    allReferencedReady: items.every((item) => item.status === 'ready'),
    hasBlockingSelectionError: items.some((item) => item.status === 'ambiguous' || (item.status === 'invalid' && item.file !== undefined))
  };
}

/** Invalid file selections and ambiguous basenames block the whole import action. */
export function questionMarkdownAssetSelectionErrors<T extends QuestionMarkdownAssetCandidate>(
  plan: QuestionMarkdownAssetPlan<T>
): Record<string, string> {
  return Object.fromEntries(plan.items
    .filter((item) => item.status === 'ambiguous' || (item.status === 'invalid' && item.file !== undefined))
    .map((item) => [item.ref, item.message]));
}

function questionMarkdownPendingImageUrls(pendingRefs: string[]): Record<string, string> {
  const placeholders: Record<string, string> = {};
  for (const [index, ref] of pendingRefs.entries()) placeholders[ref] = `/uploads/pending-${index}.png`;
  return placeholders;
}

function replacePendingQuestionImages(html: string, pendingPlaceholders: Record<string, string>): string {
  let result = html;
  for (const [ref, url] of Object.entries(pendingPlaceholders)) {
    const escapedUrl = url.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    const pattern = new RegExp(`<img\\b[^>]*\\bsrc="${escapedUrl}"[^>]*>`, 'g');
    result = result.replace(pattern, `<em>[Gambar ${escapeHtml(ref)} menunggu diunggah saat impor]</em>`);
  }
  return result;
}

/**
 * Display-only preview for selected assets that have not been uploaded yet.
 * Uses the same placeholders as readiness, then replaces pending images with a
 * text placeholder so the preview never requests a non-existent /uploads URL.
 */
export function questionMarkdownPreviewWithPendingAssets(
  source: string,
  imageUrls: Record<string, string>,
  pendingRefs: string[],
  allowedSubtests?: readonly string[]
): MarkdownImportResult {
  const pending = [...new Set(pendingRefs)].filter((ref) => isQuestionMarkdownAssetRef(ref) && !imageUrls[ref]);
  if (!pending.length) return parseQuestionMarkdown(source, { imageUrls, allowedSubtests });
  const placeholders = questionMarkdownPendingImageUrls(pending);
  const parsed = parseQuestionMarkdown(source, { imageUrls: { ...imageUrls, ...placeholders }, allowedSubtests });
  const replace = (html: string) => replacePendingQuestionImages(html, placeholders);
  return {
    ...parsed,
    questions: parsed.questions.map((question) => ({
      ...question,
      stem: replace(question.stem),
      explanation: replace(question.explanation),
      options: question.options.map((option) => ({ ...option, content: replace(option.content) }))
    }))
  };
}

export type QuestionMarkdownImportReadinessOptions = {
  source: string;
  imageUrls?: Record<string, string>;
  pendingRefs?: string[];
  handledKeys?: Iterable<string>;
  blockingAssetErrors?: Record<string, string>;
  allowedSubtests?: readonly string[];
};

export type QuestionMarkdownImportReadiness = {
  importableCount: number;
  pendingUploadRefs: string[];
  canImport: boolean;
  blockedReason: string;
};

/**
 * Decides whether import may run and which pending uploads are actually needed
 * by at least one importable question. Pending refs are mapped to local-only
 * placeholder /uploads URLs for this assessment; nothing is uploaded here.
 */
export function questionMarkdownImportReadiness(options: QuestionMarkdownImportReadinessOptions): QuestionMarkdownImportReadiness {
  const imageUrls = options.imageUrls ?? {};
  const blockingAssetErrors = options.blockingAssetErrors ?? {};
  if (Object.keys(blockingAssetErrors).length > 0) {
    return {
      importableCount: 0,
      pendingUploadRefs: [],
      canImport: false,
      blockedReason: 'Pilihan aset gambar tidak valid atau ambigu; perbaiki pilihan aset sebelum impor. Tidak ada gambar yang diunggah atau soal yang dikirim.'
    };
  }
  const pendingRefs = [...new Set(options.pendingRefs ?? [])].filter((ref) => isQuestionMarkdownAssetRef(ref) && !imageUrls[ref]);
  const placeholders = questionMarkdownPendingImageUrls(pendingRefs);
  const parsed = parseQuestionMarkdown(options.source, {
    imageUrls: { ...imageUrls, ...placeholders },
    allowedSubtests: options.allowedSubtests
  });
  const handled = new Set(options.handledKeys ?? []);
  const importableQuestions = parsed.questions.filter((question) => question.importable && !handled.has(question.key));
  const pendingUploadRefs = pendingRefs.filter((ref) =>
    importableQuestions.some((question) => questionMarkdownUsesImageUrl(question, placeholders[ref]))
  );
  if (!importableQuestions.length) {
    const subtestMismatch = options.allowedSubtests !== undefined
      && parsed.questions.some((question) =>
        question.errors.some((error) => error.message.includes(SUBTEST_NOT_CONFIGURED_MARKER))
      );
    return {
      importableCount: 0,
      pendingUploadRefs: [],
      canImport: false,
      blockedReason: subtestMismatch
        ? 'Tidak ada soal dengan subtes terdaftar yang dapat diimpor; perbaiki label subtes sesuai konfigurasi tryout. Tidak ada gambar yang diunggah atau soal yang dikirim.'
        : pendingRefs.length
          ? 'Tidak ada soal yang dapat diimpor; gambar yang dipilih tidak dirujuk oleh soal yang dapat diimpor sehingga tidak diunggah.'
          : 'Tidak ada soal yang dapat diimpor; tidak ada gambar yang diunggah.'
    };
  }
  return {
    importableCount: importableQuestions.length,
    pendingUploadRefs,
    canImport: true,
    blockedReason: ''
  };
}

export type QuestionMarkdownAssetUploadResult = {
  urls: Record<string, string>;
  errors: Record<string, string>;
  uploaded: Array<{ ref: string; url: string }>;
};

export async function uploadQuestionMarkdownAssets<T extends Pick<File, 'type' | 'size'>>(
  items: Array<{ ref: string; file: T }>,
  upload: (file: T) => Promise<{ url: string }>,
  describeError: (error: unknown) => string = (error) => (error instanceof Error ? error.message : 'Unggah gambar gagal.')
): Promise<QuestionMarkdownAssetUploadResult> {
  const result: QuestionMarkdownAssetUploadResult = { urls: {}, errors: {}, uploaded: [] };
  const validationErrors: Record<string, string> = {};
  for (const item of items) {
    if (!isQuestionMarkdownAssetRef(item.ref)) {
      validationErrors[item.ref] = `Referensi gambar “${item.ref}” tidak didukung.`;
      continue;
    }
    try {
      validateQuestionImage(item.file);
    } catch (error) {
      validationErrors[item.ref] = describeError(error);
    }
  }
  if (Object.keys(validationErrors).length) {
    result.errors = validationErrors;
    return result;
  }
  for (const item of items) {
    try {
      const response = await upload(item.file);
      if (!response || typeof response.url !== 'string' || !isQuestionUploadUrl(response.url)) {
        throw new Error('API mengembalikan URL upload yang tidak aman; hanya URL /uploads/... yang diizinkan.');
      }
      result.urls[item.ref] = response.url;
      result.uploaded.push({ ref: item.ref, url: response.url });
    } catch (error) {
      result.errors[item.ref] = describeError(error);
    }
  }
  return result;
}

export type MarkdownImportOutcome = {
  created: Array<{ key: string; id: number; status: QuestionStatus; richContentLost: boolean }>;
  rejected: Array<{ key: string; message: string }>;
  unknown: Array<{ key: string; message: string }>;
  notAttempted: string[];
};

function emptyImportOutcome(): MarkdownImportOutcome {
  return { created: [], rejected: [], unknown: [], notAttempted: [] };
}

/** Guard exact source bytes for the current component lifetime only. */
export async function runQuestionMarkdownImportGuarded<T extends { id: number; stem: string; explanation?: string | null; options: Array<{ label: string; content: string }> }>(
  source: string,
  attemptedFingerprints: Set<string>,
  questions: MarkdownImportQuestion[],
  create: (input: AdminQuestionInput) => Promise<T>,
  lostContent: (sent: string, received: string) => boolean
): Promise<{ blocked: boolean; fingerprint: string; outcome: MarkdownImportOutcome }> {
  if (questionMarkdownUtf8ByteLength(source) > MAX_QUESTION_MARKDOWN_BYTES) {
    return { blocked: true, fingerprint: '', outcome: emptyImportOutcome() };
  }
  const fingerprint = await questionMarkdownSourceFingerprint(source);
  if (attemptedFingerprints.has(fingerprint)) return { blocked: true, fingerprint, outcome: emptyImportOutcome() };
  const outcome = await runQuestionMarkdownImport(questions, create, lostContent);
  if (outcome.created.length || outcome.unknown.length) attemptedFingerprints.add(fingerprint);
  return { blocked: false, fingerprint, outcome };
}

export async function runQuestionMarkdownImport<T extends { id: number; stem: string; explanation?: string | null; options: Array<{ label: string; content: string }> }>(
  questions: MarkdownImportQuestion[],
  create: (input: AdminQuestionInput) => Promise<T>,
  lostContent: (sent: string, received: string) => boolean
): Promise<MarkdownImportOutcome> {
  const outcome: MarkdownImportOutcome = { created: [], rejected: [], unknown: [], notAttempted: [] };
  for (const [index, question] of questions.entries()) {
    if (!question.importable) continue;
    const fields = contentFields(question);
    let allowed = false;
    submitQuestionContentIfSafe(fields, () => { allowed = true; });
    if (!allowed) {
      const message = questionContentValidationMessage(fields) || 'Konten tidak lolos pemeriksaan keamanan.';
      addError(question, question.line, message);
      question.importable = false;
      question.ready = false;
      continue;
    }
    try {
      const input = markdownImportQuestionInput(question);
      const saved = await create(input);
      const sentOptions = input.options ?? [];
      const richContentLost = lostContent(input.stem, saved.stem)
        || lostContent(input.explanation ?? '', saved.explanation ?? '')
        || sentOptions.some((option) => lostContent(option.content, saved.options.find((received) => received.label === option.label)?.content ?? ''));
      outcome.created.push({ key: question.key, id: saved.id, status: question.status, richContentLost });
    } catch (error) {
      const status = typeof error === 'object' && error !== null && 'status' in error ? Number((error as { status: unknown }).status) : 0;
      const message = error instanceof Error ? error.message : 'Permintaan gagal tanpa detail.';
      if (status === 0 || status >= 500 || !(error instanceof Error)) {
        outcome.unknown.push({ key: question.key, message: `${message} Status penyimpanan tidak diketahui; jangan kirim ulang sebelum memeriksa daftar soal tryout.` });
        outcome.notAttempted.push(...questions.slice(index + 1).filter((candidate) => candidate.importable).map((candidate) => candidate.key));
        break;
      }
      outcome.rejected.push({ key: question.key, message });
    }
  }
  return outcome;
}
