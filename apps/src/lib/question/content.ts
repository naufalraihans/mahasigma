/** Upload URLs accepted for question images: API-relative /uploads/<safe name>. */
export function isQuestionUploadUrl(value: string): boolean {
  return /^\/uploads\/[a-z0-9][a-z0-9._-]*$/i.test(value);
}

/** API upload URLs belong to the API origin, not the SvelteKit origin. */
export function resolveQuestionImageUrl(value: string, apiOrigin: string): string {
  if (!value || (!value.startsWith('/uploads/') && !/^https?:\/\//i.test(value))) throw new Error('URL gambar tidak aman.');
  const base = new URL(apiOrigin);
  const url = new URL(value, base.origin);
  if (url.username || url.password || (url.protocol !== 'https:' && !(url.protocol === 'http:' && url.origin === base.origin))) throw new Error('URL gambar tidak aman.');
  if (value.startsWith('/') && !isQuestionUploadUrl(value)) throw new Error('Lokasi gambar tidak didukung.');
  return url.href;
}

export type QuestionContentIssue = {
  feature: string;
  detail: string;
};

export type QuestionContentField = {
  label: string;
  html: string;
};

const QUESTION_SAFE_TAGS = new Set([
  'p', 'br', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'strong', 'b', 'em', 'i', 's', 'del',
  'ul', 'ol', 'li', 'blockquote', 'code', 'pre', 'hr', 'a', 'table', 'caption', 'colgroup',
  'col', 'thead', 'tbody', 'tfoot', 'tr', 'th', 'td', 'img'
]);

const QUESTION_UNSUPPORTED_TAGS: Record<string, QuestionContentIssue> = {
  u: { feature: 'underline', detail: 'Underline tidak dipertahankan oleh sanitizer soal.' },
  mark: { feature: 'highlight', detail: 'Highlight warna tidak dipertahankan oleh sanitizer soal.' },
  sub: { feature: 'subscript', detail: 'Subscript tidak dipertahankan oleh sanitizer soal.' },
  sup: { feature: 'superscript', detail: 'Superscript tidak dipertahankan oleh sanitizer soal.' },
  font: { feature: 'font/style', detail: 'Font atau style inline tidak dipertahankan oleh sanitizer soal.' },
  video: { feature: 'video', detail: 'Video sengaja tidak didukung untuk konten soal.' },
  audio: { feature: 'audio', detail: 'Audio sengaja tidak didukung untuk konten soal.' },
  iframe: { feature: 'iframe/embed', detail: 'Iframe/embed sengaja tidak didukung untuk konten soal.' },
  embed: { feature: 'embed', detail: 'Embed sengaja tidak didukung untuk konten soal.' },
  object: { feature: 'object/embed', detail: 'Object/embed sengaja tidak didukung untuk konten soal.' },
  svg: { feature: 'SVG', detail: 'SVG tidak dipertahankan oleh sanitizer soal.' },
  script: { feature: 'script', detail: 'Script tidak boleh berada di konten soal.' },
  style: { feature: 'style', detail: 'Style inline tidak dipertahankan oleh sanitizer soal.' },
  link: { feature: 'style/link', detail: 'Link stylesheet tidak didukung di konten soal.' },
  form: { feature: 'form', detail: 'Form tidak didukung di konten soal.' },
  input: { feature: 'checkbox/input', detail: 'Input/checkbox tidak dipertahankan oleh sanitizer soal.' },
  label: { feature: 'checkbox/label', detail: 'Label checkbox tidak dipertahankan oleh sanitizer soal.' }
};

function addQuestionIssue(issues: QuestionContentIssue[], issue: QuestionContentIssue): void {
  if (!issues.some((item) => item.feature === issue.feature)) issues.push(issue);
}

function isAllowedQuestionAttribute(tag: string, name: string, value: string): boolean {
  if (tag === 'a' && (name === 'href' || name === 'title')) return true;
  if (tag === 'img' && (name === 'src' || name === 'alt' || name === 'title')) return true;
  if ((tag === 'th' || tag === 'td') && ['colspan', 'rowspan'].includes(name)) return true;
  if (tag === 'th' && name === 'scope') return true;
  if (tag === 'col' && name === 'span') return true;
  if (tag === 'span' && name === 'data-type' && value === 'inline-math') return true;
  if (tag === 'span' && name === 'data-latex') return true;
  if (tag === 'div' && name === 'data-type' && value === 'block-math') return true;
  if (tag === 'div' && name === 'data-latex') return true;
  if (tag === 'div' && name === 'class' && value === 'callout') return true;
  if (tag === 'div' && name === 'emoji') return true;
  return false;
}

function isSafeQuestionURL(value: string, image = false): boolean {
  if (image) return isQuestionUploadUrl(value);
  if (!image && !/^https?:\/\/[^\s]+$/i.test(value)) return false;
  try {
    const url = new URL(value);
    return (image ? url.protocol === 'https:' : ['http:', 'https:'].includes(url.protocol))
      && Boolean(url.hostname) && !url.username && !url.password;
  } catch {
    return false;
  }
}

function isSafeQuestionEmoji(value: string): boolean {
  if (!value || Array.from(value).length > 16 || /[\s\u0000-\u001f\u007f<>&"'`]/u.test(value)) return false;
  return !Array.from(value).some((character) => {
    const code = character.codePointAt(0) ?? 0;
    return (code >= 0x200b && code <= 0x200f && code !== 0x200d)
      || (code >= 0x202a && code <= 0x202e)
      || (code >= 0x2060 && code <= 0x206f);
  });
}

function isSafeQuestionMath(tag: string, attributes: Map<string, string>, hasChildren: boolean): boolean {
  const expectedType = tag === 'span' ? 'inline-math' : tag === 'div' ? 'block-math' : '';
  const latex = attributes.get('data-latex') ?? '';
  const type = attributes.get('data-type');
  return Boolean(expectedType && type === expectedType && latex.trim() && new TextEncoder().encode(latex).length <= 2048
    && !/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/u.test(latex)
    && !attributes.has('class') && !attributes.has('emoji') && !hasChildren);
}

function validateQuestionAttributeValue(tag: string, name: string, value: string): string | null {
  if (tag === 'a' && name === 'href' && !isSafeQuestionURL(value)) return 'Tautan harus memakai URL HTTP(S) absolut yang aman.';
  if (tag === 'img' && name === 'src' && !isSafeQuestionURL(value, true)) return 'Gambar harus berasal dari upload admin (/uploads/); unggah ulang gambar eksternal.';
  if ((tag === 'td' || tag === 'th') && ['colspan', 'rowspan'].includes(name) && !/^(?:[1-9]\d{0,2}|1000)$/.test(value)) {
    return 'Span tabel harus berupa bilangan 1 sampai 1000.';
  }
  if (tag === 'col' && name === 'span' && !/^(?:[1-9]\d{0,2}|1000)$/.test(value)) {
    return 'Span kolom tabel harus berupa bilangan 1 sampai 1000.';
  }
  if (tag === 'th' && name === 'scope' && !['row', 'col', 'rowgroup', 'colgroup'].includes(value)) {
    return 'Scope header tabel tidak didukung.';
  }
  if (tag === 'div' && name === 'emoji' && !isSafeQuestionEmoji(value)) {
    return 'Ikon Callout harus berupa teks/emoji pendek yang aman.';
  }
  return null;
}

function hasMalformedQuestionWrapperHTML(html: string): boolean {
  const wrappers: string[] = [];
  const tags = /<(\/?)\s*(span|div)\b([^>]*)>/gi;
  let match: RegExpExecArray | null;
  while ((match = tags.exec(html))) {
    const closing = Boolean(match[1]);
    const tag = match[2].toLowerCase();
    const attributes = match[3];
    if (!closing && /\/\s*$/.test(attributes)) return true;
    if (closing) {
      if (wrappers.pop() !== tag) return true;
    } else {
      wrappers.push(tag);
    }
  }
  return wrappers.length > 0;
}

function inspectQuestionContentWithoutDOM(html: string): QuestionContentIssue[] {
  const issues: QuestionContentIssue[] = [];
  const add = (feature: string, detail: string) => addQuestionIssue(issues, { feature, detail });

  if (/<(?:ul|li)\b[^>]*\bdata-type\s*=\s*["'](?:tasklist|taskitem)["']/i.test(html)
    || /<input\b[^>]*\btype\s*=\s*["']checkbox["']/i.test(html)
    || /<label\b/i.test(html)) {
    add('task list/checkbox', 'Task list dan checkbox tidak dipertahankan oleh sanitizer soal.');
  }
  for (const [tag, issue] of Object.entries(QUESTION_UNSUPPORTED_TAGS)) {
    if (new RegExp(`<${tag}\\b`, 'i').test(html)) addQuestionIssue(issues, issue);
  }
  if (/data-type\s*=\s*["']mermaid["']/i.test(html)) {
    add('Mermaid', 'Diagram Mermaid tidak dipertahankan oleh sanitizer soal.');
  }
  if (/\b(?:style|color|bgcolor|font-size|text-align|align|data-align|data-color|data-font-size|data-highlight)\s*=/i.test(html)) {
    add('style/warna/perataan', 'Style, warna, ukuran font, dan perataan tidak dipertahankan oleh sanitizer soal.');
  }
  if (/<img\b[^>]*\b(?:width|height|align)\s*=/i.test(html)) {
    add('ukuran/perataan gambar', 'Ukuran atau perataan gambar tidak dipertahankan; gunakan gambar upload tanpa resize/alignment.');
  }
  if (/\b(?:target|rel)\s*=/i.test(html)) {
    add('atribut link', 'Atribut target/rel link tidak dipertahankan; gunakan link HTTP(S) biasa.');
  }
  const classPattern = /<([a-z][a-z0-9-]*)\b[^>]*\bclass\s*=\s*["']([^"']*)["']/gi;
  let classMatch: RegExpExecArray | null;
  while ((classMatch = classPattern.exec(html))) {
    if (!(classMatch[1].toLowerCase() === 'div' && classMatch[2] === 'callout')) {
      add('class HTML', 'Class HTML tidak dipertahankan oleh sanitizer soal.');
      break;
    }
  }
  const tagPattern = /<([a-z][a-z0-9-]*)\b([^>]*)>/gi;
  let tagMatch: RegExpExecArray | null;
  while ((tagMatch = tagPattern.exec(html))) {
    const tag = tagMatch[1].toLowerCase();
    const rawAttrs = tagMatch[2];
    const attributes = new Map<string, string>();
    const attributeCounts = new Map<string, number>();
    const attrPattern = /([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?/g;
    let attrMatch: RegExpExecArray | null;
    while ((attrMatch = attrPattern.exec(rawAttrs))) {
      const name = attrMatch[1].toLowerCase();
      attributeCounts.set(name, (attributeCounts.get(name) ?? 0) + 1);
      attributes.set(name, attrMatch[2] ?? attrMatch[3] ?? attrMatch[4] ?? '');
    }
    if (['span', 'div'].includes(tag) && [...attributeCounts.values()].some((count) => count > 1)) {
      add('atribut Math/Callout duplikat', 'Atribut Math/Callout duplikat tidak dipertahankan oleh sanitizer soal.');
    }
    const dataType = attributes.get('data-type')?.toLowerCase();
    if (dataType === 'tasklist' || dataType === 'taskitem') add('task list/checkbox', 'Task list dan checkbox tidak dipertahankan oleh sanitizer soal.');
    if (dataType === 'mermaid') add('Mermaid', 'Diagram Mermaid tidak dipertahankan oleh sanitizer soal.');
    if ((tag === 'span' && dataType === 'inline-math' || tag === 'div' && dataType === 'block-math')) {
      const closing = new RegExp(`</${tag}\\s*>`, 'i');
      const tail = html.slice(tagPattern.lastIndex);
      const end = closing.exec(tail);
      const hasChildren = Boolean(end && tail.slice(0, end.index));
      if (!isSafeQuestionMath(tag, attributes, hasChildren)) {
        add('Math/LaTeX', 'Math tidak valid atau memiliki isi/atribut yang akan dihapus; gunakan node Math Edra tanpa teks di dalamnya.');
      }
    }
    if (tag === 'div' && attributes.get('class') === 'callout'
      && [...attributes.keys()].some((name) => !['class', 'emoji'].includes(name))) {
      add('Callout', 'Atribut Callout tambahan tidak dipertahankan oleh sanitizer soal.');
    }
    if (attributes.has('data-media-type') && ['video', 'audio', 'iframe'].includes(attributes.get('data-media-type')!.toLowerCase())) {
      add('media embed', 'Placeholder video/audio/iframe tidak didukung untuk konten soal.');
    }
    if (tag === 'img' && !attributes.has('src')) add('gambar', 'Gambar harus mempunyai URL hasil upload admin.');
    if (tag === 'a' && attributes.has('href') && !isSafeQuestionURL(attributes.get('href')!)) add('tautan', 'Tautan harus memakai URL HTTP(S) absolut yang aman.');

    for (const [name, value] of attributes) {
      if (!isAllowedQuestionAttribute(tag, name, value) && !['style', 'color', 'bgcolor', 'font-size', 'text-align', 'align', 'data-align', 'data-color', 'data-font-size', 'data-highlight', 'width', 'height', 'target', 'rel', 'class', 'data-media-type'].includes(name)) {
        add('atribut HTML', `Atribut ${name} tidak dipertahankan oleh sanitizer soal.`);
      }
      const validation = validateQuestionAttributeValue(tag, name, value);
      if (validation) add(tag === 'img' && name === 'src' ? 'gambar' : tag === 'a' && name === 'href' ? 'tautan' : 'atribut HTML', validation);
    }
  }
  return issues;
}

/**
 * Finds content that QuestionHTML removes. This is intentionally an allowlist
 * of serialized HTML tags/attributes, not a renderer and not a sanitizer.
 * The backend remains the security boundary; this exists to stop known loss
 * before an admin mutation is sent.
 */
export function inspectQuestionContent(html: string): QuestionContentIssue[] {
  if (!html.trim()) return [];
  if (hasMalformedQuestionWrapperHTML(html)) {
    return [{ feature: 'Math/Callout markup', detail: 'Math/Callout memiliki tag pembuka/penutup yang tidak seimbang; ubah kembali lewat Edra sebelum menyimpan.' }];
  }
  if (typeof DOMParser === 'undefined') return inspectQuestionContentWithoutDOM(html);

  const document = new DOMParser().parseFromString(html, 'text/html');
  const issues: QuestionContentIssue[] = [];
  const add = (feature: string, detail: string) => addQuestionIssue(issues, { feature, detail });

  for (const element of Array.from(document.querySelectorAll('*'))) {
    const tag = element.tagName.toLowerCase();
    if (['html', 'head', 'body', 'meta', 'title'].includes(tag)) continue;
    const unsupported = QUESTION_UNSUPPORTED_TAGS[tag];
    if (unsupported) addQuestionIssue(issues, unsupported);

    const initialDataType = element.getAttribute('data-type')?.toLowerCase();
    if (initialDataType === 'tasklist' || initialDataType === 'taskitem') {
      add('task list/checkbox', 'Task list dan checkbox tidak dipertahankan oleh sanitizer soal.');
    }
    if (initialDataType === 'mermaid') add('Mermaid', 'Diagram Mermaid tidak dipertahankan oleh sanitizer soal.');
    if (tag === 'input' && element.getAttribute('type')?.toLowerCase() === 'checkbox') {
      add('task list/checkbox', 'Task list dan checkbox tidak dipertahankan oleh sanitizer soal.');
    }

    const attributes = new Map(Array.from(element.attributes, (attribute) => [attribute.name.toLowerCase(), attribute.value]));
    const dataType = attributes.get('data-type')?.toLowerCase();
    if ((tag === 'span' && dataType === 'inline-math' || tag === 'div' && dataType === 'block-math')
      && !isSafeQuestionMath(tag, attributes, element.childNodes.length > 0)) {
      add('Math/LaTeX', 'Math tidak valid atau memiliki isi/atribut yang akan dihapus; gunakan node Math Edra tanpa teks di dalamnya.');
    }
    if (tag === 'div' && attributes.get('class') === 'callout'
      && [...attributes.keys()].some((name) => !['class', 'emoji'].includes(name))) {
      add('Callout', 'Atribut Callout tambahan tidak dipertahankan oleh sanitizer soal.');
    }
    if (tag === 'img' && !attributes.has('src')) add('gambar', 'Gambar harus mempunyai URL hasil upload admin.');
    if (tag === 'a' && attributes.has('href') && !isSafeQuestionURL(attributes.get('href')!)) add('tautan', 'Tautan harus memakai URL HTTP(S) absolut yang aman.');

    for (const attribute of Array.from(element.attributes)) {
      const name = attribute.name.toLowerCase();
      const value = attribute.value;
      if (name === 'style' || ['color', 'bgcolor', 'font-size', 'text-align', 'align', 'data-align', 'data-color', 'data-font-size', 'data-highlight'].includes(name)) {
        add('style/warna/perataan', 'Style, warna, ukuran font, dan perataan tidak dipertahankan oleh sanitizer soal.');
      }
      if (tag === 'img' && ['width', 'height', 'align'].includes(name)) {
        add('ukuran/perataan gambar', 'Ukuran atau perataan gambar tidak dipertahankan; gunakan gambar upload tanpa resize/alignment.');
      }
      if (['target', 'rel'].includes(name)) {
        add('atribut link', 'Atribut target/rel link tidak dipertahankan; gunakan link HTTP(S) biasa.');
      }
      if (name === 'class' && !(tag === 'div' && value === 'callout')) {
        add('class HTML', 'Class HTML tidak dipertahankan oleh sanitizer soal.');
      }
      if (name === 'class' && tag === 'div' && value === 'callout' && [...attributes.keys()].some((key) => !['class', 'emoji'].includes(key))) {
        add('Callout', 'Atribut Callout tambahan tidak dipertahankan oleh sanitizer soal.');
      }
      if (name === 'data-media-type' && ['video', 'audio', 'iframe'].includes(value.toLowerCase())) {
        add('media embed', 'Placeholder video/audio/iframe tidak didukung untuk konten soal.');
      }
      if (!isAllowedQuestionAttribute(tag, name, value)) {
        const known = ['style', 'color', 'bgcolor', 'font-size', 'text-align', 'align', 'data-align', 'data-color', 'data-font-size', 'data-highlight', 'width', 'height', 'target', 'rel', 'class', 'data-media-type'];
        if (!known.includes(name)) {
          add('atribut HTML', `Atribut ${name} tidak dipertahankan oleh sanitizer soal.`);
        }
      }
      const validation = validateQuestionAttributeValue(tag, name, value);
      if (validation) add(tag === 'img' && name === 'src' ? 'gambar' : tag === 'a' && name === 'href' ? 'tautan' : 'atribut HTML', validation);
    }

    if (!QUESTION_SAFE_TAGS.has(tag) && tag !== 'span' && tag !== 'div') {
      add('elemen HTML', `Elemen <${tag}> tidak dipertahankan oleh sanitizer soal.`);
    }
    if (tag === 'span' && dataType !== 'inline-math') {
      add('elemen HTML', 'Span selain inline Math tidak dipertahankan oleh sanitizer soal.');
    }
    if (tag === 'div' && dataType !== 'block-math' && element.getAttribute('class') !== 'callout') {
      add('elemen HTML', 'Div selain Math block atau Callout tidak dipertahankan oleh sanitizer soal.');
    }
  }
  const duplicateMarkerAttribute = /<(?:span|div)\b([^>]*)>/gi;
  let markerMatch: RegExpExecArray | null;
  while ((markerMatch = duplicateMarkerAttribute.exec(html))) {
    const counts = new Map<string, number>();
    const names = /([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?/g;
    let nameMatch: RegExpExecArray | null;
    while ((nameMatch = names.exec(markerMatch[1]))) {
      const name = nameMatch[1].toLowerCase();
      counts.set(name, (counts.get(name) ?? 0) + 1);
    }
    if ([...counts.values()].some((count) => count > 1)) {
      add('atribut Math/Callout duplikat', 'Atribut Math/Callout duplikat tidak dipertahankan oleh sanitizer soal.');
      break;
    }
  }
  return issues;
}

export function questionContentValidationMessage(fields: QuestionContentField[]): string {
  const details = fields.flatMap((field) => inspectQuestionContent(field.html).map((issue) => `${field.label}: ${issue.feature}: ${issue.detail}`));
  if (!details.length) return '';
  return `Tidak dapat menyimpan konten soal. ${details.join(' ')} Hapus atau ubah konten tersebut sebelum menyimpan; tidak ada permintaan API yang dikirim.`;
}

export type QuestionContentIssueMap = Record<string, QuestionContentIssue[]>;

function sameQuestionContentIssues(left: QuestionContentIssue[], right: QuestionContentIssue[]): boolean {
  return left.length === right.length
    && left.every((issue, index) => issue.feature === right[index]?.feature && issue.detail === right[index]?.detail);
}

/** Keeps the same record reference when a field's issues did not change, avoiding reactive update loops. */
export function mergeQuestionContentIssues(
  current: QuestionContentIssueMap,
  field: string,
  issues: QuestionContentIssue[]
): QuestionContentIssueMap {
  if (Object.prototype.hasOwnProperty.call(current, field) && sameQuestionContentIssues(current[field], issues)) {
    return current;
  }
  return { ...current, [field]: issues.map((issue) => ({ ...issue })) };
}

/** Live editor warning derived from the issue map; empty when every field is safe. */
export function questionRichContentIssuesMessage(issuesByField: QuestionContentIssueMap): string {
  const details = Object.entries(issuesByField).flatMap(([name, values]) => values.map((issue) => `${name}: ${issue.detail}`));
  if (!details.length) return '';
  return `Konten ${details.join(' ')} Hapus atau ubah konten tersebut sebelum menyimpan.`;
}

/** Calls the mutation callback only when every submitted field is loss-free. */
export function submitQuestionContentIfSafe(fields: QuestionContentField[], submit: () => void): boolean {
  if (questionContentValidationMessage(fields)) return false;
  submit();
  return true;
}

/** DOM plumbing only, not a renderer or a replacement for server sanitization. */
export function questionMediaHtml(html: string, apiOrigin?: string, addLinkSecurityAttributes = true): string {
  if (typeof DOMParser === 'undefined') return html;
  const document = new DOMParser().parseFromString(html, 'text/html');
  // Arbitrary embeds are outside the question API's safe content contract.
  document.querySelectorAll('script,iframe,object,embed,style,link,base,form').forEach((node) => node.remove());
  document.querySelectorAll('*').forEach((node) => {
    for (const attribute of [...node.attributes]) {
      if (/^on/i.test(attribute.name) || attribute.name === 'srcdoc') node.removeAttribute(attribute.name);
    }
  });
  for (const link of document.querySelectorAll('a[href]')) {
    try {
      const url = new URL(link.getAttribute('href') ?? '');
      if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) throw new Error('unsafe');
      link.setAttribute('href', url.href);
      if (addLinkSecurityAttributes) {
        link.setAttribute('target', '_blank');
        link.setAttribute('rel', 'noopener noreferrer nofollow');
      } else {
        link.removeAttribute('target');
        link.removeAttribute('rel');
      }
    } catch { link.removeAttribute('href'); }
  }
  for (const image of document.querySelectorAll('img[src]')) {
    try { resolveQuestionImageUrl(image.getAttribute('src') ?? '', apiOrigin ?? 'https://question.invalid'); }
    catch { image.remove(); }
  }
  return document.body.innerHTML;
}

/** Detect essential Edra nodes lost by an older running API; never bypass its policy. */
export function losesQuestionRichContent(sent: string, received: string): boolean {
  if (typeof DOMParser === 'undefined') return false;
  const parser = new DOMParser();
  const before = parser.parseFromString(sent, 'text/html');
  const after = parser.parseFromString(received, 'text/html');
  const hasMissingRichNode = ['[data-type="inline-math"]', '[data-type="block-math"]', 'div.callout', 'table', 'img', 'ul', 'ol', 'blockquote', 'pre', 'a', 'video', 'audio', 'iframe', '[data-type="mermaid"]'].some(
    (selector) => before.querySelectorAll(selector).length > after.querySelectorAll(selector).length
  );
  if (hasMissingRichNode) return true;

  const signature = (root: Document): string => {
    const visit = (node: Node): unknown => {
      if (node.nodeType === Node.TEXT_NODE) return ['text', node.nodeValue ?? ''];
      if (!(node instanceof Element)) return null;
      const tag = node.tagName.toLowerCase();
      const normalizedTag = tag === 'b' ? 'strong' : tag === 'i' ? 'em' : ['s', 'del'].includes(tag) ? 'strike' : tag;
      const attrs = Array.from(node.attributes, (attribute) => [attribute.name.toLowerCase(), attribute.value] as const)
        .sort(([left], [right]) => left.localeCompare(right));
      return [normalizedTag, attrs, Array.from(node.childNodes, visit).filter((child) => child !== null)];
    };
    return JSON.stringify(Array.from(root.body.childNodes, visit).filter((child) => child !== null));
  };
  return signature(before) !== signature(after);
}

export const QUESTION_IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/webp'];
export const MAX_QUESTION_IMAGE_BYTES = 5 * 1024 * 1024;

export function validateQuestionImage(file: Pick<File, 'type' | 'size'>): void {
  if (!QUESTION_IMAGE_TYPES.includes(file.type)) throw new Error('Unggah gambar JPEG, PNG, atau WebP.');
  if (file.size <= 0 || file.size > MAX_QUESTION_IMAGE_BYTES) throw new Error('Ukuran gambar harus 1 byte sampai 5 MiB.');
}
