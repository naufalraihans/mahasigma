import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { ApiClient, Page, RequestOptions } from '#lib/api/client.ts';
import {
  deletePdfJob,
  downloadPdfJobAsset,
  downloadPdfJobZip,
  getPdfJob,
  getPdfToolSettings,
  listPdfJobs,
  pdfJobAssetPath,
  testPdfToolSettings,
  updatePdfJobMarkdown,
  updatePdfToolSettings,
  uploadPdfJob
} from '#lib/api/endpoints/pdf-tools.ts';
import { fetchBlob, type BlobDownloadTransport } from '#lib/api/download.ts';
import { ApiError, toApiError } from '#lib/api/errors.ts';
import {
  PDF_MARKDOWN_MAX_BYTES,
  PDF_MAX_UPLOAD_BYTES,
  hasActivePdfJobs,
  isPdfJobActive,
  isPdfJobTerminal,
  pdfAssetImageUrls,
  pdfElapsedLabel,
  pdfFormatBytes,
  pdfJobProgressLabel,
  pdfJobProgressPercent,
  pdfJobStageLabel,
  pdfJobStatusLabel,
  pdfJobSummaryFromDetail,
  pdfMarkdownByteLength,
  pdfMarkdownSizeError,
  pdfMarkdownValidation,
  pdfResultMetrics,
  pdfResultNotes,
  pdfSettingsApiKeyHint,
  pdfSettingsErrorDetails,
  pdfSettingsForm,
  pdfSettingsKeyWarning,
  pdfSettingsSourceLabel,
  pdfSettingsSourceNote,
  pdfFormatLatency,
  pdfSettingsStatusLabel,
  pdfTestFailureMessage,
  pdfTestResultView,
  pdfToolsError,
  pdfUploadFileError,
  validatePdfSettingsForm,
  type PdfSettingsFormValues
} from '#lib/admin/pdf-tools/helpers.ts';
import { parseQuestionMarkdown } from '#lib/question/markdown-import.ts';
import type {
  PdfJobDetail,
  PdfJobResultSummary,
  PdfJobSummary,
  PdfToolSettings,
  PdfToolSettingsTestResult
} from '#lib/api/types/pdf-tools.ts';

type Call = { method: string; path: string; body?: unknown; options?: RequestOptions };

function stubClient(respond: (call: Call) => unknown | Promise<unknown> = () => undefined): {
  client: ApiClient;
  calls: Call[];
} {
  const calls: Call[] = [];
  const invoke = async (method: string, path: string, body?: unknown, options?: RequestOptions) => {
    const call: Call = { method, path, body, options };
    calls.push(call);
    return respond(call);
  };
  const client: ApiClient = {
    get: <T>(path: string, options?: RequestOptions) => invoke('GET', path, undefined, options) as Promise<T>,
    post: <T>(path: string, body?: unknown, options?: RequestOptions) => invoke('POST', path, body, options) as Promise<T>,
    patch: <T>(path: string, body?: unknown, options?: RequestOptions) => invoke('PATCH', path, body, options) as Promise<T>,
    put: <T>(path: string, body?: unknown, options?: RequestOptions) => invoke('PUT', path, body, options) as Promise<T>,
    del: <T = void>(path: string, options?: RequestOptions) => invoke('DELETE', path, undefined, options) as Promise<T>,
    upload: <T>(path: string, form: FormData, options?: RequestOptions) => invoke('UPLOAD', path, form, options) as Promise<T>,
    download: (path: string, options?: RequestOptions) => invoke('DOWNLOAD', path, undefined, options) as Promise<Blob>
  };
  return { client, calls };
}

const summary: PdfJobSummary = {
  id: 7,
  status: 'queued',
  original_filename: 'soal-utbk.pdf',
  stage: null,
  current: null,
  total: null,
  progress_message: null,
  error_code: null,
  error_message: null,
  created_at: '2026-12-24T09:00:00+07:00',
  started_at: null,
  finished_at: null,
  updated_at: '2026-12-24T09:00:00+07:00'
};

const detail: PdfJobDetail = {
  ...summary,
  status: 'succeeded',
  stage: 'done',
  current: 3,
  total: 3,
  markdown: '# Halo',
  markdown_bytes: 7,
  result_summary: { questions_total: 1, page_count: 3 },
  assets: [
    { name: 'figure-a.png', kind: 'figure', mime: 'image/png', bytes: 123, url: '/v1/admin/pdf-tools/jobs/7/assets/figure-a.png' }
  ]
};

function jsonResponse(status: number, payload: unknown): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' }
  });
}

