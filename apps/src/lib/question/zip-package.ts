/**
 * Safe browser-side ZIP reader for question packages.
 *
 * Accepted package layout (after stripping at most one shared top-level folder):
 *   questions.md
 *   figure/<safe>.png|jpg|jpeg|webp
 *   assets/<safe>.png|jpg|jpeg|webp   (alias, same one-level rule)
 *
 * No dependency, no network, no extraction to disk. Central-directory declared
 * sizes are only used for early rejection; every entry is decompressed while
 * counting actual bytes against the limits below.
 */

export const QUESTION_PACKAGE_LIMITS = {
  maxArchiveBytes: 32 * 1024 * 1024,
  maxTotalUncompressedBytes: 64 * 1024 * 1024,
  maxEntries: 500,
  maxImages: 200,
  maxImageBytes: 5 * 1024 * 1024,
  maxMarkdownBytes: 1_000_000
} as const;

export type QuestionPackageLimits = {
  maxArchiveBytes: number;
  maxTotalUncompressedBytes: number;
  maxEntries: number;
  maxImages: number;
  maxImageBytes: number;
  maxMarkdownBytes: number;
};

export type ExtractQuestionZipOptions = {
  /** Override limits only for tests; production callers should omit this. */
  limits?: Partial<QuestionPackageLimits>;
};

export type QuestionZipPackage = {
  markdown: string;
  assets: File[];
};

export class QuestionPackageError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'QuestionPackageError';
  }
}

const EOCD_SIGNATURE = 0x06054b50;
const CENTRAL_SIGNATURE = 0x02014b50;
const LOCAL_SIGNATURE = 0x04034b50;
const ZIP64_EOCD_LOCATOR_SIGNATURE = 0x07064b50;
const ZIP64_EXTRA_ID = 0x0001;
const MAX_NAME_BYTES = 512;
const UTF8_ENCODER = new TextEncoder();
const IMAGE_BASENAME_PATTERN = /^[a-z0-9][a-z0-9._-]*\.(?:png|jpe?g|webp)$/i;
const STRUCTURE_ERROR = 'Struktur paket ZIP tidak didukung. Letakkan questions.md di root dan gambar satu level di folder figure/ atau assets/ (tanpa file lain), atau bungkus seluruh isi dalam satu folder.';

type ZipEntry = {
  name: string;
  isDirectory: boolean;
  flags: number;
  method: number;
  crc: number;
  compressedSize: number;
  uncompressedSize: number;
  localHeaderOffset: number;
};

type PlannedFile = {
  entry: ZipEntry;
  /** Path after optional shared wrapper removal. */
  path: string;
  kind: 'markdown' | 'image';
  basename?: string;
};

function fail(message: string): never {
  throw new QuestionPackageError(message);
}

/** Copy into a plain ArrayBuffer-backed view for strict BufferSource/BlobPart typings. */
function copyBytes(bytes: Uint8Array): Uint8Array<ArrayBuffer> {
  const copy = new Uint8Array(bytes.byteLength);
  copy.set(bytes);
  return copy;
}

function formatBytes(bytes: number): string {
  if (bytes >= 1024 * 1024 && bytes % (1024 * 1024) === 0) return `${bytes / (1024 * 1024)} MiB`;
  if (bytes >= 1024 && bytes % 1024 === 0) return `${bytes / 1024} KiB`;
  return `${bytes.toLocaleString('id-ID')} byte`;
}

function displayName(name: string): string {
  const safe = Array.from(name, (character) => {
    const code = character.codePointAt(0) ?? 0;
    return code < 0x20 || code === 0x7f ? '?' : character;
  }).join('');
  return safe.length > 80 ? `${safe.slice(0, 77)}…` : safe;
}

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let index = 0; index < 256; index += 1) {
    let value = index;
    for (let bit = 0; bit < 8; bit += 1) {
      value = value & 1 ? (0xedb88320 ^ (value >>> 1)) >>> 0 : value >>> 1;
    }
    table[index] = value >>> 0;
  }
  return table;
})();

export function crc32(bytes: Uint8Array): number {
  let crc = 0xffffffff;
  for (let index = 0; index < bytes.length; index += 1) {
    crc = CRC_TABLE[(crc ^ bytes[index]) & 0xff] ^ (crc >>> 8);
  }
  return (crc ^ 0xffffffff) >>> 0;
}

