import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import {
  markdownImportQuestionInput,
  parseQuestionMarkdown,
  planQuestionMarkdownAssets,
  questionMarkdownAssetReferences
} from '#lib/question/markdown-import.ts';

const templateDir = join(import.meta.dir, '..', 'static', 'templates');
const templateName = 'template-soal.md';
const imageKey = 'contoh-gambar';
const imageRef = 'assets/gambar-1.png';
const imageUrls = { [imageRef]: '/uploads/gambar-1.png' };
const allowedSubtests = ['Penalaran Umum'];

function readTemplate(name: string): { bytes: Uint8Array; source: string } {
  const bytes = new Uint8Array(readFileSync(join(templateDir, name)));
  const source = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  return { bytes, source };
}

describe('template Markdown statis', () => {
  test('template soal adalah UTF-8 canonical v1 tanpa difficulty dan memuat semua tipe', () => {
    const { bytes, source } = readTemplate(templateName);
    expect(bytes[0]).toBe(0x2d);
    expect(bytes[1]).toBe(0x2d);
    expect(bytes[2]).toBe(0x2d);
    expect(source.startsWith('---\n')).toBe(true);
    expect(source).toContain('format: mahasigma-questions');
    expect(source).toContain('version: 1');
    expect(source).not.toContain('difficulty');

    const parsed = parseQuestionMarkdown(source);
    expect(parsed.diagnostics).toEqual([]);
    expect(parsed.questions.length).toBe(5);

    const keys = parsed.questions.map((question) => question.key);
    expect(new Set(keys).size).toBe(keys.length);

    const types = new Set(parsed.questions.map((question) => question.type));
    expect(types).toEqual(new Set(['single_choice', 'multi_choice', 'true_false', 'short_text']));

    const subtests = new Set(parsed.questions.map((question) => question.subtest));
    expect([...subtests]).toEqual(allowedSubtests);
  });

  test('semua contoh dapat diimpor dan ready dengan peta gambar serta allowedSubtests yang sesuai', () => {
    const { source } = readTemplate(templateName);
    const parsed = parseQuestionMarkdown(source, { imageUrls, allowedSubtests });

    expect(parsed.diagnostics).toEqual([]);
    expect(parsed.questions.length).toBeGreaterThanOrEqual(5);
    expect(parsed.questions.every((question) => question.errors.length === 0 && question.importable && question.ready)).toBe(true);
    expect(parsed.readyCount).toBe(parsed.questions.length);
    expect(parsed.draftCount).toBe(0);
    expect(parsed.reviewCount).toBe(0);

    const usedSubtests = new Set(parsed.questions.map((question) => question.subtest));
    expect([...usedSubtests].every((name) => allowedSubtests.includes(name))).toBe(true);

    const mismatched = parseQuestionMarkdown(source, { imageUrls, allowedSubtests: ['Lain'] });
    expect(mismatched.questions.length).toBeGreaterThanOrEqual(5);
    expect(mismatched.questions.every((question) => !question.importable && !question.ready)).toBe(true);
    expect(mismatched.readyCount).toBe(0);
    expect(mismatched.reviewCount).toBe(mismatched.questions.length);
    const mismatchMessage = mismatched.questions[0].errors.map((error) => error.message).join(' ');
    expect(mismatchMessage).toContain('tidak terdaftar pada konfigurasi subtes tryout');
    expect(mismatchMessage).toContain('Penalaran Umum');

    const withoutSubtests = parseQuestionMarkdown(source, { imageUrls, allowedSubtests: [] });
    expect(withoutSubtests.questions.every((question) => !question.importable)).toBe(true);
  });

  test('soal bergambar diblokir tanpa peta gambar dan cocok dengan aset figure/ dari ZIP', () => {
    const { source } = readTemplate(templateName);

    const withoutMap = parseQuestionMarkdown(source);
    expect(withoutMap.diagnostics).toEqual([]);
    expect(withoutMap.questions.length).toBe(5);

    const imageQuestion = withoutMap.questions.find((question) => question.key === imageKey);
    expect(imageQuestion).toBeDefined();
    expect(imageQuestion!.importable).toBe(false);
    expect(imageQuestion!.ready).toBe(false);
    expect(imageQuestion!.errors.map((error) => error.message).join(' ')).toContain('belum dipetakan');
    expect(withoutMap.reviewCount).toBe(1);
    expect(withoutMap.readyCount).toBe(withoutMap.questions.length - 1);
    expect(withoutMap.questions.filter((question) => question.key !== imageKey).every((question) => question.importable && question.ready)).toBe(true);

    const refs = questionMarkdownAssetReferences(source);
    expect(refs).toEqual([imageRef]);

    // File hasil ekstrak ZIP dari figure/gambar-1.png bernama basename gambar-1.png.
    const plan = planQuestionMarkdownAssets(refs, [
      { name: 'gambar-1.png', type: 'image/png', size: 1024 }
    ]);
    expect(plan.allReferencedReady).toBe(true);
    expect(plan.items[0]).toMatchObject({ ref: imageRef, status: 'ready' });
    expect(plan.unreferencedFiles).toEqual([]);

    const mapped = parseQuestionMarkdown(source, { imageUrls, allowedSubtests });
    const mappedImage = mapped.questions.find((question) => question.key === imageKey);
    expect(mappedImage).toBeDefined();
    expect(mappedImage!.errors).toEqual([]);
    expect(mappedImage!.importable).toBe(true);
    expect(mappedImage!.ready).toBe(true);
    expect(mappedImage!.stem).toContain('<img src="/uploads/gambar-1.png" alt="Grafik contoh">');
  });

  test('opsi, jawaban, dan pembahasan setiap contoh valid', () => {
    const { source } = readTemplate(templateName);
    const parsed = parseQuestionMarkdown(source, { imageUrls, allowedSubtests });

    const single = parsed.questions.find((question) => question.key === 'contoh-pilihan-tunggal');
    expect(single).toBeDefined();
    expect(single!.type).toBe('single_choice');
    expect(single!.options.length).toBeGreaterThanOrEqual(2);
    expect(single!.options.filter((option) => option.is_correct)).toHaveLength(1);
    expect(new Set(single!.options.map((option) => option.label)).size).toBe(single!.options.length);
    expect(single!.options.every((option) => option.content.trim().length > 0)).toBe(true);
    expect(single!.explanation).toContain('4');
    const singleInput = markdownImportQuestionInput(single!);
    expect(singleInput).not.toHaveProperty('tryout_id');
    expect(singleInput.options?.filter((option) => option.is_correct)).toHaveLength(1);
    expect(singleInput.short_answer).toBeNull();

    const image = parsed.questions.find((question) => question.key === imageKey);
    expect(image).toBeDefined();
    expect(image!.type).toBe('single_choice');
    expect(image!.options.filter((option) => option.is_correct)).toHaveLength(1);
    expect(image!.explanation).toContain('y = 2x');

    const multi = parsed.questions.find((question) => question.key === 'contoh-pilihan-jamak');
    expect(multi).toBeDefined();
    expect(multi!.type).toBe('multi_choice');
    expect(multi!.options.length).toBeGreaterThanOrEqual(2);
    expect(multi!.options.filter((option) => option.is_correct)).toHaveLength(2);
    expect(new Set(multi!.options.map((option) => option.label)).size).toBe(multi!.options.length);
    expect(multi!.options.every((option) => option.content.trim().length > 0)).toBe(true);
    expect(multi!.explanation.trim().length).toBeGreaterThan(0);
    const multiInput = markdownImportQuestionInput(multi!);
    expect(multiInput.options?.filter((option) => option.is_correct)).toHaveLength(2);

    const trueFalse = parsed.questions.find((question) => question.key === 'contoh-benar-salah');
    expect(trueFalse).toBeDefined();
    expect(trueFalse!.type).toBe('true_false');
    expect(trueFalse!.short_answer).toBe('true');
    expect(trueFalse!.explanation.trim().length).toBeGreaterThan(0);
    const trueFalseInput = markdownImportQuestionInput(trueFalse!);
    expect(trueFalseInput.short_answer).toBe('true');
    expect(trueFalseInput.options).toEqual([]);

    const shortText = parsed.questions.find((question) => question.key === 'contoh-jawaban-singkat');
    expect(shortText).toBeDefined();
    expect(shortText!.type).toBe('short_text');
    expect(shortText!.short_answer).toBe('Jakarta');
    expect(shortText!.explanation.trim().length).toBeGreaterThan(0);
    const shortTextInput = markdownImportQuestionInput(shortText!);
    expect(shortTextInput.short_answer).toBe('Jakarta');
    expect(shortTextInput.options).toEqual([]);

    expect(parsed.questions.every((question) => question.explanation.trim().length > 0)).toBe(true);
  });
});
