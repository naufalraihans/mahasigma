import { describe, expect, test } from 'bun:test';
import {
  QUESTION_PACKAGE_LIMITS,
  QuestionPackageError,
  crc32,
  extractQuestionZipPackage
} from '#lib/question/zip-package.ts';

const encoder = new TextEncoder();

async function deflateRaw(data: Uint8Array): Promise<Uint8Array> {
  const stream = new CompressionStream('deflate-raw');
  const writer = stream.writable.getWriter();
  const writing = (async () => {
    await writer.write(new Uint8Array(data));
    await writer.close();
  })();
  const output = new Uint8Array(await new Response(stream.readable).arrayBuffer());
  await writing;
  return output;
}

type EntrySpec = {
  name: string;
  data?: Uint8Array | string;
  method?: number;
  flags?: number;
  directory?: boolean;
  crcOverride?: number;
  uncompressedSizeOverride?: number;
  compressedSizeOverride?: number;
  localMethod?: number;
  localNameOverride?: string;
  rawNameBytes?: Uint8Array;
  zip64Extra?: boolean;
  diskStart?: number;
};

type ZipOptions = {
  eocdDiskNumber?: number;
  eocdCdStartDisk?: number;
  eocdEntriesOnDisk?: number;
  eocdTotalEntries?: number;
  eocdCdSize?: number;
  eocdCdOffset?: number;
  zip64Locator?: boolean;
  comment?: string;
};

type BuiltZip = {
  bytes: Uint8Array;
  cdOffset: number;
  cdSize: number;
  eocdOffset: number;
  localOffsets: number[];
  dataOffsets: number[];
};

function concatBytes(chunks: Uint8Array[]): Uint8Array {
  const total = chunks.reduce((sum, chunk) => sum + chunk.byteLength, 0);
  const output = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    output.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return output;
}

