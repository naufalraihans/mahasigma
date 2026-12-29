import { describe, expect, test } from 'bun:test';
import {
  MAX_QUESTION_IMAGE_BYTES,
  inspectQuestionContent,
  mergeQuestionContentIssues,
  questionContentValidationMessage,
  questionRichContentIssuesMessage,
  resolveQuestionImageUrl,
  submitQuestionContentIfSafe,
  validateQuestionImage
} from '#lib/question/content.ts';

describe('question media API glue', () => {
  test('resolves local upload URLs against the API origin, not the FE origin', () => {
    expect(resolveQuestionImageUrl('/uploads/diagram-2.webp', 'https://api.example.test')).toBe(
      'https://api.example.test/uploads/diagram-2.webp'
    );
    expect(resolveQuestionImageUrl('https://cdn.example.test/image.png', 'https://api.example.test')).toBe(
      'https://cdn.example.test/image.png'
    );
  });

  test('rejects unsafe image URL forms without making a request', () => {
    for (const value of ['javascript:alert(1)', '//tracker.example.test/image.png', '/uploads/../private.png', 'data:image/png;base64,AA']) {
      expect(() => resolveQuestionImageUrl(value, 'https://api.example.test')).toThrow();
    }
    expect(() => resolveQuestionImageUrl('http://remote.example.test/image.png', 'https://api.example.test')).toThrow();
    expect(() => resolveQuestionImageUrl('https://user:password@cdn.example.test/image.png', 'https://api.example.test')).toThrow();
  });

  test('matches the real image-upload endpoint contract and rejects other media', () => {
    const valid = { type: 'image/webp', size: MAX_QUESTION_IMAGE_BYTES } as File;
    expect(() => validateQuestionImage(valid)).not.toThrow();
    for (const file of [
      { type: 'image/gif', size: 100 },
      { type: 'video/mp4', size: 100 },
      { type: 'image/png', size: 0 },
      { type: 'image/jpeg', size: MAX_QUESTION_IMAGE_BYTES + 1 }
    ]) expect(() => validateQuestionImage(file as File)).toThrow();
  });

  test('accepts the exact question-safe Edra HTML feature set', () => {
    const html = '<h2>Judul</h2><p><strong>tebal</strong> <em>miring</em> <s>coret</s> <code>x</code> <a href="https://example.test">link</a></p><ul><li>daftar</li></ul><blockquote><p>kutip</p></blockquote><hr><pre><code>x &lt; 2</code></pre><table><tbody><tr><th scope="col" colspan="1" rowspan="1">A</th><td>B</td></tr></tbody></table><span data-type="inline-math" data-latex="x^2"></span><div data-type="block-math" data-latex="\\frac{1}{2}"></div><div class="callout" emoji="💡"><p>Catatan</p></div><img src="/uploads/diagram.webp" alt="Diagram" title="Diagram">';
    expect(inspectQuestionContent(html)).toEqual([]);
  });

  test('names every known sanitizer loss and produces a no-request save error', () => {
    const html = '<p><u>garis</u><span style="color:red">warna</span><sub>x</sub><sup>2</sup></p><ul data-type="taskList"><li data-type="taskItem"><label><input type="checkbox">Task</label></li></ul><p><img src="/uploads/x.png" width="20" align="center"></p><div data-type="mermaid">graph TD</div><video src="x"></video><iframe src="x"></iframe>';
    const issues = inspectQuestionContent(html);
    expect(issues.map((issue) => issue.feature)).toEqual(expect.arrayContaining([
      'underline', 'style/warna/perataan', 'subscript', 'superscript', 'task list/checkbox',
      'ukuran/perataan gambar', 'Mermaid', 'video', 'iframe/embed'
    ]));
    const message = questionContentValidationMessage([
      { label: 'Stem soal', html },
      { label: 'Opsi B', html: '<p><video src="x"></video></p>' },
      { label: 'Pembahasan', html: '<p>aman</p>' }
    ]);
    expect(message).toContain('Stem soal:');
    expect(message).toContain('Opsi B:');
    expect(message).toContain('tidak ada permintaan API yang dikirim');
  });

  test('does not invoke the mutation callback when any one question field is unsafe', () => {
    let apiRequestCount = 0;
    const submitted = submitQuestionContentIfSafe([
      { label: 'Stem soal', html: '<p>Stem aman</p>' },
      { label: 'Isi opsi C', html: '<p><span style="color:red">teks</span></p>' },
      { label: 'Pembahasan', html: '<p>aman</p>' }
    ], () => { apiRequestCount += 1; });
    expect(submitted).toBe(false);
    expect(apiRequestCount).toBe(0);
  });

  test('blocks values or wrappers that QuestionHTML would reject', () => {
    for (const html of [
      '<a href="javascript:alert(1)">link</a>',
      '<img src="data:image/png;base64,AA">',
      '<img src="https://remote.example.test/image.png">',
      '<td colspan="1001">sel</td>',
      '<span data-type="inline-math" data-latex="x">inner text</span>',
      '<div class="callout" emoji="&lt;script&gt;"><p>catatan</p></div>',
      '<p data-edra-unknown="x">teks</p>',
      '<span data-type="inline-math" data-type="wrong" data-latex="x"></span>',
      '<pre><code class="language-python">print(1)</code></pre>'
    ]) expect(inspectQuestionContent(html).length).toBeGreaterThan(0);
    expect(inspectQuestionContent('<span data-type="inline-math" data-latex="x"/>').length).toBeGreaterThan(0);
    expect(inspectQuestionContent('<div class="callout"><p>belum tertutup</p>').length).toBeGreaterThan(0);
  });

  test('keeps issue-map identity stable for repeated identical editor reports', () => {
    // Guards setter idempotence; the Svelte $effect wiring still needs browser E2E when opening the draft editor.
    const draftImage = '<p>Perhatikan grafik.</p><p><img src="/uploads/figure.png" alt="Grafik"></p>';
    const draftIssues = inspectQuestionContent(draftImage);
    expect(draftIssues).toEqual([]);

    const initial = mergeQuestionContentIssues({}, 'Stem soal', draftIssues);
    expect(initial).toEqual({ 'Stem soal': [] });
    expect(mergeQuestionContentIssues(initial, 'Stem soal', [])).toBe(initial);
    expect(mergeQuestionContentIssues(initial, 'Stem soal', inspectQuestionContent(draftImage))).toBe(initial);

    const unsafe = inspectQuestionContent('<p><u>garis</u></p>');
    const reported = mergeQuestionContentIssues(initial, 'Stem soal', unsafe);
    expect(reported).not.toBe(initial);
    expect(reported['Stem soal']).toEqual(unsafe);
    expect(mergeQuestionContentIssues(reported, 'Stem soal', inspectQuestionContent('<p><u>garis</u></p>'))).toBe(reported);

    const withExplanation = mergeQuestionContentIssues(reported, 'Pembahasan', inspectQuestionContent('<p><video src="x"></video></p>'));
    expect(withExplanation).not.toBe(reported);
    expect(withExplanation['Stem soal']).toEqual(unsafe);
    expect(questionRichContentIssuesMessage(withExplanation)).toContain('Stem soal: Underline');
    expect(questionRichContentIssuesMessage(withExplanation)).toContain('Pembahasan: Video');
    expect(questionRichContentIssuesMessage(mergeQuestionContentIssues(withExplanation, 'Stem soal', []))).toContain('Pembahasan: Video');
    expect(questionRichContentIssuesMessage(mergeQuestionContentIssues(mergeQuestionContentIssues(withExplanation, 'Stem soal', []), 'Pembahasan', []))).toBe('');
  });
});