function readU16(view: DataView, offset: number, context: string): number {
  if (offset < 0 || offset + 2 > view.byteLength) fail(`Paket ZIP rusak: ${context} terpotong.`);
  return view.getUint16(offset, true);
}

function readU32(view: DataView, offset: number, context: string): number {
  if (offset < 0 || offset + 4 > view.byteLength) fail(`Paket ZIP rusak: ${context} terpotong.`);
  return view.getUint32(offset, true);
}

function decodeUtf8(bytes: Uint8Array, context: string): string {
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    fail(`${context} bukan UTF-8 yang valid.`);
  }
}

function validateEntryPath(name: string, isDirectory: boolean): void {
  if (!name || UTF8_ENCODER.encode(name).byteLength > MAX_NAME_BYTES) {
    fail(`Nama entri ZIP tidak valid (kosong atau lebih dari ${MAX_NAME_BYTES} byte): “${displayName(name)}”.`);
  }
  // C0/C1 controls plus bidi override characters can spoof displayed names.
  if (/[\u0000-\u001f\u007f-\u009f\u200e\u200f\u202a-\u202e\u2066-\u2069]/u.test(name)) {
    fail(`Nama entri ZIP mengandung karakter kontrol: “${displayName(name)}”.`);
  }
  if (name.includes('\\')) fail(`Nama entri ZIP tidak aman (backslash): “${displayName(name)}”.`);
  if (name.startsWith('/')) fail(`Nama entri ZIP tidak aman (path absolut): “${displayName(name)}”.`);
  if (/^[a-z]:/i.test(name)) fail(`Nama entri ZIP tidak aman (drive letter): “${displayName(name)}”.`);
  const stripped = isDirectory ? name.slice(0, -1) : name;
  if (!stripped) fail('Nama entri ZIP tidak valid.');
  const segments = stripped.split('/');
  for (const segment of segments) {
    if (!segment) fail(`Nama entri ZIP tidak aman (segmen kosong): “${displayName(name)}”.`);
    if (segment === '.' || segment === '..') fail(`Nama entri ZIP tidak aman (path traversal): “${displayName(name)}”.`);
  }
  if (isDirectory && !name.endsWith('/')) fail(`Nama direktori ZIP tidak valid: “${displayName(name)}”.`);
  if (!isDirectory && name.endsWith('/')) fail(`Nama file ZIP tidak valid: “${displayName(name)}”.`);
}

function findEocd(view: DataView, byteLength: number): number {
  if (byteLength < 22) return -1;
  const lowest = Math.max(0, byteLength - 22 - 0xffff);
  for (let offset = byteLength - 22; offset >= lowest; offset -= 1) {
    if (view.getUint32(offset, true) !== EOCD_SIGNATURE) continue;
    const commentLength = view.getUint16(offset + 20, true);
    if (offset + 22 + commentLength === byteLength) return offset;
  }
  return -1;
}