describe('pdf tools API wrappers', () => {
  test('list, upload, detail, update markdown, delete, ZIP, dan aset memakai path/metode kontrak', async () => {
    const zip = new Blob(['zip'], { type: 'application/zip' });
    const asset = new Blob(['png'], { type: 'image/png' });
    const page: Page<PdfJobSummary> = {
      data: [summary],
      meta: { page: 1, per_page: 50, total: 1, total_pages: 1 }
    };
    const { client, calls } = stubClient((call) => {
      if (call.method === 'GET' && call.path === '/v1/admin/pdf-tools/jobs') return page;
      if (call.method === 'GET' && call.path === '/v1/admin/pdf-tools/jobs/7') return detail;
      if (call.method === 'UPLOAD') return summary;
      if (call.method === 'PUT') return detail;
      if (call.method === 'DOWNLOAD') return call.path.endsWith('/download') ? zip : asset;
      return undefined;
    });

    expect(await listPdfJobs({ page: 1, per_page: 50 }, client)).toBe(page);
    const file = new File([new Uint8Array([37, 80, 68, 70, 45])], 'soal-utbk.pdf', { type: 'application/pdf' });
    expect(await uploadPdfJob(file, client)).toBe(summary);
    expect(await getPdfJob(7, client)).toBe(detail);
    expect(await updatePdfJobMarkdown(7, '# Halo', client)).toBe(detail);
    expect(await deletePdfJob(7, client)).toBeUndefined();
    expect(await downloadPdfJobZip(7, client)).toBe(zip);
    expect(await downloadPdfJobAsset(7, 'figure-a.png', client)).toBe(asset);

    expect(calls.map(({ method, path }) => [method, path])).toEqual([
      ['GET', '/v1/admin/pdf-tools/jobs'],
      ['UPLOAD', '/v1/admin/pdf-tools/jobs'],
      ['GET', '/v1/admin/pdf-tools/jobs/7'],
      ['PUT', '/v1/admin/pdf-tools/jobs/7/markdown'],
      ['DELETE', '/v1/admin/pdf-tools/jobs/7'],
      ['DOWNLOAD', '/v1/admin/pdf-tools/jobs/7/download'],
      ['DOWNLOAD', '/v1/admin/pdf-tools/jobs/7/assets/figure-a.png']
    ]);
    expect(calls[0].options).toEqual({ query: { page: 1, per_page: 50 } });

    const form = calls[1].body;
    expect(form).toBeInstanceOf(FormData);
    expect([...(form as FormData).keys()]).toEqual(['file']);
    const uploaded = (form as FormData).get('file');
    expect(uploaded).toBeInstanceOf(File);
    expect((uploaded as File).name).toBe('soal-utbk.pdf');
    expect((uploaded as File).type).toBe('application/pdf');

    expect(calls[3].body).toEqual({ markdown: '# Halo' });
    expect(Object.keys(calls[3].body as Record<string, unknown>)).toEqual(['markdown']);
    expect(calls[5].body).toBeUndefined();
    expect(calls[6].body).toBeUndefined();
  });

  test('path aset di-encode dan error API diteruskan apa adanya', async () => {
    expect(pdfJobAssetPath(7, 'figure-a.png')).toBe('/v1/admin/pdf-tools/jobs/7/assets/figure-a.png');
    expect(pdfJobAssetPath(7, 'a b.png')).toBe('/v1/admin/pdf-tools/jobs/7/assets/a%20b.png');

    const failure = new ApiError(409, 'JOB_ACTIVE', 'Job yang masih antre atau berjalan tidak dapat dihapus');
    const { client } = stubClient(() => {
      throw failure;
    });
    await expect(deletePdfJob(7, client)).rejects.toBe(failure);
    await expect(downloadPdfJobZip(7, client)).rejects.toBe(failure);
    await expect(downloadPdfJobAsset(7, 'figure-a.png', client)).rejects.toBe(failure);
    await expect(updatePdfJobMarkdown(7, 'x', client)).rejects.toBe(failure);
    await expect(uploadPdfJob(new File(['%PDF-'], 'soal.pdf'), client)).rejects.toBe(failure);
  });
});

describe('fetchBlob untuk unduhan biner terautentikasi', () => {
  test('mengirim GET ber-kredensial ke base URL dan mengembalikan Blob', async () => {
    const calls: Array<{ input: string; init?: RequestInit }> = [];
    let authorized = 0;
    const transport: BlobDownloadTransport = {
      baseUrl: 'https://api.example.test/',
      credentials: 'include',
      fetchFn: async (input, init) => {
        calls.push({ input, init });
        return new Response(new Uint8Array([1, 2, 3]), {
          status: 200,
          headers: { 'Content-Type': 'application/zip' }
        });
      },
      onAuthorized: () => {
        authorized += 1;
      }
    };
    const blob = await fetchBlob('/v1/admin/pdf-tools/jobs/7/download', transport, {
      query: { page: 2, kosong: '', lewati: undefined }
    });
    expect(blob.type).toBe('application/zip');
    expect(new Uint8Array(await blob.arrayBuffer())).toEqual(new Uint8Array([1, 2, 3]));
    expect(calls[0].input).toBe('https://api.example.test/v1/admin/pdf-tools/jobs/7/download?page=2');
    expect(calls[0].init?.method).toBe('GET');
    expect(calls[0].init?.credentials).toBe('include');
    const headers = calls[0].init?.headers as Record<string, string>;
    expect(headers.Accept).toBe('*/*');
    expect(headers.Origin).toBeUndefined();
    expect(authorized).toBe(1);
  });

  test('401 memanggil onUnauthorized tanpa onAuthorized dan mempertahankan pesan server', async () => {
    const seen: string[] = [];
    let authorized = 0;
    const transport: BlobDownloadTransport = {
      baseUrl: 'https://api.example.test',
      fetchFn: async () => jsonResponse(401, { error: { code: 'UNAUTHORIZED', message: 'Sesi habis' } }),
      onUnauthorized: (path) => seen.push(path),
      onAuthorized: () => {
        authorized += 1;
      }
    };
    const error = await fetchBlob('/v1/admin/pdf-tools/jobs/7/assets/page-0001.png', transport).catch(
      (cause) => cause
    );
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 401, code: 'UNAUTHORIZED', message: 'Sesi habis' });
    expect(seen).toEqual(['/v1/admin/pdf-tools/jobs/7/assets/page-0001.png']);
    expect(authorized).toBe(0);
  });

  test('error ekspor PDF tools menjadi ApiError dengan kode yang dikenal', async () => {
    const cases = [
      [409, 'JOB_NOT_READY', 'Job belum berhasil diproses'],
      [422, 'ASSET_MISSING', 'Aset gambar tidak ditemukan'],
      [422, 'EXPORT_TOO_LARGE', 'Total isi paket impor melebihi batas 64 MiB'],
      [422, 'MARKDOWN_TOO_LARGE', 'Markdown melebihi batas 1.000.000 byte'],
      [503, 'PDF_TOOLS_UNAVAILABLE', 'Fitur PDF tools sedang tidak tersedia']
    ] as const;
    for (const [status, code, message] of cases) {
      const transport: BlobDownloadTransport = {
        baseUrl: 'https://api.example.test',
        retryDelayMs: 0,
        fetchFn: async () => jsonResponse(status, { error: { code, message } })
      };
      await expect(fetchBlob('/v1/admin/pdf-tools/jobs/7/download', transport)).rejects.toMatchObject({
        status,
        code,
        message
      });
    }
  });

  test('retry sekali untuk 503/jaringan, tetapi tidak untuk 404', async () => {
    let attempts = 0;
    const flaky: BlobDownloadTransport = {
      baseUrl: 'https://api.example.test',
      retryDelayMs: 0,
      fetchFn: async () => {
        attempts += 1;
        if (attempts === 1) {
          return jsonResponse(503, { error: { code: 'INTERNAL_ERROR', message: 'sibuk' } });
        }
        return new Response('ok', { status: 200 });
      }
    };
    const blob = await fetchBlob('/v1/admin/pdf-tools/jobs/7/download', flaky);
    expect(await blob.text()).toBe('ok');
    expect(attempts).toBe(2);

    let networkAttempts = 0;
    const offline: BlobDownloadTransport = {
      baseUrl: 'https://api.example.test',
      retryDelayMs: 0,
      fetchFn: async () => {
        networkAttempts += 1;
        throw new TypeError('network down');
      }
    };
    await expect(fetchBlob('/v1/admin/pdf-tools/jobs/7/download', offline)).rejects.toMatchObject({
      status: 0,
      code: 'NETWORK_ERROR'
    });
    expect(networkAttempts).toBe(2);

    let notFoundCalls = 0;
    const missing: BlobDownloadTransport = {
      baseUrl: 'https://api.example.test',
      retryDelayMs: 0,
      fetchFn: async () => {
        notFoundCalls += 1;
        return jsonResponse(404, { error: { code: 'NOT_FOUND', message: 'Job tidak ditemukan' } });
      }
    };
    await expect(fetchBlob('/v1/admin/pdf-tools/jobs/99/download', missing)).rejects.toMatchObject({
      status: 404,
      code: 'NOT_FOUND',
      message: 'Job tidak ditemukan'
    });
    expect(notFoundCalls).toBe(1);
  });
});

