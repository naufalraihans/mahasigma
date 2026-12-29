import { MAX_QUESTION_MARKDOWN_BYTES } from '#lib/question/markdown-import.ts';
import { QUESTION_PACKAGE_LIMITS } from '#lib/question/zip-package.ts';

export type FileInputSelection = {
  files: ArrayLike<File> | null;
  value: string;
};

/** Capture selected file(s), then clear input.value so choosing the same path again fires change. */
export function takeSelectedFile(input: FileInputSelection): File | null {
  const file = input.files?.[0] ?? null;
  input.value = '';
  return file;
}

export function takeSelectedFiles(input: FileInputSelection): File[] {
  const files = input.files ? Array.from(input.files) : [];
  input.value = '';
  return files;
}

export function markdownSourceFileError(file: Pick<File, 'name' | 'size'>): string {
  if (!/\.(?:md|markdown)$/i.test(file.name)) {
    return 'Pilih file .md atau .markdown. PDF tidak diproses di aplikasi ini.';
  }
  if (file.size > MAX_QUESTION_MARKDOWN_BYTES) {
    return `Ukuran Markdown maksimal ${MAX_QUESTION_MARKDOWN_BYTES.toLocaleString('id-ID')} byte.`;
  }
  return '';
}

/** Check ZIP extension and archive-size limit before reading the file into memory. */
export function zipPackageFileError(file: Pick<File, 'name' | 'size'>): string {
  if (!/\.zip$/i.test(file.name)) return 'Pilih paket dengan ekstensi .zip.';
  const limit = QUESTION_PACKAGE_LIMITS.maxArchiveBytes;
  if (file.size > limit) {
    const limitMiB = limit / (1024 * 1024);
    return `Ukuran arsip ZIP melebihi batas maksimum (${limitMiB} MiB); file ini ${file.size.toLocaleString('id-ID')} byte.`;
  }
  return '';
}

export type MarkdownSourceAssetReset = {
  clearSelectedAssets: boolean;
  clearUploadedUrls: boolean;
  notice: string;
};

/**
 * Selecting a new Markdown source invalidates assets selected for the previous
 * source (especially ZIP-extracted files that could auto-map by basename).
 */
export function markdownSourceAssetReset(input: {
  selectedAssetCount: number;
  uploadedUrlCount: number;
}): MarkdownSourceAssetReset {
  const clearSelectedAssets = input.selectedAssetCount > 0;
  const clearUploadedUrls = input.uploadedUrlCount > 0;
  let notice = '';
  if (clearUploadedUrls && clearSelectedAssets) {
    notice = 'File Markdown baru dipilih; pilihan aset gambar dari sumber sebelumnya dihapus dan URL unggahan gambar sebelumnya tidak dipakai lagi. File yang sudah terunggah tetap tersimpan di server (tidak ada penghapusan otomatis).';
  } else if (clearUploadedUrls) {
    notice = 'File Markdown berubah; URL unggahan gambar sebelumnya tidak dipakai lagi. File yang sudah terunggah tetap tersimpan di server (tidak ada penghapusan otomatis).';
  } else if (clearSelectedAssets) {
    notice = 'File Markdown baru dipilih; pilihan aset gambar sebelumnya dihapus. Pilih ulang gambar yang dirujuk Markdown ini sebelum impor.';
  }
  return { clearSelectedAssets, clearUploadedUrls, notice };
}

export function questionImportErrorDetail(error: unknown, fallback: string): string {
  if (error instanceof Error) {
    const message = error.message.trim();
    if (message) return message;
  }
  return fallback;
}

export function questionParseFailureMessage(error: unknown): string {
  return `Markdown gagal diparse: ${questionImportErrorDetail(error, 'kesalahan tidak diketahui.')}`;
}