function parseCentralDirectory(bytes: Uint8Array, view: DataView, limits: QuestionPackageLimits): { entries: ZipEntry[]; cdOffset: number } {
  const byteLength = bytes.byteLength;
  if (byteLength > limits.maxArchiveBytes) {
    fail(`Ukuran arsip ZIP melebihi batas maksimum (${formatBytes(limits.maxArchiveBytes)}).`);
  }
  if (byteLength < 22) fail('Paket ZIP tidak valid atau kosong.');
  const eocd = findEocd(view, byteLength);
  if (eocd < 0) fail('Paket ZIP tidak valid: end of central directory tidak ditemukan.');

  const diskNumber = readU16(view, eocd + 4, 'EOCD');
  const cdStartDisk = readU16(view, eocd + 6, 'EOCD');
  const entriesOnDisk = readU16(view, eocd + 8, 'EOCD');
  const totalEntries = readU16(view, eocd + 10, 'EOCD');
  const cdSize = readU32(view, eocd + 12, 'EOCD');
  const cdOffset = readU32(view, eocd + 16, 'EOCD');

  if (diskNumber !== 0 || cdStartDisk !== 0 || entriesOnDisk !== totalEntries) {
    fail('Paket ZIP multi-disk tidak didukung.');
  }
  if (totalEntries === 0xffff || entriesOnDisk === 0xffff || cdSize === 0xffffffff || cdOffset === 0xffffffff) {
    fail('ZIP64 tidak didukung; simpan paket sebagai ZIP standar (bukan ZIP64).');
  }
  if (eocd >= 20 && view.getUint32(eocd - 20, true) === ZIP64_EOCD_LOCATOR_SIGNATURE) {
    fail('ZIP64 tidak didukung; simpan paket sebagai ZIP standar (bukan ZIP64).');
  }
  if (totalEntries > limits.maxEntries) {
    fail(`Paket ZIP memuat ${totalEntries.toLocaleString('id-ID')} entri; maksimum ${limits.maxEntries} entri.`);
  }
  if (cdOffset > eocd || cdOffset + cdSize > eocd) {
    fail('Paket ZIP rusak: direktori pusat berada di luar batas arsip.');
  }

  const entries: ZipEntry[] = [];
  const seenNames = new Set<string>();
  let cursor = cdOffset;
  const cdEnd = cdOffset + cdSize;

  for (let index = 0; index < totalEntries; index += 1) {
    if (cursor + 46 > cdEnd) fail('Paket ZIP rusak: header direktori pusat terpotong.');
    if (view.getUint32(cursor, true) !== CENTRAL_SIGNATURE) {
      fail('Paket ZIP rusak: signature direktori pusat tidak dikenal.');
    }
    const flags = readU16(view, cursor + 8, 'direktori pusat');
    const method = readU16(view, cursor + 10, 'direktori pusat');
    const crc = readU32(view, cursor + 16, 'direktori pusat');
    const compressedSize = readU32(view, cursor + 20, 'direktori pusat');
    const uncompressedSize = readU32(view, cursor + 24, 'direktori pusat');
    const nameLength = readU16(view, cursor + 28, 'direktori pusat');
    const extraLength = readU16(view, cursor + 30, 'direktori pusat');
    const commentLength = readU16(view, cursor + 32, 'direktori pusat');
    const diskStart = readU16(view, cursor + 34, 'direktori pusat');
    const localHeaderOffset = readU32(view, cursor + 42, 'direktori pusat');
    const nameStart = cursor + 46;
    const extraStart = nameStart + nameLength;
    const commentStart = extraStart + extraLength;
    const nextCursor = commentStart + commentLength;
    if (nextCursor > cdEnd) fail('Paket ZIP rusak: entri direktori pusat terpotong.');

    if (diskStart !== 0) fail('Paket ZIP multi-disk tidak didukung.');
    if ((flags & 0x0001) !== 0 || (flags & 0x0040) !== 0) fail('Paket ZIP terenkripsi tidak didukung.');
    if ((flags & 0x0020) !== 0) fail('Fitur ZIP compressed patched data tidak didukung.');
    if (method !== 0 && method !== 8) {
      fail(`Metode kompresi ZIP (${method}) tidak didukung; gunakan stored atau deflate.`);
    }
    if (compressedSize === 0xffffffff || uncompressedSize === 0xffffffff || localHeaderOffset === 0xffffffff) {
      fail('ZIP64 tidak didukung; simpan paket sebagai ZIP standar (bukan ZIP64).');
    }
    if (nameLength === 0 || nameLength > MAX_NAME_BYTES) {
      fail(`Nama entri ZIP tidak valid (kosong atau lebih dari ${MAX_NAME_BYTES} byte).`);
    }

    // Reject ZIP64 extended information extra field even when the 32-bit fields fit.
    let extraCursor = extraStart;
    while (extraCursor < extraStart + extraLength) {
      if (extraCursor + 4 > extraStart + extraLength) fail('Paket ZIP rusak: extra field direktori pusat terpotong.');
      const headerId = view.getUint16(extraCursor, true);
      const dataSize = view.getUint16(extraCursor + 2, true);
      if (extraCursor + 4 + dataSize > extraStart + extraLength) fail('Paket ZIP rusak: extra field direktori pusat terpotong.');
      if (headerId === ZIP64_EXTRA_ID) fail('ZIP64 tidak didukung; simpan paket sebagai ZIP standar (bukan ZIP64).');
      extraCursor += 4 + dataSize;
    }

    const name = decodeUtf8(bytes.subarray(nameStart, extraStart), 'Nama entri ZIP');
    const isDirectory = name.endsWith('/');
    validateEntryPath(name, isDirectory);
    if (isDirectory) {
      if (method !== 0 || compressedSize !== 0 || uncompressedSize !== 0) {
        fail(`Entri direktori ZIP “${displayName(name)}” tidak valid.`);
      }
    }

    const duplicateKey = (isDirectory ? name.replace(/\/+$/u, '') : name).toLowerCase();
    if (seenNames.has(duplicateKey)) fail(`Entri ZIP duplikat: “${displayName(name)}”.`);
    seenNames.add(duplicateKey);

    entries.push({ name, isDirectory, flags, method, crc, compressedSize, uncompressedSize, localHeaderOffset });
    cursor = nextCursor;
  }

  if (cursor !== cdEnd) fail('Paket ZIP rusak: ukuran direktori pusat tidak sesuai.');
  return { entries, cdOffset };
}

