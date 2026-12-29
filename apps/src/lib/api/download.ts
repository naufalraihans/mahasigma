import { ApiError, toApiError } from '#lib/api/errors.ts';

export type DownloadQuery = Record<string, string | number | boolean | undefined | null>;

export type BlobDownloadTransport = {
  baseUrl: string;
  fetchFn: (input: string, init?: RequestInit) => Promise<Response>;
  credentials?: RequestCredentials;
  /** Sama seperti request JSON: kosongkan Origin untuk panggilan server-ke-server. */
  stripOrigin?: boolean;
  onUnauthorized?: (path: string) => void;
  onAuthorized?: () => void;
  retryDelayMs?: number;
};

export type BlobDownloadOptions = {
  query?: DownloadQuery;
  signal?: AbortSignal;
  timeoutMs?: number;
};

export const DOWNLOAD_TIMEOUT_MS = 60_000;

const RETRY_DELAY_MS = 400;
const RETRYABLE_STATUS = new Set([502, 503, 504]);

export function buildDownloadUrl(
  baseUrl: string,
  path: string,
  query?: DownloadQuery
): string {
  const normalizedBase = baseUrl.replace(/\/+$/u, '');
  const normalizedPath = path.startsWith('/') ? path : `/${path}`;
  const url = new URL(`${normalizedBase}${normalizedPath}`);
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value === undefined || value === null || value === '') continue;
      url.searchParams.set(key, String(value));
    }
  }
  return url.toString();
}

async function fetchBlobOnce(
  path: string,
  transport: BlobDownloadTransport,
  opt: BlobDownloadOptions,
  timeoutMs: number
): Promise<Blob> {
  const headers: Record<string, string> = { Accept: '*/*' };
  if (transport.stripOrigin) headers['Origin'] = '';

  const timeoutSignal = AbortSignal.timeout(timeoutMs);
  const signal = opt.signal ? AbortSignal.any([opt.signal, timeoutSignal]) : timeoutSignal;
  const init: RequestInit = { method: 'GET', headers, signal };
  if (transport.credentials) init.credentials = transport.credentials;

  let res: Response;
  try {
    res = await transport.fetchFn(buildDownloadUrl(transport.baseUrl, path, opt.query), init);
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR');
  }

  if (!res.ok) {
    const text = await res.text().catch(() => '');
    let payload: unknown;
    if (text) {
      try {
        payload = JSON.parse(text);
      } catch {
        payload = undefined;
      }
    }
    if (res.status === 401) transport.onUnauthorized?.(path);
    throw toApiError(res.status, payload);
  }

  transport.onAuthorized?.();
  try {
    return await res.blob();
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR');
  }
}

/**
 * GET biner terautentikasi (ZIP impor atau aset gambar privat) sebagai Blob.
 * Retry sekali untuk kegagalan jaringan/502/503/504, sama seperti request JSON.
 */
export async function fetchBlob(
  path: string,
  transport: BlobDownloadTransport,
  opt: BlobDownloadOptions = {}
): Promise<Blob> {
  const timeoutMs = opt.timeoutMs ?? DOWNLOAD_TIMEOUT_MS;
  const retryDelayMs = transport.retryDelayMs ?? RETRY_DELAY_MS;
  let attempt = 0;

  while (true) {
    try {
      return await fetchBlobOnce(path, transport, opt, timeoutMs);
    } catch (error) {
      const retryable =
        error instanceof ApiError &&
        (error.code === 'NETWORK_ERROR' || RETRYABLE_STATUS.has(error.status));
      if (attempt >= 1 || !retryable || opt.signal?.aborted) throw error;
      attempt += 1;
      await new Promise<void>((resolve) => setTimeout(resolve, retryDelayMs));
    }
  }
}