describe('kode error PDF tools', () => {
  test('toApiError mengenali kode PDF tools dan fallback 413', () => {
    expect(
      toApiError(503, {
        error: { code: 'PDF_TOOLS_UNAVAILABLE', message: 'Fitur PDF tools sedang tidak tersedia' }
      })
    ).toMatchObject({
      status: 503,
      code: 'PDF_TOOLS_UNAVAILABLE',
      message: 'Fitur PDF tools sedang tidak tersedia'
    });
    expect(toApiError(413, { error: { code: 'PDF_TOO_LARGE', message: '' } }).code).toBe('PDF_TOO_LARGE');
    expect(toApiError(409, { error: { code: 'JOB_ACTIVE', message: '' } }).message).toContain(
      'tidak dapat dihapus'
    );
    expect(toApiError(413, { error: { code: 'SOMETHING_ELSE' } })).toMatchObject({
      status: 413,
      code: 'PAYLOAD_TOO_LARGE'
    });
    expect(
      toApiError(422, {
        error: {
          code: 'MARKDOWN_TOO_LARGE',
          message: 'Markdown melebihi batas 1.000.000 byte UTF-8',
          details: [{ field: 'markdown', message: 'Maksimal 1.000.000 byte UTF-8' }]
        }
      })
    ).toMatchObject({
      status: 422,
      code: 'MARKDOWN_TOO_LARGE',
      details: [{ field: 'markdown', message: 'Maksimal 1.000.000 byte UTF-8' }]
    });
    expect(toApiError(409, { error: { code: 'JOB_NOT_EDITABLE', message: '' } }).code).toBe(
      'JOB_NOT_EDITABLE'
    );
  });
});