function planRootStructure(files: Array<{ entry: ZipEntry; path: string }>): { ok: true; files: PlannedFile[] } | { ok: false; reason: 'missing-markdown' | 'invalid' } {
  const planned: PlannedFile[] = [];
  const markdown: PlannedFile[] = [];
  const basenames = new Map<string, string>();

  for (const file of files) {
    const segments = file.path.split('/');
    if (segments.length === 1) {
      if (segments[0] !== 'questions.md') return { ok: false, reason: 'invalid' };
      markdown.push({ entry: file.entry, path: file.path, kind: 'markdown' });
      continue;
    }
    if (segments.length !== 2) return { ok: false, reason: 'invalid' };
    const [folder, basename] = segments;
    if (folder !== 'figure' && folder !== 'assets') return { ok: false, reason: 'invalid' };
    if (!basename || basename.includes('..') || !IMAGE_BASENAME_PATTERN.test(basename)) {
      return { ok: false, reason: 'invalid' };
    }
    const key = basename.toLowerCase();
    const existing = basenames.get(key);
    if (existing) {
      fail(`Nama gambar ganda/ambigu di paket ZIP: “${existing}” dan “${file.path}”.`);
    }
    basenames.set(key, file.path);
    planned.push({ entry: file.entry, path: file.path, kind: 'image', basename });
  }

  if (!markdown.length) return { ok: false, reason: 'missing-markdown' };
  if (markdown.length > 1) fail('Paket ZIP memuat lebih dari satu questions.md.');
  return { ok: true, files: [...markdown, ...planned] };
}

function planPackage(entries: ZipEntry[]): PlannedFile[] {
  const rawFiles = entries.filter((entry) => !entry.isDirectory).map((entry) => ({ entry, path: entry.name }));
  if (!rawFiles.length) fail('Paket ZIP kosong atau tidak memuat questions.md.');

  const hasRootMarkdown = rawFiles.some((file) => file.path === 'questions.md');
  const rootResult = planRootStructure(rawFiles);
  if (rootResult.ok) return rootResult.files;

  if (hasRootMarkdown) fail(STRUCTURE_ERROR);

  const firstSegments = rawFiles.map((file) => file.path.split('/'));
  const wrapper = firstSegments[0]?.[0] ?? '';
  const allShareWrapper = Boolean(wrapper)
    && firstSegments.every((segments) => segments.length >= 2 && segments[0] === wrapper);
  if (allShareWrapper) {
    const stripped = rawFiles.map((file) => ({
      entry: file.entry,
      path: file.path.slice(wrapper.length + 1)
    }));
    const wrappedResult = planRootStructure(stripped);
    if (wrappedResult.ok) return wrappedResult.files;
    if (wrappedResult.reason === 'invalid' && stripped.some((file) => file.path === 'questions.md')) {
      fail(STRUCTURE_ERROR);
    }
  }

  fail('questions.md tidak ditemukan di root paket ZIP atau di dalam satu folder pembungkus bersama. Struktur folder ambigu atau tidak didukung.');
}

