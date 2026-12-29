import { describe, expect, test } from 'bun:test';
import {
  markdownSourceAssetReset,
  markdownSourceFileError,
  questionImportErrorDetail,
  questionParseFailureMessage,
  takeSelectedFile,
  takeSelectedFiles,
  zipPackageFileError
} from '#lib/admin/question-import-ui.ts';
import { MAX_QUESTION_MARKDOWN_BYTES } from '#lib/question/markdown-import.ts';
import { QUESTION_PACKAGE_LIMITS } from '#lib/question/zip-package.ts';

function fakeInput(files: ArrayLike<File> | null, value = 'C:\\fakepath\\pilihan-lama.md') {
  return { files, value };
}

describe('question importer file selection helpers', () => {
  test('captures selected files then clears input value on every path', () => {
    const first = new File(['isi'], 'questions.md', { type: 'text/markdown' });
    const input = fakeInput([first]);
    expect(takeSelectedFile(input)).toBe(first);
    expect(input.value).toBe('');

    const empty = fakeInput([], 'C:\\fakepath\\questions.md');
    expect(takeSelectedFile(empty)).toBeNull();
    expect(empty.value).toBe('');

    const noFiles = fakeInput(null, 'C:\\fakepath\\questions.md');
    expect(takeSelectedFile(noFiles)).toBeNull();
    expect(noFiles.value).toBe('');

    const second = new File(['gambar'], 'figure-a.png', { type: 'image/png' });
    const third = new File(['gambar'], 'figure-b.png', { type: 'image/png' });
    const multi = fakeInput([second, third], 'C:\\fakepath\\figure-a.png');
    expect(takeSelectedFiles(multi)).toEqual([second, third]);
    expect(multi.value).toBe('');
    const multiEmpty = fakeInput(null, 'C:\\fakepath\\figure-a.png');
    expect(takeSelectedFiles(multiEmpty)).toEqual([]);
    expect(multiEmpty.value).toBe('');
  });

  test('validates Markdown source extension and byte size with clear messages', () => {
    expect(markdownSourceFileError({ name: 'questions.pdf', size: 10 })).toContain('Pilih file .md');
    expect(markdownSourceFileError({ name: 'QUESTIONS.MD', size: 10 })).toBe('');
    expect(markdownSourceFileError({ name: 'questions.markdown', size: MAX_QUESTION_MARKDOWN_BYTES })).toBe('');
    expect(markdownSourceFileError({ name: 'questions.md', size: MAX_QUESTION_MARKDOWN_BYTES + 1 })).toContain('maksimal');
  });

  test('rejects oversized ZIP before reading and accepts the exact archive-size limit', () => {
    expect(zipPackageFileError({ name: 'paket.rar', size: 10 })).toContain('ekstensi .zip');
    expect(zipPackageFileError({ name: 'PAKET.ZIP', size: QUESTION_PACKAGE_LIMITS.maxArchiveBytes })).toBe('');
    const oversized = zipPackageFileError({ name: 'paket.zip', size: QUESTION_PACKAGE_LIMITS.maxArchiveBytes + 1 });
    expect(oversized).toContain('melebihi batas maksimum');
    expect(oversized).toContain('32 MiB');
  });

  test('selecting a new Markdown source clears stale ZIP/previous assets and upload URLs with notice', () => {
    expect(markdownSourceAssetReset({ selectedAssetCount: 0, uploadedUrlCount: 0 })).toEqual({
      clearSelectedAssets: false,
      clearUploadedUrls: false,
      notice: ''
    });

    const staleZipAssets = markdownSourceAssetReset({ selectedAssetCount: 2, uploadedUrlCount: 0 });
    expect(staleZipAssets.clearSelectedAssets).toBe(true);
    expect(staleZipAssets.clearUploadedUrls).toBe(false);
    expect(staleZipAssets.notice).toContain('pilihan aset gambar sebelumnya dihapus');
    expect(staleZipAssets.notice).toContain('Pilih ulang');

    const both = markdownSourceAssetReset({ selectedAssetCount: 2, uploadedUrlCount: 1 });
    expect(both.clearSelectedAssets).toBe(true);
    expect(both.clearUploadedUrls).toBe(true);
    expect(both.notice).toContain('pilihan aset gambar dari sumber sebelumnya dihapus');
    expect(both.notice).toContain('URL unggahan gambar sebelumnya tidak dipakai lagi');

    const uploadsOnly = markdownSourceAssetReset({ selectedAssetCount: 0, uploadedUrlCount: 1 });
    expect(uploadsOnly.clearSelectedAssets).toBe(false);
    expect(uploadsOnly.clearUploadedUrls).toBe(true);
    expect(uploadsOnly.notice).toContain('URL unggahan gambar sebelumnya tidak dipakai lagi');
  });

  test('attributes parse failures separately from UTF-8 decode failures', () => {
    expect(questionParseFailureMessage(new Error('parser internal rusak'))).toBe('Markdown gagal diparse: parser internal rusak');
    expect(questionParseFailureMessage(new Error('   '))).toBe('Markdown gagal diparse: kesalahan tidak diketahui.');
    expect(questionParseFailureMessage('bukan error')).toBe('Markdown gagal diparse: kesalahan tidak diketahui.');
    expect(questionImportErrorDetail(new Error('detail'), 'fallback')).toBe('detail');
    expect(questionImportErrorDetail(null, 'fallback')).toBe('fallback');
  });
});
