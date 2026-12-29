import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import {
  markdownImportQuestionInput,
  markdownQuestionContentToHtml,
  parseQuestionMarkdown,
  planQuestionMarkdownAssets,
  questionMarkdownAssetBasename,
  questionMarkdownAssetReferences,
  questionMarkdownAssetSelectionErrors,
  questionMarkdownImportReadiness,
  questionMarkdownPreviewWithPendingAssets,
  questionMarkdownSizeError,
  questionMarkdownUploadConfirmed,
  runQuestionMarkdownImport,
  runQuestionMarkdownImportGuarded,
  uploadQuestionMarkdownAssets
} from '#lib/question/markdown-import.ts';
import { inspectQuestionContent, losesQuestionRichContent } from '#lib/question/content.ts';
import { questionCreateInputForTryout } from '#lib/admin/assessments/helpers.ts';
import type { AdminQuestionInput } from '#lib/api/types/admin.ts';

const fixture = readFileSync(join(import.meta.dir, 'fixtures/questions-v1.md'), 'utf8');

describe('canonical Markdown question importer', () => {
  test('parses the v1 fixture without depending on source headings', () => {
    const result = parseQuestionMarkdown(fixture);
    expect(result.readyCount).toBe(4);
    expect(result.reviewCount).toBe(0);
    expect(result.questions.map((question) => question.type)).toEqual([
      'single_choice', 'multi_choice', 'true_false', 'short_text'
    ]);
    expect(result.questions[0].stem).toContain('data-type="inline-math"');
    expect(result.questions[0].stem).toContain('class="callout"');
    expect(result.questions[0].stem).toContain('<table>');
    expect(result.questions.every((question) => question.errors.length === 0)).toBe(true);
  });

  test('requires the versioned canonical envelope and accepts arbitrary content headings only inside it', () => {
    const source = fixture.replace('### Stem', '### Stem\n# Heading from an arbitrary source\n').replace('Contoh format Edra', 'Sumber apa pun');
    const result = parseQuestionMarkdown(source);
    expect(result.readyCount).toBe(4);
    expect(result.questions[0].stem).toContain('Heading from an arbitrary source');
    expect(parseQuestionMarkdown('## Question: arbitrary\n### Stem\nTeks').diagnostics.length).toBeGreaterThan(0);
  });

  test('keeps malformed, missing-key, duplicate-label, and unknown-section records out of the API path', () => {
    const source = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: broken\nsubtest: A\ntype: single_choice\n\n### Stem\nTeks aman\n\n### Options\n- [ ] A. Satu\n- [ ] A. Duplikat\n\n### Mystery\nTeks lain`;
    const result = parseQuestionMarkdown(source);
    expect(result.readyCount).toBe(0);
    expect(result.questions[0].errors.map((error) => error.message).join(' ')).toMatch(/duplikat|kunci|tidak dikenal/i);
    let requests = 0;
    return runQuestionMarkdownImport(result.questions, async () => {
      requests += 1;
      throw new Error('must not be called');
    }, losesQuestionRichContent).then(() => expect(requests).toBe(0));
  });

  test('duplicate question keys block every record and still have distinct preview identities', async () => {
    const duplicate = fixture.slice(fixture.indexOf('## Question: binary'), fixture.indexOf('## Question: short')).replace('binary', 'math-choice');
    const result = parseQuestionMarkdown(`${fixture}\n${duplicate}`);
    const questions = result.questions.filter((question) => question.key === 'math-choice');
    expect(questions).toHaveLength(2);
    expect(new Set(questions.map((question) => question.sourceIndex)).size).toBe(2);
    expect(questions.every((question) => !question.ready && question.errors.some((error) => error.message.includes('semua record')))).toBe(true);
    let requests = 0;
    await runQuestionMarkdownImport(questions, async () => { requests += 1; throw new Error('must not be called'); }, losesQuestionRichContent);
    expect(requests).toBe(0);
  });

  test('never guesses a missing answer key', () => {
    const result = parseQuestionMarkdown(fixture.replace('- [x] A. **4**', '- [ ] A. **4**'));
    expect(result.questions[0].ready).toBe(false);
    expect(result.questions[0].status).toBe('draft');
    expect(result.questions[0].incomplete.join(' ')).toContain('Kunci jawaban belum ditandai');
    expect(result.questions[0].options.some((option) => option.is_correct)).toBe(false);
  });

  test('imports answer-incomplete and explicitly draft questions only as drafts', async () => {
    const source = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: pending\nsubtest: PU\ntype: true_false\n\n### Stem\nPernyataan tanpa kunci.`;
    const question = parseQuestionMarkdown(source).questions[0];
    expect(question.status).toBe('draft');
    expect(question.importable).toBe(true);
    expect(markdownImportQuestionInput(question)).toMatchObject({ status: 'draft', short_answer: null, options: [] });
    const sent: AdminQuestionInput[] = [];
    const outcome = await runQuestionMarkdownImport([question], async (input) => {
      sent.push(input);
      return { id: 123, ...input, stem: input.stem, options: input.options ?? [] };
    }, () => false);
    expect(sent[0]?.status).toBe('draft');
    expect(outcome.created).toEqual([{ key: 'pending', id: 123, status: 'draft', richContentLost: false }]);

    const invalidReady = parseQuestionMarkdown(source.replace('type: true_false', 'type: true_false\nstatus: ready')).questions[0];
    expect(invalidReady.importable).toBe(false);
    expect(invalidReady.errors.map((error) => error.message).join(' ')).toContain('Status ready memerlukan');
  });

  test('preserves indented multiline option continuations', () => {
    const source = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: multiline\nsubtest: PU\ntype: single_choice\n\n### Stem\nPilih.\n\n### Options\n- [x] A. Baris pertama\n  lanjutan opsi A\n- [ ] B. Opsi kedua`;
    const question = parseQuestionMarkdown(source).questions[0];
    expect(question.ready).toBe(true);
    expect(question.options[0].content).toContain('Baris pertama');
    expect(question.options[0].content).toContain('lanjutan opsi A');
  });

  test('rejects unsupported content before any API call', async () => {
    const result = parseQuestionMarkdown(`---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: unsafe\nsubtest: A\ntype: single_choice\n\n### Stem\n![](https://example.test/image.png)\n\n### Options\n- [x] A. Satu\n- [ ] B. Dua`);
    expect(result.questions[0].ready).toBe(false);
    let requests = 0;
    await runQuestionMarkdownImport(result.questions, async () => {
      requests += 1;
      throw new Error('must not be called');
    }, losesQuestionRichContent);
    expect(requests).toBe(0);
    expect(inspectQuestionContent('<p><div data-type="mermaid">graph TD</div></p>').length).toBeGreaterThan(0);
  });

  test('maps only the existing Edra question API shape', () => {
    const question = parseQuestionMarkdown(fixture).questions[0];
    expect(markdownImportQuestionInput(question)).toEqual({
      subtest: 'Penalaran Kuantitatif',
      type: 'single_choice',
      status: 'ready',
      stem: question.stem,
      explanation: question.explanation,
      short_answer: null,
      options: [
        { label: 'A', content: '<p><strong>4</strong></p>', is_correct: true, order_index: 0 },
        { label: 'B', content: '<p>8</p>', is_correct: false, order_index: 1 },
        { label: 'C', content: '<p>16</p>', is_correct: false, order_index: 2 }
      ]
    });
    expect(markdownImportQuestionInput(question)).not.toHaveProperty('difficulty');
  });

  test('rejects removed difficulty metadata instead of sending it', async () => {
    const source = fixture.replace('type: single_choice', 'type: single_choice\ndifficulty: medium');
    const result = parseQuestionMarkdown(source);
    const question = result.questions[0];
    expect(question.importable).toBe(false);
    expect(question.ready).toBe(false);
    expect(question.errors.map((error) => error.message).join(' ')).toContain('Metadata question “difficulty” tidak dikenal');
    expect(markdownImportQuestionInput(question)).not.toHaveProperty('difficulty');
    let requests = 0;
    await runQuestionMarkdownImport([question], async () => {
      requests += 1;
      throw new Error('must not be called');
    }, losesQuestionRichContent);
    expect(requests).toBe(0);
  });

  test('uses Go-compatible UTF-8 byte limit for short text answers', () => {
    const sourceFor = (answer: string) => `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: short-unicode\nsubtest: Bahasa\ntype: short_text\n\n### Stem\nKetik jawaban.\n\n### Answer\n${answer}`;
    const answer50emoji = parseQuestionMarkdown(sourceFor('😀'.repeat(50))).questions[0];
    const answer51emoji = parseQuestionMarkdown(sourceFor('😀'.repeat(51))).questions[0];
    expect(answer50emoji.ready).toBe(true);
    expect(answer51emoji.ready).toBe(false);
    expect(answer51emoji.errors.map((error) => error.message).join(' ')).toContain('200 byte UTF-8');
  });

  test('warns on duplicate questions in a file', () => {
    const duplicate = fixture
      .slice(fixture.indexOf('## Question: binary'), fixture.indexOf('## Question: short'))
      .replace('binary', 'binary-copy');
    const result = parseQuestionMarkdown(`${fixture}\n${duplicate}`);
    expect(result.questions.at(-1)?.warnings.join(' ')).toContain('Konten duplikat');
  });

  test('rechecks Edra sanitizer rules immediately before create', async () => {
    const result = parseQuestionMarkdown(fixture);
    result.questions[0].stem = '<p><video src="https://media.example.test/a.mp4"></video></p>';
    let requests = 0;
    await runQuestionMarkdownImport([result.questions[0]], async () => {
      requests += 1;
      throw new Error('must not be called');
    }, losesQuestionRichContent);
    expect(requests).toBe(0);
    expect(result.questions[0].ready).toBe(false);
  });

  test('does not retry and reports partial/unknown POST outcomes', async () => {
    const questions = parseQuestionMarkdown(fixture).questions;
    let requests = 0;
    const result = await runQuestionMarkdownImport(questions, async (input) => {
      requests += 1;
      if (requests === 1) return { id: 90, ...input, stem: input.stem, options: input.options ?? [] };
      throw new Error('network timeout');
    }, () => false);
    expect(requests).toBe(2);
    expect(result.created.map((item) => item.id)).toEqual([90]);
    expect(result.unknown.map((item) => item.key)).toEqual(['multi']);
    expect(result.notAttempted).toEqual(['binary', 'short']);
  });

  test('importer create payload wraps tryout_id only at the API boundary', async () => {
    const question = parseQuestionMarkdown(fixture).questions[0];
    const metadataInput = markdownImportQuestionInput(question);
    expect(metadataInput).not.toHaveProperty('tryout_id');
    expect(metadataInput).not.toHaveProperty('order_index');
    expect(Object.keys(metadataInput).sort()).toEqual([
      'explanation', 'options', 'short_answer', 'status', 'stem', 'subtest', 'type'
    ]);
    const sent: AdminQuestionInput[] = [];
    const outcome = await runQuestionMarkdownImport([question], async (input) => {
      const payload = questionCreateInputForTryout(7, input);
      expect(payload.tryout_id).toBe(7);
      expect(payload).not.toHaveProperty('order_index');
      expect(payload.subtest).toBe('Penalaran Kuantitatif');
      sent.push(input);
      return { id: 201, ...payload, options: payload.options ?? [] };
    }, () => false);
    expect(sent).toHaveLength(1);
    expect(sent[0]).not.toHaveProperty('tryout_id');
    expect(outcome.created).toEqual([{ key: 'math-choice', id: 201, status: 'ready', richContentLost: false }]);

    const draftSource = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: draft-only\nsubtest: PU\ntype: true_false\nstatus: draft\n\n### Stem\nMasih draft.`;
    const draft = parseQuestionMarkdown(draftSource).questions[0];
    const draftInput = questionCreateInputForTryout(9, markdownImportQuestionInput(draft));
    expect(draftInput).toMatchObject({ tryout_id: 9, status: 'draft', short_answer: null, options: [] });
    expect(draftInput).not.toHaveProperty('order_index');
  });

  test('records a known API rejection and continues with later questions', async () => {
    const questions = parseQuestionMarkdown(fixture).questions.slice(0, 2);
    let requests = 0;
    const result = await runQuestionMarkdownImport(questions, async (input) => {
      requests += 1;
      if (requests === 1) throw Object.assign(new Error('field ditolak'), { status: 422 });
      return { id: 91, ...input, stem: input.stem, options: input.options ?? [] };
    }, () => false);
    expect(requests).toBe(2);
    expect(result.rejected.map((item) => item.key)).toEqual(['math-choice']);
    expect(result.created.map((item) => item.key)).toEqual(['multi']);
    expect(result.unknown).toEqual([]);
  });

  test('rejects raw HTML and malformed math instead of silently storing plain text', () => {
    expect(() => markdownQuestionContentToHtml('<script>alert(1)</script>')).toThrow();
    expect(() => markdownQuestionContentToHtml('Rumus $x')).toThrow();
    const blockMath = markdownQuestionContentToHtml('$$\n\\frac{1}{2}\n$$');
    expect(blockMath).toContain('data-type="block-math"');
    expect(inspectQuestionContent(blockMath)).toEqual([]);
    expect(() => markdownQuestionContentToHtml('```mermaid\ngraph TD\n```')).toThrow('Mermaid');
  });

  test('keeps fenced structural headings and literal dollars inside code opaque', () => {
    const source = fixture.replace('**Hitung** nilai $x^2$ berikut.', [
      'Contoh literal:',
      '```text',
      '## Question: fake',
      '### Options',
      '$HOME',
      '$',
      '```',
      '',
      'Rumus tetap $x^2$.'
    ].join('\n'));
    const result = parseQuestionMarkdown(source);
    expect(result.questions).toHaveLength(4);
    expect(result.readyCount).toBe(4);
    expect(result.questions[0].stem).toContain('<pre><code>## Question: fake');
    expect(result.questions[0].stem).toContain('$HOME');
    expect(result.questions[0].stem).toContain('data-type="inline-math"');
    expect(() => markdownQuestionContentToHtml('Teks literal $PATH')).toThrow('di luar code fence');
    expect(markdownQuestionContentToHtml('```text\n$PATH\n```')).toContain('$PATH');
  });

  test('supports mapped assets/ image refs and keeps unresolved, traversal, and external refs out of the API path', async () => {
    const imageSource = (ref: string) => `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: image-question\nsubtest: Penalaran\ntype: true_false\n\n### Stem\nPerhatikan gambar berikut.\n\n![Grafik](${ref})\n\n### Answer\ntrue`;
    const mapped = parseQuestionMarkdown(imageSource('assets/figure-p0024-q0084-0001.png'), {
      imageUrls: { 'assets/figure-p0024-q0084-0001.png': '/uploads/figure-1.png' }
    });
    expect(mapped.readyCount).toBe(1);
    expect(mapped.questions[0].errors).toEqual([]);
    expect(mapped.questions[0].stem).toContain('<img src="/uploads/figure-1.png" alt="Grafik">');
    expect(inspectQuestionContent(mapped.questions[0].stem)).toEqual([]);
    expect(inspectQuestionContent('<p><img src="/uploads/figure-1.png" alt="Grafik"></p>')).toEqual([]);

    const unresolved = parseQuestionMarkdown(imageSource('assets/figure-p0024-q0084-0001.png'));
    expect(unresolved.readyCount).toBe(0);
    expect(unresolved.questions[0].errors.map((error) => error.message).join(' ')).toContain('belum dipetakan');

    for (const ref of ['assets/../secret.png', 'https://example.test/a.png', '//example.test/a.png', 'data:image/png;base64,AA', '/uploads/already.png']) {
      const source = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: unsafe-image\nsubtest: A\ntype: true_false\n\n### Stem\n![X](${ref})\n\n### Answer\ntrue`;
      const result = parseQuestionMarkdown(source, { imageUrls: { [ref]: '/uploads/ok.png' } });
      expect(result.readyCount).toBe(0);
      expect(result.questions[0].errors.map((error) => error.message).join(' ')).toContain('tidak didukung');
      let requests = 0;
      await runQuestionMarkdownImport(result.questions, async () => {
        requests += 1;
        throw new Error('must not be called');
      }, losesQuestionRichContent);
      expect(requests).toBe(0);
    }

    expect(() => markdownQuestionContentToHtml('![X](assets/a.png)', { 'assets/a.png': 'https://evil.test/a.png' })).toThrow('tidak aman');
    expect(() => markdownQuestionContentToHtml('![X](assets/a.png)', { 'assets/a.png': '/uploads/../a.png' })).toThrow('tidak aman');
    expect(() => markdownQuestionContentToHtml('<img src="/uploads/a.png" alt="x">')).toThrow('HTML mentah');
  });

  test('normalizes selected asset basenames, schedules only referenced files, and rejects duplicates or traversal', () => {
    const file = (name: string, webkitRelativePath?: string, type = 'image/png', size = 100) =>
      ({ name, webkitRelativePath, type, size }) as File;
    expect(questionMarkdownAssetBasename('C:\\review\\assets\\figure-a.png')).toBe('figure-a.png');
    expect(questionMarkdownAssetBasename('../assets/figure-a.png')).toBe('');

    const source = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: img\nsubtest: A\ntype: true_false\n\n### Stem\n![Grafik](assets/figure-a.png)\n\n### Answer\ntrue`;
    const refs = questionMarkdownAssetReferences(source);
    expect(refs).toEqual(['assets/figure-a.png']);
    const plan = planQuestionMarkdownAssets(refs, [
      file('figure-a.png', 'staging/assets/figure-a.png'),
      file('page-0024.png', 'staging/assets/page-0024.png')
    ]);
    expect(plan.items).toHaveLength(1);
    expect(plan.items[0].status).toBe('ready');
    expect(plan.unreferencedFiles.map((item) => item.name)).toEqual(['page-0024.png']);
    expect(plan.missingRefs).toEqual([]);
    expect(plan.allReferencedReady).toBe(true);

    const duplicate = planQuestionMarkdownAssets(refs, [
      file('figure-a.png', 'one/assets/figure-a.png'),
      file('figure-a.png', 'two/assets/figure-a.png')
    ]);
    expect(duplicate.items[0].status).toBe('ambiguous');
    expect(duplicate.hasBlockingSelectionError).toBe(true);

    const traversal = planQuestionMarkdownAssets(['assets/../secret.png'], [file('secret.png')]);
    expect(traversal.items[0].status).toBe('invalid');
    const invalidFile = planQuestionMarkdownAssets(refs, [file('figure-a.png', undefined, 'image/gif', 100)]);
    expect(invalidFile.items[0].status).toBe('invalid');
    expect(invalidFile.hasBlockingSelectionError).toBe(true);
  });

  test('uploads only referenced assets sequentially and blocks questions when their image upload fails', async () => {
    const source = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: ready-plain\nsubtest: A\ntype: true_false\n\n### Stem\nTanpa gambar.\n\n### Answer\ntrue\n\n## Question: image-fail\nsubtest: A\ntype: true_false\n\n### Stem\n![A](assets/figure-a.png)\n\n### Answer\ntrue\n\n## Question: image-ok\nsubtest: A\ntype: true_false\n\n### Stem\n![B](assets/figure-b.png)\n\n### Answer\nfalse\n\n## Question: draft-plain\nsubtest: A\ntype: short_text\n\n### Stem\nTanpa jawaban masih draft.`;
    const refs = questionMarkdownAssetReferences(source);
    expect(refs).toEqual(['assets/figure-a.png', 'assets/figure-b.png']);
    const files = [
      { name: 'figure-a.png', type: 'image/png', size: 100 },
      { name: 'figure-b.png', type: 'image/png', size: 100 },
      { name: 'page-0001.png', type: 'image/png', size: 100 }
    ];
    const plan = planQuestionMarkdownAssets(refs, files);
    expect(plan.allReferencedReady).toBe(true);
    expect(plan.unreferencedFiles.map((item) => item.name)).toEqual(['page-0001.png']);

    const uploadOrder: string[] = [];
    const uploadResult = await uploadQuestionMarkdownAssets(
      plan.items.map((item) => ({ ref: item.ref, file: item.file! })),
      async (file) => {
        uploadOrder.push(file.name);
        if (file.name === 'figure-a.png') throw new Error('upload A gagal');
        return { url: '/uploads/figure-b.png' };
      }
    );
    expect(uploadOrder).toEqual(['figure-a.png', 'figure-b.png']);
    expect(uploadResult.urls).toEqual({ 'assets/figure-b.png': '/uploads/figure-b.png' });
    expect(uploadResult.errors).toEqual({ 'assets/figure-a.png': 'upload A gagal' });

    const partiallyResolved = parseQuestionMarkdown(source, { imageUrls: uploadResult.urls });
    const blocked = partiallyResolved.questions.find((question) => question.key === 'image-fail')!;
    expect(blocked.importable).toBe(false);
    expect(blocked.errors.map((error) => error.message).join(' ')).toContain('belum dipetakan');
    expect(partiallyResolved.questions.filter((question) => question.importable).map((question) => question.key))
      .toEqual(['ready-plain', 'image-ok', 'draft-plain']);

    const sent: string[] = [];
    const outcome = await runQuestionMarkdownImport(partiallyResolved.questions, async (input) => {
      sent.push(input.stem);
      return { id: sent.length, ...input, stem: input.stem, options: input.options ?? [] };
    }, () => false);
    expect(sent).toHaveLength(3);
    expect(outcome.created.map((item) => item.key)).toEqual(['ready-plain', 'image-ok', 'draft-plain']);
    expect(sent.some((stem) => stem.includes('assets/figure-a.png'))).toBe(false);
    expect(sent.find((stem) => stem.includes('<img src="/uploads/figure-b.png" alt="B">'))).toBeTruthy();

    const invalidUpload = planQuestionMarkdownAssets(refs, [
      { name: 'figure-a.png', type: 'image/gif', size: 100 },
      { name: 'figure-b.png', type: 'image/png', size: 6 * 1024 * 1024 }
    ]);
    let uploadCalls = 0;
    const rejectedValidation = await uploadQuestionMarkdownAssets(
      invalidUpload.items.map((item) => ({ ref: item.ref, file: item.file! })),
      async () => { uploadCalls += 1; return { url: '/uploads/never.png' }; }
    );
    expect(uploadCalls).toBe(0);
    expect(Object.keys(rejectedValidation.errors).sort()).toEqual(['assets/figure-a.png', 'assets/figure-b.png']);

    let unsafeUploadCalls = 0;
    const unsafe = await uploadQuestionMarkdownAssets(
      [{ ref: 'assets/figure-a.png', file: { type: 'image/png', size: 100 } }],
      async () => { unsafeUploadCalls += 1; return { url: 'https://evil.test/a.png' }; }
    );
    expect(unsafeUploadCalls).toBe(1);
    expect(unsafe.urls).toEqual({});
    expect(unsafe.errors['assets/figure-a.png']).toContain('tidak aman');
  });

  test('previews selected-but-pending images as placeholders without weakening the real parse gate', () => {
    const source = `---
format: mahasigma-questions
version: 1
---

## Question: draft-img
subtest: Penalaran Umum
type: true_false
status: draft

### Stem
Perhatikan grafik berikut.

![Grafik](assets/figure-a.png)

### Explanation
Pembahasan dengan ![Grafik](assets/figure-a.png).`;
    const real = parseQuestionMarkdown(source);
    expect(real.draftCount).toBe(0);
    expect(real.reviewCount).toBe(1);
    expect(real.questions[0].errors.map((error) => error.message).join(' ')).toContain('belum dipetakan');

    const pending = questionMarkdownPreviewWithPendingAssets(source, {}, ['assets/figure-a.png']);
    expect(pending.draftCount).toBe(1);
    expect(pending.reviewCount).toBe(0);
    expect(pending.questions[0].importable).toBe(true);
    expect(pending.questions[0].errors).toEqual([]);
    expect(pending.questions[0].stem).toContain('Perhatikan grafik berikut.');
    expect(pending.questions[0].stem).toContain('assets/figure-a.png');
    expect(pending.questions[0].stem).toContain('menunggu diunggah saat impor');
    expect(pending.questions[0].stem).not.toContain('<img');
    expect(pending.questions[0].explanation).not.toContain('<img');

    const mixed = questionMarkdownPreviewWithPendingAssets(
      source,
      { 'assets/figure-a.png': '/uploads/figure-a.png' },
      ['assets/figure-a.png']
    );
    expect(mixed.questions[0].stem).toContain('<img src="/uploads/figure-a.png" alt="Grafik">');
    expect(mixed.questions[0].stem).not.toContain('pending-');

    const invalidPending = questionMarkdownPreviewWithPendingAssets(source, {}, ['assets/../figure-a.png']);
    expect(invalidPending.reviewCount).toBe(1);
    expect(invalidPending.questions[0].errors.map((error) => error.message).join(' ')).toContain('belum dipetakan');
  });

  test('does not schedule or allow import when no importable question references pending assets', () => {
    const file = (name: string, webkitRelativePath?: string) => ({ name, webkitRelativePath, type: 'image/png', size: 100 }) as File;
    const reviewOnly = `---
format: mahasigma-questions
version: 1
---

## Question: review
subtest: A
type: REVIEW_REQUIRED

### Stem
![Grafik](assets/figure-a.png)`;
    const plainQuestion = `## Question: plain
subtest: A
type: true_false

### Stem
Tanpa gambar.

### Answer
true`;
    const imageQuestion = `---
format: mahasigma-questions
version: 1
---

## Question: image-ready
subtest: A
type: true_false

### Stem
![Grafik](assets/figure-a.png)

### Answer
true`;
    const refs = questionMarkdownAssetReferences(reviewOnly);
    expect(refs).toEqual(['assets/figure-a.png']);
    const plan = planQuestionMarkdownAssets(refs, [file('figure-a.png', 'staging/assets/figure-a.png')]);
    expect(plan.allReferencedReady).toBe(true);
    const pendingRefs = plan.items.filter((item) => item.status === 'ready').map((item) => item.ref);

    const reviewReadiness = questionMarkdownImportReadiness({ source: reviewOnly, pendingRefs });
    expect(reviewReadiness.canImport).toBe(false);
    expect(reviewReadiness.importableCount).toBe(0);
    expect(reviewReadiness.pendingUploadRefs).toEqual([]);
    expect(reviewReadiness.blockedReason).toContain('tidak diunggah');

    const mixed = reviewOnly.replace('## Question: review', `${plainQuestion}\n\n## Question: review`);
    const mixedReadiness = questionMarkdownImportReadiness({ source: mixed, pendingRefs });
    expect(mixedReadiness.canImport).toBe(true);
    expect(mixedReadiness.importableCount).toBe(1);
    expect(mixedReadiness.pendingUploadRefs).toEqual([]);

    const imageReadiness = questionMarkdownImportReadiness({ source: imageQuestion, pendingRefs: ['assets/figure-a.png'] });
    expect(imageReadiness.canImport).toBe(true);
    expect(imageReadiness.importableCount).toBe(1);
    expect(imageReadiness.pendingUploadRefs).toEqual(['assets/figure-a.png']);

    const uploadedReadiness = questionMarkdownImportReadiness({
      source: imageQuestion,
      imageUrls: { 'assets/figure-a.png': '/uploads/figure-a.png' },
      pendingRefs: []
    });
    expect(uploadedReadiness.importableCount).toBe(1);
    expect(uploadedReadiness.pendingUploadRefs).toEqual([]);

    const handledReadiness = questionMarkdownImportReadiness({
      source: imageQuestion,
      pendingRefs: ['assets/figure-a.png'],
      handledKeys: ['image-ready']
    });
    expect(handledReadiness.canImport).toBe(false);
    expect(handledReadiness.pendingUploadRefs).toEqual([]);
  });

  test('blocks import and upload candidates when selected assets are ambiguous or invalid', () => {
    const file = (name: string, webkitRelativePath?: string, type = 'image/png', size = 100) =>
      ({ name, webkitRelativePath, type, size }) as File;
    const mixed = `---
format: mahasigma-questions
version: 1
---

## Question: plain
subtest: A
type: true_false

### Stem
Tanpa gambar.

### Answer
true

## Question: image-ready
subtest: A
type: true_false

### Stem
![Grafik](assets/figure-a.png)

### Answer
true`;
    const ambiguousPlan = planQuestionMarkdownAssets(['assets/figure-a.png'], [
      file('figure-a.png', 'one/assets/figure-a.png'),
      file('figure-a.png', 'two/assets/figure-a.png')
    ]);
    const ambiguousErrors = questionMarkdownAssetSelectionErrors(ambiguousPlan);
    expect(Object.keys(ambiguousErrors)).toEqual(['assets/figure-a.png']);
    expect(ambiguousErrors['assets/figure-a.png']).toContain('ganda/ambigu');
    const ambiguousReadiness = questionMarkdownImportReadiness({
      source: mixed,
      pendingRefs: [],
      blockingAssetErrors: ambiguousErrors
    });
    expect(ambiguousReadiness.canImport).toBe(false);
    expect(ambiguousReadiness.pendingUploadRefs).toEqual([]);
    expect(ambiguousReadiness.blockedReason).toContain('tidak valid atau ambigu');

    const invalidPlan = planQuestionMarkdownAssets(['assets/figure-a.png'], [file('figure-a.png', undefined, 'image/gif', 100)]);
    const invalidErrors = questionMarkdownAssetSelectionErrors(invalidPlan);
    expect(Object.keys(invalidErrors)).toEqual(['assets/figure-a.png']);
    expect(invalidErrors['assets/figure-a.png']).toContain('tidak valid');
    const invalidReadiness = questionMarkdownImportReadiness({
      source: mixed,
      pendingRefs: ['assets/figure-a.png'],
      blockingAssetErrors: invalidErrors
    });
    expect(invalidReadiness.canImport).toBe(false);
    expect(invalidReadiness.pendingUploadRefs).toEqual([]);
  });

  test('confirms an uploaded URL only when a created question kept that image without rich content loss', () => {
    const source = `---
format: mahasigma-questions
version: 1
---

## Question: image-ready
subtest: A
type: true_false

### Stem
![Grafik](assets/figure-a.png)

### Answer
true`;
    const url = '/uploads/figure-a.png';
    const questions = parseQuestionMarkdown(source, { imageUrls: { 'assets/figure-a.png': url } }).questions;
    expect(questions[0]?.importable).toBe(true);
    expect(questionMarkdownUploadConfirmed(url, questions, {})).toBe(false);
    expect(questionMarkdownUploadConfirmed(url, questions, { 'image-ready': { richContentLost: true } })).toBe(false);
    expect(questionMarkdownUploadConfirmed('/uploads/other.png', questions, { 'image-ready': { richContentLost: false } })).toBe(false);
    expect(questionMarkdownUploadConfirmed(url, questions, { 'image-ready': { richContentLost: false } })).toBe(true);
  });

  test('treats literal image markers inside inline code as code without weakening image validation', () => {
    const html = markdownQuestionContentToHtml('Literal `![contoh](assets/a.png)` dan `![` lalu ![Grafik](assets/a.png)', {
      'assets/a.png': '/uploads/a.png'
    });
    expect(html).toContain('<code>![contoh](assets/a.png)</code>');
    expect(html).toContain('<code>![</code>');
    expect(html).toContain('<img src="/uploads/a.png" alt="Grafik">');
    expect(markdownQuestionContentToHtml('Ganda ``kode ` ![x](assets/a.png)`` aman')).toContain('<code>kode ` ![x](assets/a.png)</code>');
    expect(markdownQuestionContentToHtml('Teks `![X](https://example.test/a.png)` literal')).toContain('<code>![X](https://example.test/a.png)</code>');
    expect(() => markdownQuestionContentToHtml('Teks ![rusak](assets/a.png')).toThrow('tidak valid');
    expect(() => markdownQuestionContentToHtml('Teks ![X](https://example.test/a.png)')).toThrow('tidak didukung');
  });

  test('marks every remaining importable question (ready and draft) not attempted after an unknown POST outcome', async () => {
    const source = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: ready-one\nsubtest: A\ntype: true_false\n\n### Stem\nSatu.\n\n### Answer\ntrue\n\n## Question: draft-one\nsubtest: A\ntype: true_false\n\n### Stem\nDua masih draft.\n\n## Question: ready-two\nsubtest: A\ntype: short_text\n\n### Stem\nTiga.\n\n### Answer\ntiga\n\n## Question: draft-two\nsubtest: A\ntype: short_text\n\n### Stem\nEmpat masih draft.`;
    const questions = parseQuestionMarkdown(source).questions;
    expect(questions.map((question) => [question.key, question.status, question.importable, question.ready])).toEqual([
      ['ready-one', 'ready', true, true],
      ['draft-one', 'draft', true, false],
      ['ready-two', 'ready', true, true],
      ['draft-two', 'draft', true, false]
    ]);
    let requests = 0;
    const outcome = await runQuestionMarkdownImport(questions, async (input) => {
      requests += 1;
      if (requests === 1) return { id: 50, ...input, stem: input.stem, options: input.options ?? [] };
      throw new Error('network timeout');
    }, () => false);
    expect(requests).toBe(2);
    expect(outcome.created.map((item) => item.key)).toEqual(['ready-one']);
    expect(outcome.unknown.map((item) => item.key)).toEqual(['draft-one']);
    expect(outcome.notAttempted).toEqual(['ready-two', 'draft-two']);
  });

  test('rejects Answer section on choice questions instead of ignoring its contents', () => {
    const source = fixture.replace('### Explanation\nRumusnya adalah $x^2 = 4$.', '### Answer\nA\n\n### Explanation\nRumusnya adalah $x^2 = 4$.');
    const question = parseQuestionMarkdown(source).questions[0];
    expect(question.ready).toBe(false);
    expect(question.errors.map((error) => error.message).join(' ')).toContain('kunci hanya dengan [x]');
  });

  test('also guards an identical source after an unknown POST status', async () => {
    const questions = parseQuestionMarkdown(fixture).questions.slice(0, 1);
    const attempted = new Set<string>();
    let requests = 0;
    const timeout = await runQuestionMarkdownImportGuarded(fixture, attempted, questions, async () => {
      requests += 1;
      throw Object.assign(new Error('timeout'), { status: 0 });
    }, () => false);
    expect(timeout.outcome.unknown).toHaveLength(1);
    const repeat = await runQuestionMarkdownImportGuarded(fixture, attempted, questions, async () => {
      requests += 1;
      throw new Error('must not be called');
    }, () => false);
    expect(repeat.blocked).toBe(true);
    expect(requests).toBe(1);
  });

  test('blocks oversized sources and exact same-source re-import before calling API', async () => {
    const valid = parseQuestionMarkdown(fixture).questions.slice(0, 1);
    const attempted = new Set<string>();
    let requests = 0;
    const create = async (input: AdminQuestionInput) => {
      requests += 1;
      return { id: 101, ...input, stem: input.stem, options: input.options ?? [] };
    };
    const successful = await runQuestionMarkdownImportGuarded(fixture, attempted, valid, create, () => false);
    expect(successful.blocked).toBe(false);
    expect(requests).toBe(1);
    const repeated = await runQuestionMarkdownImportGuarded(fixture, attempted, valid, create, () => false);
    expect(repeated.blocked).toBe(true);
    expect(requests).toBe(1);

    const oversized = `${fixture}\n${'x'.repeat(1_000_001)}`;
    expect(questionMarkdownSizeError(oversized)).toContain('maksimum');
    const denied = await runQuestionMarkdownImportGuarded(oversized, attempted, valid, create, () => false);
    expect(denied.blocked).toBe(true);
    expect(requests).toBe(1);
  });
});