async function buildZip(entries: EntrySpec[], options: ZipOptions = {}): Promise<BuiltZip> {
  const chunks: Uint8Array[] = [];
  let offset = 0;
  const push = (chunk: Uint8Array) => {
    chunks.push(chunk);
    offset += chunk.byteLength;
  };
  const centralParts: Uint8Array[] = [];
  const localOffsets: number[] = [];
  const dataOffsets: number[] = [];

  for (const spec of entries) {
    const isDirectory = spec.directory ?? spec.name.endsWith('/');
    const rawData = isDirectory
      ? new Uint8Array(0)
      : typeof spec.data === 'string'
        ? encoder.encode(spec.data)
        : spec.data ?? new Uint8Array(0);
    const method = spec.method ?? 0;
    const compressed = isDirectory
      ? new Uint8Array(0)
      : method === 8
        ? await deflateRaw(rawData)
        : rawData;
    const crc = spec.crcOverride ?? crc32(rawData);
    const uncompressedSize = spec.uncompressedSizeOverride ?? rawData.byteLength;
    const compressedSize = spec.compressedSizeOverride ?? compressed.byteLength;
    const flags = spec.flags ?? 0x0800;
    const nameBytes = spec.rawNameBytes ?? encoder.encode(spec.name);
    const localNameBytes = spec.localNameOverride === undefined ? nameBytes : encoder.encode(spec.localNameOverride);
    const localHeaderOffset = offset;
    localOffsets.push(localHeaderOffset);

    const localHeader = new Uint8Array(30);
    const lv = new DataView(localHeader.buffer);
    const hasDescriptor = (flags & 0x0008) !== 0;
    lv.setUint32(0, 0x04034b50, true);
    lv.setUint16(4, 20, true);
    lv.setUint16(6, flags, true);
    lv.setUint16(8, spec.localMethod ?? method, true);
    lv.setUint16(10, 0, true);
    lv.setUint16(12, 0, true);
    lv.setUint32(14, hasDescriptor ? 0 : crc, true);
    lv.setUint32(18, hasDescriptor ? 0 : compressedSize, true);
    lv.setUint32(22, hasDescriptor ? 0 : uncompressedSize, true);
    lv.setUint16(26, localNameBytes.byteLength, true);
    lv.setUint16(28, 0, true);
    push(localHeader);
    push(localNameBytes);
    dataOffsets.push(offset);
    push(compressed);
    if (hasDescriptor) {
      const descriptor = new Uint8Array(16);
      const dv = new DataView(descriptor.buffer);
      dv.setUint32(0, 0x08074b50, true);
      dv.setUint32(4, crc, true);
      dv.setUint32(8, compressedSize, true);
      dv.setUint32(12, uncompressedSize, true);
      push(descriptor);
    }

    const extra = spec.zip64Extra
      ? new Uint8Array([0x01, 0x00, 0x08, 0x00, 0, 0, 0, 0, 0, 0, 0, 0])
      : new Uint8Array(0);
    const centralHeader = new Uint8Array(46);
    const cv = new DataView(centralHeader.buffer);
    cv.setUint32(0, 0x02014b50, true);
    cv.setUint16(4, 20, true);
    cv.setUint16(6, 20, true);
    cv.setUint16(8, flags, true);
    cv.setUint16(10, method, true);
    cv.setUint16(12, 0, true);
    cv.setUint16(14, 0, true);
    cv.setUint32(16, crc, true);
    cv.setUint32(20, compressedSize, true);
    cv.setUint32(24, uncompressedSize, true);
    cv.setUint16(28, nameBytes.byteLength, true);
    cv.setUint16(30, extra.byteLength, true);
    cv.setUint16(32, 0, true);
    cv.setUint16(34, spec.diskStart ?? 0, true);
    cv.setUint16(36, 0, true);
    cv.setUint32(38, 0, true);
    cv.setUint32(42, localHeaderOffset, true);
    centralParts.push(centralHeader, nameBytes, extra);
  }

  const cdOffset = offset;
  for (const part of centralParts) push(part);
  const cdSize = offset - cdOffset;

  if (options.zip64Locator) {
    const locator = new Uint8Array(20);
    const lv = new DataView(locator.buffer);
    lv.setUint32(0, 0x07064b50, true);
    push(locator);
  }

  const eocdOffset = offset;
  const commentBytes = encoder.encode(options.comment ?? '');
  const eocd = new Uint8Array(22);
  const ev = new DataView(eocd.buffer);
  ev.setUint32(0, 0x06054b50, true);
  ev.setUint16(4, options.eocdDiskNumber ?? 0, true);
  ev.setUint16(6, options.eocdCdStartDisk ?? 0, true);
  ev.setUint16(8, options.eocdEntriesOnDisk ?? entries.length, true);
  ev.setUint16(10, options.eocdTotalEntries ?? entries.length, true);
  ev.setUint32(12, options.eocdCdSize ?? cdSize, true);
  ev.setUint32(16, options.eocdCdOffset ?? cdOffset, true);
  ev.setUint16(20, commentBytes.byteLength, true);
  push(eocd);
  if (commentBytes.byteLength) push(commentBytes);
  return { bytes: concatBytes(chunks), cdOffset, cdSize, eocdOffset, localOffsets, dataOffsets };
}

const PNG_BYTES = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 1, 2, 3, 4]);
const JPG_BYTES = new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 5, 6]);
const WEBP_BYTES = new Uint8Array([0x52, 0x49, 0x46, 0x46, 7, 8, 9]);