describe('helper UI Alat PDF', () => {
  test('label status dan stage', () => {
    expect(pdfJobStatusLabel('queued')).toBe('Antre');
    expect(pdfJobStatusLabel('running')).toBe('Diproses');
    expect(pdfJobStatusLabel('succeeded')).toBe('Selesai');
    expect(pdfJobStatusLabel('failed')).toBe('Gagal');
    expect(pdfJobStatusLabel('aneh')).toBe('Status tidak dikenal');
    expect(isPdfJobActive('queued')).toBe(true);
    expect(isPdfJobActive('running')).toBe(true);
    expect(isPdfJobActive('succeeded')).toBe(false);
    expect(isPdfJobActive('failed')).toBe(false);
    expect(isPdfJobTerminal('succeeded')).toBe(true);
    expect(isPdfJobTerminal('failed')).toBe(true);
    expect(isPdfJobTerminal('running')).toBe(false);
    expect(hasActivePdfJobs([{ status: 'succeeded' }, { status: 'running' }])).toBe(true);
    expect(hasActivePdfJobs([{ status: 'succeeded' }, { status: 'failed' }])).toBe(false);
    expect(pdfJobStageLabel(null)).toBe('Menunggu antrean');
    expect(pdfJobStageLabel('   ')).toBe('Menunggu antrean');
    expect(pdfJobStageLabel('queued')).toBe('Menunggu antrean');
    expect(pdfJobStageLabel('starting')).toBe('Menyiapkan proses');
    expect(pdfJobStageLabel(' Rendering ')).toBe('Merender halaman');
    expect(pdfJobStageLabel('parsing')).toBe('Membaca & menyusun soal');
    expect(pdfJobStageLabel('finalizing')).toBe('Menyelesaikan hasil');
    expect(pdfJobStageLabel('done')).toBe('Selesai');
    expect(pdfJobStageLabel('completed')).toBe('Selesai');
    expect(pdfJobStageLabel('failed')).toBe('Gagal');
    expect(pdfJobStageLabel('ocr-layout')).toBe('ocr-layout');
    expect(pdfJobStageLabel('x'.repeat(80)).length).toBe(48);
  });

  test('progres dibatasi 0–100 dan label current/total', () => {
    expect(pdfJobProgressPercent(null, null)).toBeNull();
    expect(pdfJobProgressPercent(1, 0)).toBeNull();
    expect(pdfJobProgressPercent(1, -5)).toBeNull();
    expect(pdfJobProgressPercent(1, Number.NaN)).toBeNull();
    expect(pdfJobProgressPercent(null, 10)).toBe(0);
    expect(pdfJobProgressPercent(-3, 10)).toBe(0);
    expect(pdfJobProgressPercent(5, 10)).toBe(50);
    expect(pdfJobProgressPercent(11, 10)).toBe(100);
    expect(pdfJobProgressPercent(999, 1000)).toBe(100);
    expect(pdfJobProgressLabel(null, null)).toBeNull();
    expect(pdfJobProgressLabel(3, 0)).toBeNull();
    expect(pdfJobProgressLabel(null, 10)).toBe('0/10');
    expect(pdfJobProgressLabel(3, 10)).toBe('3/10');
    expect(pdfJobProgressLabel(12, 10)).toBe('10/10');
    expect(pdfJobProgressLabel(-2, 10)).toBe('0/10');
  });

  test('elapsed, format byte, dan error helper', () => {
    const start = '2026-12-24T10:00:00+07:00';
    const base = Date.parse(start);
    expect(pdfElapsedLabel(start, base + 12_000)).toBe('12 dtk');
    expect(pdfElapsedLabel(start, base + 125_000)).toBe('2 mnt 5 dtk');
    expect(pdfElapsedLabel(start, base + 3_725_000)).toBe('1 jam 2 mnt');
    expect(pdfElapsedLabel(start, base - 5_000)).toBe('0 dtk');
    expect(pdfElapsedLabel(null, base)).toBe('');
    expect(pdfElapsedLabel('bukan tanggal', base)).toBe('');

    expect(pdfFormatBytes(512)).toBe('512 B');
    expect(pdfFormatBytes(1024)).toBe('1 KiB');
    expect(pdfFormatBytes(32 * 1024 * 1024)).toBe('32 MiB');
    expect(pdfFormatBytes(Number.NaN)).toBe('-');

    expect(pdfToolsError(new ApiError(409, 'JOB_ACTIVE'))).toContain('tidak dapat dihapus');
    expect(pdfToolsError(new ApiError(0, 'NETWORK_ERROR'))).toContain('Koneksi');
    expect(pdfToolsError(new Error('Server menolak'))).toBe('Server menolak');
    expect(pdfToolsError('bukan error')).toBe('Terjadi kesalahan. Coba lagi.');
  });

  test('ukuran Markdown dihitung dalam byte UTF-8 dengan batas 1.000.000', () => {
    expect(pdfMarkdownByteLength('abc')).toBe(3);
    expect(pdfMarkdownByteLength('é')).toBe(2);
    expect(pdfMarkdownByteLength('😀')).toBe(4);
    expect(pdfMarkdownByteLength('a'.repeat(PDF_MARKDOWN_MAX_BYTES))).toBe(PDF_MARKDOWN_MAX_BYTES);
    expect(pdfMarkdownSizeError('a'.repeat(PDF_MARKDOWN_MAX_BYTES))).toBe('');
    expect(pdfMarkdownSizeError('a'.repeat(PDF_MARKDOWN_MAX_BYTES + 1))).toContain('1.000.001');
    expect(pdfMarkdownSizeError('é'.repeat(500_001))).toContain('1.000.002');
  });

  test('validasi file unggahan PDF', () => {
    expect(pdfUploadFileError(null)).toContain('Pilih file PDF');
    expect(pdfUploadFileError({ name: 'soal.docx', size: 10 })).toContain('.pdf');
    expect(pdfUploadFileError({ name: 'soal.pdf', size: 0 })).toContain('kosong');
    expect(pdfUploadFileError({ name: 'soal.PDF', size: 1024 })).toBe('');
    expect(pdfUploadFileError({ name: 'soal.pdf', size: PDF_MAX_UPLOAD_BYTES })).toBe('');
    expect(pdfUploadFileError({ name: 'soal.pdf', size: PDF_MAX_UPLOAD_BYTES + 1 })).toContain('32 MiB');
  });

  test('ringkasan validasi Markdown memetakan hasil parser', () => {
    const clean = pdfMarkdownValidation({
      questions: [
        { key: 'q1', line: 5, importable: true, ready: true, errors: [] },
        { key: 'q2', line: 20, importable: true, ready: false, errors: [] }
      ],
      diagnostics: [],
      readyCount: 1,
      draftCount: 1,
      reviewCount: 0
    });
    expect(clean).toEqual({
      tone: 'ok',
      label: 'Siap diimpor: 2 soal (1 ready, 1 draft).',
      details: [],
      moreCount: 0
    });

    const broken = pdfMarkdownValidation({
      questions: [
        {
          key: 'q1',
          line: 5,
          importable: false,
          ready: false,
          errors: [
            { line: 7, message: 'Kunci belum ditandai.' },
            { line: 8, message: 'Kesalahan A.' }
          ]
        },
        {
          key: 'q2',
          line: 20,
          importable: false,
          ready: false,
          errors: [
            { line: 21, message: 'Kesalahan B.' },
            { line: 22, message: 'Kesalahan C.' }
          ]
        }
      ],
      diagnostics: [{ line: 1, message: 'Metadata salah.' }],
      readyCount: 0,
      draftCount: 0,
      reviewCount: 2
    });
    expect(broken.tone).toBe('error');
    expect(broken.label).toBe('Perlu diperbaiki: 2 dari 2 soal bermasalah · 0 bisa diimpor.');
    expect(broken.details).toEqual([
      'Baris 1: Metadata salah.',
      'Baris 7: Kunci belum ditandai.',
      'Baris 8: Kesalahan A.'
    ]);
    expect(broken.moreCount).toBe(2);

    const noMeta = pdfMarkdownValidation({
      questions: [],
      diagnostics: [{ line: 1, message: 'File harus diawali front matter canonical Markdown.' }],
      readyCount: 0,
      draftCount: 0,
      reviewCount: 1
    });
    expect(noMeta.tone).toBe('error');
    expect(noMeta.label).toBe('Belum ada soal terbaca · 1 masalah.');
    expect(noMeta.details).toEqual(['Baris 1: File harus diawali front matter canonical Markdown.']);

    const long = pdfMarkdownValidation({
      questions: [],
      diagnostics: [{ line: 0, message: 'x'.repeat(250) }],
      readyCount: 0,
      draftCount: 0,
      reviewCount: 1
    });
    expect(long.details[0].length).toBe(180);
    expect(long.details[0].endsWith('…')).toBe(true);
  });

  test('parser canonical + pemetaan aset dummy tidak menghasilkan false-positive gambar', () => {
    const source = `---\nformat: mahasigma-questions\nversion: 1\ntitle: PDF\n---\n\n## Question: q1\nsubtest: PU\ntype: single_choice\n\n### Stem\nLihat gambar.\n\n![Gambar](assets/figure-a.png)\n\n### Options\n- [x] A. Satu\n- [ ] B. Dua`;
    const urls = pdfAssetImageUrls([{ name: 'figure-a.png' }]);
    expect(urls).toEqual({ 'assets/figure-a.png': '/uploads/figure-a.png' });

    const validation = pdfMarkdownValidation(parseQuestionMarkdown(source, { imageUrls: urls }));
    expect(validation.tone).toBe('ok');
    expect(validation.label).toBe('Siap diimpor: 1 soal (1 ready, 0 draft).');

    const unresolved = pdfMarkdownValidation(parseQuestionMarkdown(source));
    expect(unresolved.tone).toBe('error');
    expect(unresolved.details.join(' ')).toContain('belum dipetakan');

    const fixture = readFileSync(join(import.meta.dir, 'fixtures/questions-v1.md'), 'utf8');
    const fixtureValidation = pdfMarkdownValidation(parseQuestionMarkdown(fixture));
    expect(fixtureValidation.tone).toBe('ok');
    expect(fixtureValidation.label).toBe('Siap diimpor: 4 soal (4 ready, 0 draft).');

    const invalid = pdfMarkdownValidation(parseQuestionMarkdown('bukan markdown'));
    expect(invalid.tone).toBe('error');
    expect(invalid.details.length).toBeGreaterThan(0);
  });

  test('ringkasan hasil dan pemetaan ringkasan detail', () => {
    const resultSummary: PdfJobResultSummary = {
      questions_total: 10,
      questions_by_status: { ready: 7, draft: 3 },
      page_count: 4,
      figures: 2,
      previews: 4
    };
    expect(pdfResultMetrics(resultSummary)).toEqual([
      { label: 'Soal', value: '10' },
      { label: 'Status soal', value: '7 ready · 3 draft' },
      { label: 'Halaman', value: '4' },
      { label: 'Gambar', value: '2' },
      { label: 'Preview', value: '4' }
    ]);
    expect(pdfResultMetrics(null)).toEqual([]);
    expect(
      pdfResultNotes({
        dropped_questions: 1,
        failed_chunks: 2,
        unassigned_figures: 1,
        diagnostics: 3,
        model: 'vision-a',
        previews: 0
      })
    ).toEqual([
      '1 soal dilewati',
      '2 chunk gagal',
      '1 gambar tanpa pasangan',
      '3 diagnostik',
      'Model: vision-a'
    ]);
    expect(pdfResultNotes(null)).toEqual([]);

    const mapped = pdfJobSummaryFromDetail(detail);
    expect(mapped).not.toHaveProperty('markdown');
    expect(mapped).not.toHaveProperty('assets');
    expect(mapped).toEqual({
      id: 7,
      status: 'succeeded',
      original_filename: 'soal-utbk.pdf',
      stage: 'done',
      current: 3,
      total: 3,
      progress_message: null,
      error_code: null,
      error_message: null,
      created_at: '2026-12-24T09:00:00+07:00',
      started_at: null,
      finished_at: null,
      updated_at: '2026-12-24T09:00:00+07:00'
    });
  });
});