describe('validasi subtes terkonfigurasi pada importer', () => {
  const allFixtureSubtests = ['Penalaran Kuantitatif', 'Literasi', 'Pengetahuan Umum', 'Bahasa'];

  test('tanpa allowedSubtests perilaku parser lama tidak berubah', () => {
    const parsed = parseQuestionMarkdown(fixture);
    expect(parsed.questions).toHaveLength(4);
    expect(parsed.questions.every((question) => question.importable && question.errors.length === 0)).toBe(true);
  });

  test('semua subtes fixture cocok dengan daftar terkonfigurasi (trim, case-sensitive)', () => {
    const parsed = parseQuestionMarkdown(fixture, { allowedSubtests: allFixtureSubtests });
    expect(parsed.questions.every((question) => question.importable)).toBe(true);
    expect(parsed.readyCount).toBe(parsed.questions.length);
    expect(parsed.diagnostics).toEqual([]);

    const trimmed = parseQuestionMarkdown(fixture, { allowedSubtests: ['  Penalaran Kuantitatif  '] });
    expect(trimmed.questions[0]?.importable).toBe(true);
    expect(trimmed.questions[1]?.importable).toBe(false);
    expect(trimmed.questions[1]?.errors.map((error) => error.message).join(' ')).toContain('Literasi');
    expect(trimmed.questions[1]?.errors.map((error) => error.message).join(' ')).toContain('tidak terdaftar');
  });

  test('nama subtes case-sensitive dan daftar kosong memblokir semua record', () => {
    const wrongCase = parseQuestionMarkdown(fixture, { allowedSubtests: ['penalaran kuantitatif'] });
    expect(wrongCase.questions.every((question) => !question.importable)).toBe(true);
    expect(wrongCase.questions[0]?.errors.map((error) => error.message).join(' ')).toContain('tersedia: penalaran kuantitatif');

    const noSubtests = parseQuestionMarkdown(fixture, { allowedSubtests: [] });
    expect(noSubtests.questions.every((question) => !question.importable)).toBe(true);
    expect(noSubtests.questions[0]?.errors.map((error) => error.message).join(' ')).toContain('belum ada subtes terkonfigurasi');
  });

  test('readiness memblokir impor dan tidak menjadwalkan upload gambar untuk subtes tidak terdaftar', () => {
    const imageQuestion = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: image-unknown\nsubtest: Subtes Lama\ntype: true_false\n\n### Stem\n![Grafik](assets/figure-a.png)\n\n### Answer\ntrue`;
    const readiness = questionMarkdownImportReadiness({
      source: imageQuestion,
      pendingRefs: ['assets/figure-a.png'],
      allowedSubtests: ['PU', 'Literasi']
    });
    expect(readiness.canImport).toBe(false);
    expect(readiness.importableCount).toBe(0);
    expect(readiness.pendingUploadRefs).toEqual([]);
    expect(readiness.blockedReason).toContain('subtes terdaftar');

    const allowed = questionMarkdownImportReadiness({
      source: imageQuestion,
      pendingRefs: ['assets/figure-a.png'],
      allowedSubtests: ['Subtes Lama']
    });
    expect(allowed.canImport).toBe(true);
    expect(allowed.pendingUploadRefs).toEqual(['assets/figure-a.png']);
  });

  test('readiness hanya menghitung soal dengan subtes valid dan preview pending mempertahankan error subtes', () => {
    const mixed = fixture.replace('## Question: short\nsubtest: Bahasa', '## Question: short\nsubtest: Subtes Lama');
    const readiness = questionMarkdownImportReadiness({
      source: mixed,
      pendingRefs: [],
      allowedSubtests: allFixtureSubtests
    });
    expect(readiness.canImport).toBe(true);
    expect(readiness.importableCount).toBe(3);

    const imageMixed = `---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: image-unknown\nsubtest: Subtes Lama\ntype: true_false\n\n### Stem\n![Grafik](assets/figure-a.png)\n\n### Answer\ntrue`;
    const preview = questionMarkdownPreviewWithPendingAssets(
      imageMixed,
      {},
      ['assets/figure-a.png'],
      ['PU']
    );
    expect(preview.questions[0]?.importable).toBe(false);
    expect(preview.questions[0]?.errors.map((error) => error.message).join(' ')).toContain('Subtes Lama');
    expect(preview.questions[0]?.errors.map((error) => error.message).join(' ')).toContain('tidak terdaftar');
  });

  test('import terjaga tidak memanggil API untuk record dengan subtes tidak terdaftar', async () => {
    const parsed = parseQuestionMarkdown(fixture, { allowedSubtests: allFixtureSubtests });
    const attempted = new Set<string>();
    let requests = 0;
    const outcome = await runQuestionMarkdownImportGuarded(
      fixture,
      attempted,
      parsed.questions,
      async (input) => {
        requests += 1;
        return { id: requests, ...input, stem: input.stem, options: input.options ?? [] };
      },
      () => false
    );
    expect(outcome.blocked).toBe(false);
    expect(requests).toBe(4);
    // Record dengan subtes tidak valid tidak importable sehingga dilewati runQuestionMarkdownImport.
    const blockedSource = fixture.replace('## Question: short\nsubtest: Bahasa', '## Question: short\nsubtest: Subtes Lama');
    const blockedParsed = parseQuestionMarkdown(blockedSource, { allowedSubtests: allFixtureSubtests });
    const skipped: string[] = [];
    let blockedRequests = 0;
    const blockedOutcome = await runQuestionMarkdownImport(
      blockedParsed.questions,
      async (input) => {
        blockedRequests += 1;
        skipped.push(input.subtest);
        return { id: 100 + blockedRequests, ...input, stem: input.stem, options: input.options ?? [] };
      },
      () => false
    );
    expect(blockedRequests).toBe(3);
    expect(skipped).not.toContain('Subtes Lama');
    expect(blockedOutcome.created.map((item) => item.key)).toEqual(['math-choice', 'multi', 'binary']);
    expect(blockedOutcome.rejected).toEqual([]);
  });
});