describe('safe browser ZIP package reader', () => {
  test('exposes the agreed limits and standard CRC32 vector', () => {
    expect(QUESTION_PACKAGE_LIMITS).toEqual({
      maxArchiveBytes: 32 * 1024 * 1024,
      maxTotalUncompressedBytes: 64 * 1024 * 1024,
      maxEntries: 500,
      maxImages: 200,
      maxImageBytes: 5 * 1024 * 1024,
      maxMarkdownBytes: 1_000_000
    });
    expect(crc32(encoder.encode('123456789'))).toBe(0xcbf43926);
    expect(crc32(new Uint8Array(0))).toBe(0);
  });

  test('reads stored root package with figure/ and assets/ alias and MIME by extension', async () => {
    const markdown = '---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: q\n';
    const zip = await buildZip([
      { name: 'questions.md', data: markdown },
      { name: 'figure/gambar-1.png', data: PNG_BYTES },
      { name: 'assets/foto.JPG', data: JPG_BYTES },
      { name: 'assets/grafik.webp', data: WEBP_BYTES }
    ]);
    const result = await extractQuestionZipPackage(zip.bytes);
    expect(result.markdown).toBe(markdown);
    expect(result.assets.map((file) => [file.name, file.type, file.size])).toEqual([
      ['gambar-1.png', 'image/png', PNG_BYTES.byteLength],
      ['foto.JPG', 'image/jpeg', JPG_BYTES.byteLength],
      ['grafik.webp', 'image/webp', WEBP_BYTES.byteLength]
    ]);
    expect(new Uint8Array(await result.assets[0].arrayBuffer())).toEqual(PNG_BYTES);
  });

  test('reads deflated wrapper folder, data descriptor, directory entries, and comment', async () => {
    const markdown = '---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: q\n\n### Stem\nHalo\n';
    const zip = await buildZip([
      { name: 'paket/', directory: true },
      { name: 'paket/figure/', directory: true },
      { name: 'paket/questions.md', data: markdown, method: 8, flags: 0x0808 },
      { name: 'paket/figure/foto.jpeg', data: JPG_BYTES, method: 8, flags: 0x0808 }
    ], { comment: 'komentar zip' });
    const result = await extractQuestionZipPackage(zip.bytes);
    expect(result.markdown).toBe(markdown);
    expect(result.assets.map((file) => [file.name, file.type])).toEqual([['foto.jpeg', 'image/jpeg']]);
  });

  test('accepts folder wrapper with assets/ alias and UTF-8 wrapper name', async () => {
    const markdown = '# isi\n';
    const zip = await buildZip([
      { name: 'paket-é/questions.md', data: markdown, method: 8 },
      { name: 'paket-é/assets/gambar.webp', data: WEBP_BYTES, method: 0 }
    ]);
    const result = await extractQuestionZipPackage(zip.bytes);
    expect(result.markdown).toBe(markdown);
    expect(result.assets.map((file) => file.name)).toEqual(['gambar.webp']);
  });

  test('rejects CRC mismatch, corrupt deflate stream, and invalid UTF-8 questions.md', async () => {
    const badCrc = await buildZip([
      { name: 'questions.md', data: 'isi', crcOverride: 0xdeadbeef }
    ]);
    await expect(extractQuestionZipPackage(badCrc.bytes)).rejects.toThrow(/CRC32 tidak cocok/);

    const deflated = await buildZip([
      { name: 'questions.md', data: 'isi', method: 8 }
    ]);
    const corrupt = deflated.bytes.slice();
    const dataOffset = deflated.dataOffsets[0];
    for (let index = 0; index < 3; index += 1) corrupt[dataOffset + index] ^= 0xff;
    await expect(extractQuestionZipPackage(corrupt)).rejects.toThrow(/rusak|CRC32|dekompresi/i);

    const invalidUtf8 = await buildZip([
      { name: 'questions.md', data: new Uint8Array([0xff, 0xfe, 0xfd, 0x80]) }
    ]);
    await expect(extractQuestionZipPackage(invalidUtf8.bytes)).rejects.toThrow(/UTF-8/);
  });

  test('rejects encrypted entries and unsupported compression methods', async () => {
    const encrypted = await buildZip([
      { name: 'questions.md', data: 'isi', flags: 0x0801 }
    ]);
    await expect(extractQuestionZipPackage(encrypted.bytes)).rejects.toThrow(/terenkripsi/);

    const strongEncrypted = await buildZip([
      { name: 'questions.md', data: 'isi', flags: 0x0841 }
    ]);
    await expect(extractQuestionZipPackage(strongEncrypted.bytes)).rejects.toThrow(/terenkripsi/);

    const unsupported = await buildZip([
      { name: 'questions.md', data: 'isi', method: 12 }
    ]);
    await expect(extractQuestionZipPackage(unsupported.bytes)).rejects.toThrow(/Metode kompresi ZIP \(12\) tidak didukung/);
  });

  test('rejects ZIP64 and multi-disk archives', async () => {
    const zip64Sentinel = await buildZip([{ name: 'questions.md', data: 'isi' }], { eocdEntriesOnDisk: 0xffff, eocdTotalEntries: 0xffff });
    await expect(extractQuestionZipPackage(zip64Sentinel.bytes)).rejects.toThrow(/ZIP64/);

    const zip64Locator = await buildZip([{ name: 'questions.md', data: 'isi' }], { zip64Locator: true });
    await expect(extractQuestionZipPackage(zip64Locator.bytes)).rejects.toThrow(/ZIP64/);

    const zip64Extra = await buildZip([{ name: 'questions.md', data: 'isi', zip64Extra: true }]);
    await expect(extractQuestionZipPackage(zip64Extra.bytes)).rejects.toThrow(/ZIP64/);

    const multiDisk = await buildZip([{ name: 'questions.md', data: 'isi' }], { eocdDiskNumber: 1 });
    await expect(extractQuestionZipPackage(multiDisk.bytes)).rejects.toThrow(/multi-disk/);

    const diskStart = await buildZip([{ name: 'questions.md', data: 'isi', diskStart: 1 }]);
    await expect(extractQuestionZipPackage(diskStart.bytes)).rejects.toThrow(/multi-disk/);
  });

  test('rejects path traversal, absolute paths, backslashes, dot segments, and control chars', async () => {
    const badNames = [
      '../questions.md',
      '/questions.md',
      'C:/questions.md',
      'figure\\a.png',
      'paket/../questions.md',
      './questions.md',
      'figure//a.png',
      'figure/a\u0001.png',
      'figure/a\u202e.png'
    ];
    for (const badName of badNames) {
      const zip = await buildZip([
        { name: 'questions.md', data: 'isi' },
        { name: badName, data: PNG_BYTES }
      ]);
      await expect(extractQuestionZipPackage(zip.bytes)).rejects.toBeInstanceOf(QuestionPackageError);
      await expect(extractQuestionZipPackage(zip.bytes)).rejects.toThrow(/tidak aman|tidak valid|kontrol/);
    }
    const invalidUtf8Name = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'x', rawNameBytes: new Uint8Array([0x66, 0xff, 0x2f, 0x61, 0x2e, 0x70, 0x6e, 0x67]), data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(invalidUtf8Name.bytes)).rejects.toThrow(/UTF-8/);
  });

  test('enforces the 512 UTF-8 byte entry-name boundary', async () => {
    // Wrapper name (499 bytes, 250 UTF-16 code units) + "/questions.md" (13 bytes) = 512 bytes.
    const exactWrapper = `${'é'.repeat(249)}a`;
    expect(encoder.encode(exactWrapper).byteLength).toBe(499);
    expect(exactWrapper.length).toBe(250);
    const allowed = await buildZip([{ name: `${exactWrapper}/questions.md`, data: 'isi' }]);
    const result = await extractQuestionZipPackage(allowed.bytes);
    expect(result.markdown).toBe('isi');

    // 500 UTF-8 bytes for the wrapper + 13 bytes = 513 bytes > 512.
    const oversizedWrapper = 'é'.repeat(250);
    expect(encoder.encode(oversizedWrapper).byteLength).toBe(500);
    const rejected = await buildZip([{ name: `${oversizedWrapper}/questions.md`, data: 'isi' }]);
    await expect(extractQuestionZipPackage(rejected.bytes)).rejects.toThrow(/Nama entri ZIP tidak valid.*512 byte/);
  });

  test('rejects duplicate names, case-insensitive collisions, and duplicate basenames across folders', async () => {
    const exact = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/a.png', data: PNG_BYTES },
      { name: 'figure/a.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(exact.bytes)).rejects.toThrow(/duplikat/);

    const caseVariant = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/A.png', data: PNG_BYTES },
      { name: 'figure/a.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(caseVariant.bytes)).rejects.toThrow(/duplikat/);

    const crossFolder = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/a.png', data: PNG_BYTES },
      { name: 'assets/A.PNG', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(crossFolder.bytes)).rejects.toThrow(/ganda\/ambigu/);
  });

  test('rejects missing questions.md and ambiguous or unsupported folder structures', async () => {
    const onlyImage = await buildZip([{ name: 'figure/a.png', data: PNG_BYTES }]);
    await expect(extractQuestionZipPackage(onlyImage.bytes)).rejects.toThrow(/questions\.md tidak ditemukan/);

    const wrappedOnlyImage = await buildZip([{ name: 'paket/figure/a.png', data: PNG_BYTES }]);
    await expect(extractQuestionZipPackage(wrappedOnlyImage.bytes)).rejects.toThrow(/questions\.md tidak ditemukan/);

    const extraRootFile = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'README.txt', data: 'halo' }
    ]);
    await expect(extractQuestionZipPackage(extraRootFile.bytes)).rejects.toThrow(/Struktur paket ZIP tidak didukung/);

    const nestedImage = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/sub/a.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(nestedImage.bytes)).rejects.toThrow(/Struktur paket ZIP tidak didukung/);

    const unknownFolder = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'gambar/a.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(unknownFolder.bytes)).rejects.toThrow(/Struktur paket ZIP tidak didukung/);

    const mixedRootAndWrapper = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'paket/figure/a.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(mixedRootAndWrapper.bytes)).rejects.toThrow(/Struktur paket ZIP tidak didukung/);

    const twoWrappers = await buildZip([
      { name: 'a/questions.md', data: 'isi' },
      { name: 'b/figure/a.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(twoWrappers.bytes)).rejects.toThrow(/ambigu|tidak ditemukan/);

    const wrongCaseMarkdown = await buildZip([{ name: 'Questions.md', data: 'isi' }]);
    await expect(extractQuestionZipPackage(wrongCaseMarkdown.bytes)).rejects.toThrow(/tidak ditemukan|ambigu/);

    const empty = await buildZip([]);
    await expect(extractQuestionZipPackage(empty.bytes)).rejects.toThrow(/kosong|questions\.md/);
  });

  test('enforces archive, entry, image, markdown, per-image, and total uncompressed caps', async () => {
    await expect(extractQuestionZipPackage(new Uint8Array(QUESTION_PACKAGE_LIMITS.maxArchiveBytes + 1))).rejects.toThrow(/arsip ZIP melebihi batas/);

    const valid = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/a.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(valid.bytes, { limits: { maxArchiveBytes: 10 } })).rejects.toThrow(/arsip ZIP melebihi batas/);

    const manyEntries = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/', directory: true },
      { name: 'figure/a.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(manyEntries.bytes, { limits: { maxEntries: 2 } })).rejects.toThrow(/maksimum 2 entri/);

    const manyImages = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/a.png', data: PNG_BYTES },
      { name: 'figure/b.png', data: PNG_BYTES }
    ]);
    await expect(extractQuestionZipPackage(manyImages.bytes, { limits: { maxImages: 1 } })).rejects.toThrow(/maksimum 1 gambar/);

    const longMarkdown = await buildZip([{ name: 'questions.md', data: 'x'.repeat(30) }]);
    await expect(extractQuestionZipPackage(longMarkdown.bytes, { limits: { maxMarkdownBytes: 20 } })).rejects.toThrow(/questions\.md melebihi batas/);

    const bigImage = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/a.png', data: new Uint8Array(11) }
    ]);
    await expect(extractQuestionZipPackage(bigImage.bytes, { limits: { maxImageBytes: 10 } })).rejects.toThrow(/gambar .* melebihi batas/);

    const declaredTotal = await buildZip([
      { name: 'questions.md', data: '1234567890' },
      { name: 'figure/a.png', data: new Uint8Array(11) }
    ]);
    await expect(extractQuestionZipPackage(declaredTotal.bytes, { limits: { maxTotalUncompressedBytes: 20 } })).rejects.toThrow(/Total ukuran hasil ekstrak/);
  });

  test('counts actual decompressed bytes while streaming instead of trusting declared sizes', async () => {
    // Declared 10 bytes, actual 1200 bytes of deflate-compressed zeros; cap 1000 must reject during inflate.
    const lieSingle = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/bom.png', data: new Uint8Array(1200), method: 8, uncompressedSizeOverride: 10 }
    ]);
    await expect(extractQuestionZipPackage(lieSingle.bytes, {
      limits: { maxImageBytes: 1000, maxTotalUncompressedBytes: 10_000 }
    })).rejects.toThrow(/gambar .* melebihi batas/);

    // First image legitimately uses 600 bytes; second declares 10 but inflates to 600, exceeding remaining total (1000).
    const lieTotal = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/a.png', data: new Uint8Array(600), method: 0 },
      { name: 'figure/b.png', data: new Uint8Array(600), method: 8, uncompressedSizeOverride: 10 }
    ]);
    await expect(extractQuestionZipPackage(lieTotal.bytes, {
      limits: { maxImageBytes: 1000, maxTotalUncompressedBytes: 1000 }
    })).rejects.toThrow(/Total ukuran hasil ekstrak/);
  });

  test('rejects empty, truncated, and structurally malformed ZIP files', async () => {
    for (const bytes of [new Uint8Array(0), new Uint8Array(21), encoder.encode('bukan zip')]) {
      await expect(extractQuestionZipPackage(bytes)).rejects.toBeInstanceOf(QuestionPackageError);
    }

    const valid = await buildZip([
      { name: 'questions.md', data: 'isi' },
      { name: 'figure/a.png', data: PNG_BYTES, method: 8 }
    ]);

    const truncated = valid.bytes.slice(0, valid.bytes.byteLength - 5);
    await expect(extractQuestionZipPackage(truncated)).rejects.toThrow(/tidak valid|terpotong/);

    const badEocd = valid.bytes.slice();
    badEocd[valid.eocdOffset] = 0;
    await expect(extractQuestionZipPackage(badEocd)).rejects.toThrow(/tidak valid|tidak ditemukan/);

    const badCentral = valid.bytes.slice();
    badCentral[valid.cdOffset] = 0;
    await expect(extractQuestionZipPackage(badCentral)).rejects.toThrow(/signature direktori pusat/);

    const badLocal = valid.bytes.slice();
    badLocal[valid.localOffsets[0]] = 0;
    await expect(extractQuestionZipPackage(badLocal)).rejects.toThrow(/signature header lokal/);

    const badLocalMethod = await buildZip([
      { name: 'questions.md', data: 'isi', method: 8, localMethod: 0 }
    ]);
    await expect(extractQuestionZipPackage(badLocalMethod.bytes)).rejects.toThrow(/metode header lokal/);

    const badLocalName = await buildZip([
      { name: 'questions.md', data: 'isi', localNameOverride: 'other.md' }
    ]);
    await expect(extractQuestionZipPackage(badLocalName.bytes)).rejects.toThrow(/nama header lokal/);

    const cdOffsetBeyond = valid.bytes.slice();
    const eocdView = new DataView(cdOffsetBeyond.buffer);
    eocdView.setUint32(valid.eocdOffset + 16, valid.bytes.byteLength, true);
    await expect(extractQuestionZipPackage(cdOffsetBeyond)).rejects.toThrow(/direktori pusat berada di luar batas/);

    const duplicateEocdComment = await buildZip([{ name: 'questions.md', data: 'isi' }], { comment: 'komentar' });
    const badComment = duplicateEocdComment.bytes.slice();
    new DataView(badComment.buffer).setUint16(duplicateEocdComment.eocdOffset + 20, 3, true);
    await expect(extractQuestionZipPackage(badComment)).rejects.toThrow(/tidak valid|tidak ditemukan/);
  });
});