function resolveLocalData(bytes: Uint8Array, view: DataView, entry: ZipEntry, cdOffset: number): number {
  const offset = entry.localHeaderOffset;
  if (offset < 0 || offset + 30 > cdOffset) {
    fail(`Paket ZIP rusak: header lokal “${displayName(entry.name)}” berada di luar batas arsip.`);
  }
  if (readU32(view, offset, 'header lokal') !== LOCAL_SIGNATURE) {
    fail(`Paket ZIP rusak: signature header lokal “${displayName(entry.name)}” tidak dikenal.`);
  }
  const localFlags = readU16(view, offset + 6, 'header lokal');
  const localMethod = readU16(view, offset + 8, 'header lokal');
  if ((localFlags & 0x0001) !== 0 || (localFlags & 0x0040) !== 0) fail('Paket ZIP terenkripsi tidak didukung.');
  if (localMethod !== entry.method) {
    fail(`Paket ZIP rusak: metode header lokal “${displayName(entry.name)}” tidak cocok dengan direktori pusat.`);
  }
  const nameLength = readU16(view, offset + 26, 'header lokal');
  const extraLength = readU16(view, offset + 28, 'header lokal');
  if (nameLength === 0 || nameLength > MAX_NAME_BYTES) {
    fail(`Paket ZIP rusak: nama header lokal “${displayName(entry.name)}” tidak valid.`);
  }
  const nameStart = offset + 30;
  const dataStart = nameStart + nameLength + extraLength;
  if (dataStart > cdOffset) fail(`Paket ZIP rusak: header lokal “${displayName(entry.name)}” melewati direktori pusat.`);
  const localName = decodeUtf8(bytes.subarray(nameStart, nameStart + nameLength), 'Nama header lokal ZIP');
  if (localName !== entry.name) {
    fail(`Paket ZIP rusak: nama header lokal “${displayName(entry.name)}” tidak cocok dengan direktori pusat.`);
  }
  const hasDataDescriptor = (entry.flags & 0x0008) !== 0 || (localFlags & 0x0008) !== 0;
  if (!hasDataDescriptor) {
    const localCrc = readU32(view, offset + 14, 'header lokal');
    const localCompressed = readU32(view, offset + 18, 'header lokal');
    const localUncompressed = readU32(view, offset + 22, 'header lokal');
    if (localCrc !== entry.crc || localCompressed !== entry.compressedSize || localUncompressed !== entry.uncompressedSize) {
      fail(`Paket ZIP rusak: CRC atau ukuran header lokal “${displayName(entry.name)}” tidak cocok dengan direktori pusat.`);
    }
  }
  if (dataStart + entry.compressedSize > cdOffset) {
    fail(`Paket ZIP rusak: data “${displayName(entry.name)}” melewati direktori pusat.`);
  }
  return dataStart;
}

function sizeLimitMessage(item: PlannedFile, limit: number): string {
  return item.kind === 'markdown'
    ? `Ukuran questions.md melebihi batas maksimum (${formatBytes(limit)}).`
    : `Ukuran gambar “${item.path}” melebihi batas maksimum (${formatBytes(limit)}).`;
}

function totalLimitMessage(limits: QuestionPackageLimits): string {
  return `Total ukuran hasil ekstrak ZIP melebihi batas maksimum (${formatBytes(limits.maxTotalUncompressedBytes)}).`;
}

async function inflateEntry(
  compressed: Uint8Array,
  item: PlannedFile,
  perEntryLimit: number,
  remainingTotal: number,
  limits: QuestionPackageLimits
): Promise<Uint8Array> {
  if (typeof DecompressionStream === 'undefined') {
    fail('Browser ini tidak mendukung dekompresi ZIP (DecompressionStream deflate-raw).');
  }
  let stream: DecompressionStream;
  try {
    stream = new DecompressionStream('deflate-raw');
  } catch {
    fail('Browser ini tidak mendukung dekompresi ZIP (DecompressionStream deflate-raw).');
  }
  const writer = stream.writable.getWriter();
  const writePromise = (async () => {
    await writer.write(copyBytes(compressed));
    await writer.close();
  })();
  // Avoid an unhandled rejection when reading is aborted by a size limit.
  writePromise.catch(() => {});
  const reader = stream.readable.getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      if (!value || value.byteLength === 0) continue;
      total += value.byteLength;
      if (total > perEntryLimit) {
        await reader.cancel().catch(() => {});
        await writePromise.catch(() => {});
        fail(sizeLimitMessage(item, perEntryLimit));
      }
      if (total > remainingTotal) {
        await reader.cancel().catch(() => {});
        await writePromise.catch(() => {});
        fail(totalLimitMessage(limits));
      }
      chunks.push(value);
    }
    await writePromise;
  } catch (error) {
    await writePromise.catch(() => {});
    if (error instanceof QuestionPackageError) throw error;
    fail(`Paket ZIP rusak: gagal mendekompresi “${displayName(item.path)}” (${error instanceof Error ? error.message : 'data deflate tidak valid'}).`);
  }
  const output = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    output.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return output;
}