describe('pengaturan provider AI PDF tools', () => {
  const settings: PdfToolSettings = {
    base_url: 'https://vision.example.test/v1',
    model_name: 'provider/model',
    api_key_set: true,
    configured: true,
    source: 'database',
    updated_at: '2026-12-24T10:00:00+07:00'
  };

  test('wrapper GET/PUT memakai path dan body strict tanpa mengirim API key kosong', async () => {
    const { client, calls } = stubClient((call) => {
      if (call.method === 'GET') return settings;
      if (call.method === 'PUT') return settings;
      return undefined;
    });

    expect(await getPdfToolSettings(client)).toBe(settings);
    expect(
      await updatePdfToolSettings(
        {
          base_url: ' https://vision.example.test/v1/ ',
          model_name: ' provider/model ',
          api_key: '  sk-secret  '
        },
        client
      )
    ).toBe(settings);
    await updatePdfToolSettings(
      { base_url: 'https://vision.example.test/v1', model_name: 'provider/model', api_key: '   ' },
      client
    );
    await updatePdfToolSettings(
      { base_url: 'https://vision.example.test/v1', model_name: 'provider/model', api_key: null },
      client
    );
    await updatePdfToolSettings(
      { base_url: 'https://vision.example.test/v1', model_name: 'provider/model' },
      client
    );

    expect(calls).toEqual([
      { method: 'GET', path: '/v1/admin/pdf-tools/settings', body: undefined, options: undefined },
      {
        method: 'PUT',
        path: '/v1/admin/pdf-tools/settings',
        body: {
          base_url: 'https://vision.example.test/v1/',
          model_name: 'provider/model',
          api_key: 'sk-secret'
        },
        options: undefined
      },
      {
        method: 'PUT',
        path: '/v1/admin/pdf-tools/settings',
        body: {
          base_url: 'https://vision.example.test/v1',
          model_name: 'provider/model'
        },
        options: undefined
      },
      {
        method: 'PUT',
        path: '/v1/admin/pdf-tools/settings',
        body: {
          base_url: 'https://vision.example.test/v1',
          model_name: 'provider/model'
        },
        options: undefined
      },
      {
        method: 'PUT',
        path: '/v1/admin/pdf-tools/settings',
        body: {
          base_url: 'https://vision.example.test/v1',
          model_name: 'provider/model'
        },
        options: undefined
      }
    ]);
    expect(Object.keys(calls[1].body as Record<string, unknown>)).toEqual([
      'base_url',
      'model_name',
      'api_key'
    ]);
    expect(Object.keys(calls[2].body as Record<string, unknown>)).toEqual(['base_url', 'model_name']);
  });

  test('wrapper test settings POST /settings/test dengan base_url/model dan api_key opsional', async () => {
    const result: PdfToolSettingsTestResult = {
      ok: true,
      code: 'CONNECTED',
      message: 'Terhubung ke provider AI',
      latency_ms: 1200,
      model_name: 'provider/model'
    };
    const { client, calls } = stubClient((call) => {
      if (call.method === 'POST') return result;
      return undefined;
    });

    expect(
      await testPdfToolSettings(
        {
          base_url: ' https://vision.example.test/v1 ',
          model_name: ' provider/model ',
          api_key: '  sk-test  '
        },
        client
      )
    ).toBe(result);
    expect(
      await testPdfToolSettings(
        { base_url: 'https://vision.example.test/v1', model_name: 'provider/model', api_key: '   ' },
        client
      )
    ).toBe(result);
    expect(
      await testPdfToolSettings(
        { base_url: 'https://vision.example.test/v1', model_name: 'provider/model', api_key: null },
        client
      )
    ).toBe(result);
    expect(
      await testPdfToolSettings(
        { base_url: 'https://vision.example.test/v1', model_name: 'provider/model' },
        client
      )
    ).toBe(result);

    expect(calls).toEqual([
      {
        method: 'POST',
        path: '/v1/admin/pdf-tools/settings/test',
        body: {
          base_url: 'https://vision.example.test/v1',
          model_name: 'provider/model',
          api_key: 'sk-test'
        },
        options: undefined
      },
      {
        method: 'POST',
        path: '/v1/admin/pdf-tools/settings/test',
        body: { base_url: 'https://vision.example.test/v1', model_name: 'provider/model' },
        options: undefined
      },
      {
        method: 'POST',
        path: '/v1/admin/pdf-tools/settings/test',
        body: { base_url: 'https://vision.example.test/v1', model_name: 'provider/model' },
        options: undefined
      },
      {
        method: 'POST',
        path: '/v1/admin/pdf-tools/settings/test',
        body: { base_url: 'https://vision.example.test/v1', model_name: 'provider/model' },
        options: undefined
      }
    ]);

    const failure = new ApiError(422, 'VALIDATION_ERROR', 'Request tidak valid', [
      { field: 'api_key', message: 'API key wajib diisi' }
    ]);
    const failing = stubClient(() => {
      throw failure;
    });
    await expect(
      testPdfToolSettings(
        { base_url: 'https://vision.example.test/v1', model_name: 'provider/model' },
        failing.client
      )
    ).rejects.toBe(failure);
  });

  test('format latensi dan pemetaan hasil tes koneksi', () => {
    expect(pdfFormatLatency(1200)).toBe('1,2 dtk');
    expect(pdfFormatLatency(0)).toBe('0,0 dtk');
    expect(pdfFormatLatency(12345)).toBe('12,3 dtk');
    expect(pdfFormatLatency(-1)).toBe('-');
    expect(pdfFormatLatency(Number.NaN)).toBe('-');

    expect(
      pdfTestResultView({
        ok: true,
        code: 'CONNECTED',
        message: 'Terhubung ke provider AI',
        latency_ms: 1200
      })
    ).toEqual({ tone: 'success', message: 'Terhubung ke provider AI (1,2 dtk).' });
    expect(
      pdfTestResultView({
        ok: true,
        code: 'CONNECTED',
        message: 'Koneksi ke provider berhasil.',
        latency_ms: 900,
        model_name: 'provider/model'
      })
    ).toEqual({
      tone: 'success',
      message: 'Koneksi ke provider berhasil (0,9 dtk) · provider/model.'
    });
    expect(
      pdfTestResultView({
        ok: true,
        code: 'CONNECTED',
        message: 'Model provider/model siap',
        latency_ms: 800,
        model_name: 'provider/model'
      }).message
    ).toBe('Model provider/model siap (0,8 dtk).');
    expect(
      pdfTestResultView({
        ok: true,
        code: 'CONNECTED',
        message: '  ',
        latency_ms: 1000
      })
    ).toEqual({ tone: 'success', message: 'Terhubung ke provider AI (1,0 dtk).' });

    expect(
      pdfTestResultView({
        ok: false,
        code: 'PROVIDER_AUTH_FAILED',
        message: 'API key ditolak provider.',
        latency_ms: 500
      })
    ).toEqual({ tone: 'error', message: 'API key ditolak provider.' });
    expect(
      pdfTestResultView({
        ok: false,
        code: 'PROVIDER_UNREACHABLE',
        message: '',
        latency_ms: 5000
      })
    ).toEqual({
      tone: 'error',
      message: 'Provider tidak dapat dihubungi. Periksa Base URL dan jaringan.'
    });
    expect(pdfTestFailureMessage('PROVIDER_MODEL_NOT_FOUND')).toContain('Model tidak ditemukan');
    expect(pdfTestFailureMessage('PROVIDER_RATE_LIMITED')).toContain('membatasi');
    expect(pdfTestFailureMessage('PROVIDER_UNAVAILABLE')).toContain('tidak tersedia');
    expect(pdfTestFailureMessage('PROVIDER_INVALID_RESPONSE')).toContain('tidak dikenali');
    expect(pdfTestFailureMessage('LAINNYA')).toContain('Tes koneksi gagal');
  });

  test('error 422 dan konflik provider diteruskan dengan details tetap utuh', async () => {
    const failure = new ApiError(422, 'VALIDATION_ERROR', 'Request tidak valid', [
      { field: 'base_url', message: 'Base URL harus berupa URL HTTPS absolut' }
    ]);
    const { client } = stubClient(() => {
      throw failure;
    });
    await expect(
      updatePdfToolSettings({ base_url: 'http://x.test', model_name: 'm' }, client)
    ).rejects.toBe(failure);
    expect(
      toApiError(409, { error: { code: 'PROVIDER_NOT_CONFIGURED', message: '' } }).code
    ).toBe('PROVIDER_NOT_CONFIGURED');
    expect(
      toApiError(409, { error: { code: 'PROVIDER_KEY_UNREADABLE', message: '' } }).code
    ).toBe('PROVIDER_KEY_UNREADABLE');
  });

  test('label status, sumber, catatan env, dan peringatan key', () => {
    expect(pdfSettingsStatusLabel({ configured: true })).toBe('AI siap');
    expect(pdfSettingsStatusLabel({ configured: false })).toBe('Belum diatur');
    expect(pdfSettingsSourceLabel('database')).toBe('Database');
    expect(pdfSettingsSourceLabel('env')).toBe('Environment server');
    expect(pdfSettingsSourceLabel('none')).toBe('Belum diatur');

    expect(pdfSettingsSourceNote({ source: 'env' })).toContain('menimpa');
    expect(pdfSettingsSourceNote({ source: 'database' })).toBe('');
    expect(pdfSettingsSourceNote({ source: 'none' })).toBe('');

    expect(
      pdfSettingsKeyWarning({
        source: 'database',
        api_key_set: false,
        configured: false,
        base_url: 'https://x.test/v1',
        model_name: 'm'
      })
    ).toContain('tidak dapat dibaca');
    expect(
      pdfSettingsKeyWarning({
        source: 'database',
        api_key_set: true,
        configured: true,
        base_url: 'https://x.test/v1',
        model_name: 'm'
      })
    ).toBe('');
    expect(
      pdfSettingsKeyWarning({
        source: 'env',
        api_key_set: false,
        configured: false,
        base_url: 'https://x.test/v1',
        model_name: 'm'
      })
    ).toContain('environment server');
    expect(
      pdfSettingsKeyWarning({
        source: 'none',
        api_key_set: false,
        configured: false,
        base_url: '',
        model_name: ''
      })
    ).toBe('');

    expect(pdfSettingsApiKeyHint({ api_key_set: true, source: 'database' })).toContain(
      'mempertahankan'
    );
    expect(pdfSettingsApiKeyHint({ api_key_set: true, source: 'env' })).toContain(
      'environment server'
    );
    expect(pdfSettingsApiKeyHint({ api_key_set: false, source: 'none' })).toContain('wajib diisi');
  });

  test('form pengaturan tidak pernah prefill API key', () => {
    expect(pdfSettingsForm(settings)).toEqual({
      base_url: 'https://vision.example.test/v1',
      model_name: 'provider/model',
      api_key: ''
    });
    expect(pdfSettingsForm(null)).toEqual({ base_url: '', model_name: '', api_key: '' });
  });

  test('validasi: api_key opsional bila sudah ada, wajib bila belum', () => {
    const base = {
      base_url: 'https://vision.example.test/v1/',
      model_name: 'provider/model',
      api_key: ''
    };
    expect(validatePdfSettingsForm(base, { api_key_set: true })).toEqual({
      valid: true,
      payload: {
        base_url: 'https://vision.example.test/v1/',
        model_name: 'provider/model'
      }
    });
    expect(
      validatePdfSettingsForm({ ...base, api_key: '  sk-new  ' }, { api_key_set: true })
    ).toEqual({
      valid: true,
      payload: {
        base_url: 'https://vision.example.test/v1/',
        model_name: 'provider/model',
        api_key: 'sk-new'
      }
    });
    expect(
      validatePdfSettingsForm({ ...base, api_key: '   ' }, { api_key_set: true })
    ).toEqual({
      valid: true,
      payload: {
        base_url: 'https://vision.example.test/v1/',
        model_name: 'provider/model'
      }
    });

    const required = validatePdfSettingsForm(base, { api_key_set: false });
    expect(required.valid).toBe(false);
    if (!required.valid) expect(required.errors.api_key).toBe('API key wajib diisi.');

    const noSettings = validatePdfSettingsForm(base, null);
    expect(noSettings.valid).toBe(false);
    if (!noSettings.valid) expect(noSettings.errors.api_key).toBe('API key wajib diisi.');

    expect(validatePdfSettingsForm({ ...base, api_key: 'sk' }, null).valid).toBe(true);
  });

  test('validasi menolak Base URL, Model, dan API key yang tidak valid', () => {
    const validate = (overrides: Partial<PdfSettingsFormValues>) =>
      validatePdfSettingsForm(
        {
          base_url: 'https://vision.example.test/v1',
          model_name: 'provider/model',
          api_key: 'sk',
          ...overrides
        },
        { api_key_set: true }
      );
    const cases: Array<[Partial<PdfSettingsFormValues>, 'base_url' | 'model_name' | 'api_key']> = [
      [{ base_url: '   ' }, 'base_url'],
      [{ base_url: 'http://vision.example.test/v1' }, 'base_url'],
      [{ base_url: '/v1' }, 'base_url'],
      [{ base_url: 'https://user:pass@vision.example.test/v1' }, 'base_url'],
      [{ base_url: 'https://vision.example.test/v1?a=b' }, 'base_url'],
      [{ base_url: 'https://vision.example.test/v1#frag' }, 'base_url'],
      [{ base_url: 'https://vision.example.test/v 1' }, 'base_url'],
      [{ base_url: `https://vision.example.test/${'a'.repeat(2050)}` }, 'base_url'],
      [{ base_url: 'https:///v1' }, 'base_url'],
      [{ model_name: ' \t ' }, 'model_name'],
      [{ model_name: 'm'.repeat(201) }, 'model_name'],
      [{ model_name: 'bad\u0000model' }, 'model_name'],
      [{ api_key: `k${'x'.repeat(4096)}` }, 'api_key'],
      [{ api_key: 'key\nwith-newline' }, 'api_key']
    ];
    for (const [overrides, field] of cases) {
      const result = validate(overrides);
      expect(result.valid).toBe(false);
      if (!result.valid) expect(result.errors[field]).toBeTruthy();
    }

    expect(
      validate({
        base_url: 'https://vision.example.test:8443/v1',
        model_name: 'é'.repeat(200),
        api_key: 'k'.repeat(4096)
      }).valid
    ).toBe(true);
  });

  test('error API dipetakan ke field form dan pesan umum', () => {
    const error = new ApiError(422, 'VALIDATION_ERROR', 'Request tidak valid', [
      {
        field: 'base_url',
        message: 'Base URL harus berupa URL HTTPS absolut tanpa kredensial, query, atau fragment'
      },
      {
        field: 'api_key',
        message: 'API key wajib diisi saat pertama kali menyimpan pengaturan'
      }
    ]);
    expect(pdfSettingsErrorDetails(error)).toEqual({
      formError: '',
      fieldErrors: {
        base_url: 'Base URL harus berupa URL HTTPS absolut tanpa kredensial, query, atau fragment',
        api_key: 'API key wajib diisi saat pertama kali menyimpan pengaturan'
      }
    });
    expect(
      pdfSettingsErrorDetails(
        new ApiError(422, 'VALIDATION_ERROR', 'Request tidak valid', [
          { field: 'body', message: 'x' }
        ])
      )
    ).toEqual({ formError: 'Request tidak valid', fieldErrors: {} });
    expect(pdfSettingsErrorDetails(new ApiError(503, 'PDF_TOOLS_UNAVAILABLE'))).toEqual({
      formError: 'Fitur Alat PDF sedang tidak tersedia.',
      fieldErrors: {}
    });
  });

  test('halaman Alat PDF memuat panel Pengaturan AI dan penanganan konflik provider', () => {
    const page = readFileSync('src/routes/(admin)/admin/tools/pdf/+page.svelte', 'utf8');
    expect(page).toContain("import AssessmentDialog from '#lib/admin/assessments/AssessmentDialog.svelte';");
    expect(page).toContain('<AssessmentDialog');
    expect(page).toContain('title="Pengaturan AI"');
    expect(page).toContain('eyebrow="Alat PDF"');
    expect(page).toContain('type="password"');
    expect(page).toContain('autocomplete="new-password"');
    expect(page).toContain('Sudah tersimpan, kosongkan untuk mempertahankan');
    expect(page).toContain('Belum ada API key');
    expect(page).toContain("'PROVIDER_NOT_CONFIGURED'");
    expect(page).toContain("'PROVIDER_KEY_UNREADABLE'");
    expect(page).toContain('void openSettingsDialog(uploadError)');
    expect(page).toContain('getPdfToolSettings');
    expect(page).toContain('updatePdfToolSettings');
    expect(page).toContain('testPdfToolSettings');
    expect(page).toContain('void testConnection()');
    expect(page).toContain("'Menguji...' : 'Tes koneksi'");
    expect(page).toContain('settingsTestResult');
    expect(page).toContain('pdfTestResultView(result)');
    expect(page).toContain("if (settingsTestResult) settingsTestResult = null;");
  });
});
