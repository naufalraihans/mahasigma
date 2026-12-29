import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { questionEditorOptionPayload } from '#lib/admin/question-editor-helpers.ts';

describe('question editor option payload', () => {
  test('maps existing options with id/key/unknown fields to exactly four backend fields in order', () => {
    const options = [
      {
        id: 501,
        key: 'existing-501',
        label: ' A ',
        content: '<p>Pilihan A</p>',
        is_correct: true,
        order_index: 7,
        extra: 'drop-me'
      },
      {
        id: 502,
        key: 'existing-502',
        label: 'B',
        content: '<p>Pilihan B</p>',
        is_correct: false,
        order_index: 2,
        unknown: { nested: true }
      }
    ];
    const payload = questionEditorOptionPayload(options);
    expect(payload).toEqual([
      { label: 'A', content: '<p>Pilihan A</p>', is_correct: true, order_index: 0 },
      { label: 'B', content: '<p>Pilihan B</p>', is_correct: false, order_index: 1 }
    ]);
    expect(payload.map((option) => Object.keys(option).sort())).toEqual([
      ['content', 'is_correct', 'label', 'order_index'],
      ['content', 'is_correct', 'label', 'order_index']
    ]);
    expect(JSON.stringify(payload)).not.toContain('"id"');
    expect(JSON.stringify(payload)).not.toContain('"key"');
    expect(JSON.stringify(payload)).not.toContain('"extra"');
    expect(JSON.stringify(payload)).not.toContain('"unknown"');
  });

  test('create path with new options (key only) stays valid and preserves order', () => {
    const options = [
      { key: 'new-a', label: 'A', content: '<p>A</p>', is_correct: false, order_index: 0 },
      { key: 'new-b', label: 'B', content: '<p>B</p>', is_correct: true, order_index: 0 },
      { key: 'new-c', label: ' C ', content: '<p>C</p>', is_correct: false, order_index: 0 }
    ];
    expect(questionEditorOptionPayload(options)).toEqual([
      { label: 'A', content: '<p>A</p>', is_correct: false, order_index: 0 },
      { label: 'B', content: '<p>B</p>', is_correct: true, order_index: 1 },
      { label: 'C', content: '<p>C</p>', is_correct: false, order_index: 2 }
    ]);
  });
});

describe('question editor component payload contract', () => {
  const component = readFileSync('src/lib/admin/components/QuestionEditor.svelte', 'utf8');

  test('uses the explicit option helper for prepareInput and never spreads options', () => {
    expect(component).toContain("import { questionEditorOptionPayload } from '#lib/admin/question-editor-helpers.ts';");
    expect(component).toContain('? questionEditorOptionPayload(draft.options)');
    expect(component).not.toContain('...option');
    expect(component).not.toContain('...draft');
  });

  test('payload built by prepareInput only contains allowed question fields', () => {
    const start = component.indexOf('function prepareInput()');
    const end = component.indexOf('function contentFields()', start);
    expect(start).toBeGreaterThan(-1);
    expect(end).toBeGreaterThan(start);
    const prepareInput = component.slice(start, end);
    for (const field of ['subtest,', 'type: draft.type,', 'status: draft.status,', 'stem: draft.stem,', 'explanation:', 'short_answer:', 'options:']) {
      expect(prepareInput).toContain(field);
    }
    expect(prepareInput).not.toContain('tryout_id');
    expect(prepareInput).not.toContain('order_index');
    expect(prepareInput).not.toMatch(/\bid\b/);
  });

  test('newDraft keeps id/key UI state explicitly without leaking unknown API fields', () => {
    const start = component.indexOf('function newDraft(');
    const end = component.indexOf('$effect(', start);
    expect(start).toBeGreaterThan(-1);
    expect(end).toBeGreaterThan(start);
    const newDraft = component.slice(start, end);
    expect(newDraft).toContain('id: option.id,');
    expect(newDraft).toContain('key: `existing-${option.id}`,');
    expect(newDraft).toContain('label: option.label,');
    expect(newDraft).toContain('content: option.content,');
    expect(newDraft).toContain('is_correct: option.is_correct,');
    expect(newDraft).toContain('order_index: option.order_index');
    expect(newDraft).not.toContain('...option');
  });
});