function imageMime(basename: string): string {
  const extension = basename.slice(basename.lastIndexOf('.') + 1).toLowerCase();
  if (extension === 'png') return 'image/png';
  if (extension === 'jpg' || extension === 'jpeg') return 'image/jpeg';
  return 'image/webp';
}

export async function extractQuestionZipPackage(
  input: ArrayBuffer | Uint8Array,
  options: ExtractQuestionZipOptions = {}
): Promise<QuestionZipPackage> {
  const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
  const limits: QuestionPackageLimits = { ...QUESTION_PACKAGE_LIMITS, ...(options.limits ?? {}) };
  if (bytes.byteLength > limits.maxArchiveBytes) {
    fail(`Ukuran arsip ZIP melebihi batas maksimum (${formatBytes(limits.maxArchiveBytes)}).`);
  }
  if (bytes.byteLength < 22) fail('Paket ZIP tidak valid atau kosong.');

  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const { entries, cdOffset } = parseCentralDirectory(bytes, view, limits);
  const plan = planPackage(entries);

  const imageCount = plan.filter((item) => item.kind === 'image').length;
  if (imageCount > limits.maxImages) {
    fail(`Paket ZIP memuat ${imageCount.toLocaleString('id-ID')} gambar; maksimum ${limits.maxImages} gambar.`);
  }

  let declaredTotal = 0;
  for (const item of plan) {
    const perEntryLimit = item.kind === 'markdown' ? limits.maxMarkdownBytes : limits.maxImageBytes;
    if (item.entry.uncompressedSize > perEntryLimit) fail(sizeLimitMessage(item, perEntryLimit));
    declaredTotal += item.entry.uncompressedSize;
    if (declaredTotal > limits.maxTotalUncompressedBytes) fail(totalLimitMessage(limits));
  }

  let totalActual = 0;
  let markdown = '';
  const assets: File[] = [];

  for (const item of plan) {
    const entry = item.entry;
    const dataStart = resolveLocalData(bytes, view, entry, cdOffset);
    const perEntryLimit = item.kind === 'markdown' ? limits.maxMarkdownBytes : limits.maxImageBytes;
    const remainingTotal = limits.maxTotalUncompressedBytes - totalActual;
    const compressed = bytes.subarray(dataStart, dataStart + entry.compressedSize);
    let content: Uint8Array;

    if (entry.method === 0) {
      if (entry.compressedSize !== entry.uncompressedSize) {
        fail(`Paket ZIP rusak: ukuran entri stored “${displayName(item.path)}” tidak konsisten.`);
      }
      if (entry.compressedSize > perEntryLimit) fail(sizeLimitMessage(item, perEntryLimit));
      if (entry.compressedSize > remainingTotal) fail(totalLimitMessage(limits));
      content = compressed;
    } else {
      content = await inflateEntry(compressed, item, perEntryLimit, remainingTotal, limits);
    }

    if (content.byteLength !== entry.uncompressedSize) {
      fail(`Paket ZIP rusak: ukuran hasil ekstrak “${displayName(item.path)}” (${content.byteLength} byte) tidak cocok dengan header (${entry.uncompressedSize} byte).`);
    }
    if (content.byteLength > perEntryLimit) fail(sizeLimitMessage(item, perEntryLimit));
    totalActual += content.byteLength;
    if (totalActual > limits.maxTotalUncompressedBytes) fail(totalLimitMessage(limits));
    if (crc32(content) !== entry.crc) {
      fail(`CRC32 tidak cocok untuk “${displayName(item.path)}”; paket ZIP rusak atau dimodifikasi.`);
    }

    if (item.kind === 'markdown') {
      markdown = decodeUtf8(content, 'questions.md');
    } else {
      const basename = item.basename as string;
      assets.push(new File([copyBytes(content)], basename, { type: imageMime(basename) }));
    }
  }

  return { markdown, assets };
}
