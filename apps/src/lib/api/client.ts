import { API_BASE_URL } from '#lib/api/env.ts';
import { fetchBlob, type BlobDownloadTransport } from '#lib/api/download.ts';
import { ApiError, toApiError } from '#lib/api/errors.ts';

export type Query = Record<string, string | number | boolean | undefined | null>;

export type RequestOptions = {
  query?: Query;
  body?: unknown;
  signal?: AbortSignal;
  timeoutMs?: number;
};

export type PageMeta = {
  page: number;
  per_page: number;
  total: number;
  total_pages: number;
};

export type Page<T> = { data: T[]; meta: PageMeta };

type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;
type Transport = {
  fetchFn: FetchLike;
  credentials?: RequestCredentials;
  /**
   * Fetch SvelteKit otomatis menambahkan Origin untuk request cross-origin,
   * padahal SSR adalah panggilan server-ke-server tanpa CORS. Header Origin
   * kosong mencegah SvelteKit menimpanya dan backend menganggapnya tanpa Origin.
   */
  stripOrigin?: boolean;
};

export interface ApiClient {
  get<T>(path: string, opt?: RequestOptions): Promise<T>;
  post<T>(path: string, body?: unknown, opt?: RequestOptions): Promise<T>;
  patch<T>(path: string, body?: unknown, opt?: RequestOptions): Promise<T>;
  put<T>(path: string, body?: unknown, opt?: RequestOptions): Promise<T>;
  del<T = void>(path: string, opt?: RequestOptions): Promise<T>;
  upload<T>(path: string, form: FormData, opt?: RequestOptions): Promise<T>;
  /** GET biner terautentikasi (mis. ZIP impor atau aset privat) tanpa parsing JSON. */
  download(path: string, opt?: RequestOptions): Promise<Blob>;
}

const TIMEOUT = { get: 10_000, mutation: 15_000, upload: 30_000 } as const;
const RETRY_DELAY_MS = 400;
const RETRYABLE_STATUS = new Set([502, 503, 504]);
const UNAUTHORIZED_EXEMPT = new Set(['/v1/auth/login', '/v1/auth/me', '/v1/auth/logout']);

let unauthorizedHandler: (() => void) | null = null;
let unauthorizedHandled = false;

export function setUnauthorizedHandler(fn: (() => void) | null): void {
  unauthorizedHandler = fn;
  if (!fn) unauthorizedHandled = false;
}

function notifyUnauthorized(path: string): void {
  if (UNAUTHORIZED_EXEMPT.has(path)) return;
  if (!unauthorizedHandler || unauthorizedHandled) return;
  unauthorizedHandled = true;
  unauthorizedHandler();
}

function buildUrl(path: string, query?: Query): string {
  const normalizedPath = path.startsWith('/') ? path : `/${path}`;
  const url = new URL(`${API_BASE_URL}${normalizedPath}`);
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value === undefined || value === null || value === '') continue;
      url.searchParams.set(key, String(value));
    }
  }
  return url.toString();
}

function requestSignal(opt: RequestOptions, timeoutMs: number): AbortSignal {
  const timeoutSignal = AbortSignal.timeout(timeoutMs);
  return opt.signal ? AbortSignal.any([opt.signal, timeoutSignal]) : timeoutSignal;
}

async function requestOnce<T>(
  method: string,
  path: string,
  opt: RequestOptions,
  transport: Transport,
  timeoutMs: number
): Promise<T> {
  const isForm = typeof FormData !== 'undefined' && opt.body instanceof FormData;
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (opt.body !== undefined && !isForm) headers['Content-Type'] = 'application/json';
  if (transport.stripOrigin) headers['Origin'] = '';

  const init: RequestInit = { method, headers, signal: requestSignal(opt, timeoutMs) };
  if (transport.credentials) init.credentials = transport.credentials;
  if (opt.body !== undefined) {
    init.body =
      isForm || typeof opt.body === 'string' ? (opt.body as BodyInit) : JSON.stringify(opt.body);
  }

  let res: Response;
  try {
    res = await transport.fetchFn(buildUrl(path, opt.query), init);
  } catch {
    throw new ApiError(0, 'NETWORK_ERROR');
  }

  if (res.status === 204) {
    unauthorizedHandled = false;
    return undefined as T;
  }

  const text = await res.text().catch(() => '');
  let payload: unknown;
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = undefined;
    }
  }

  if (!res.ok) {
    if (res.status === 401) notifyUnauthorized(path);
    throw toApiError(res.status, payload);
  }

  unauthorizedHandled = false;
  return payload as T;
}

async function request<T>(
  method: string,
  path: string,
  opt: RequestOptions,
  transport: Transport,
  defaultTimeout: number
): Promise<T> {
  const timeoutMs = opt.timeoutMs ?? defaultTimeout;
  let attempt = 0;

  while (true) {
    try {
      return await requestOnce<T>(method, path, opt, transport, timeoutMs);
    } catch (error) {
      const retryable =
        error instanceof ApiError &&
        (error.code === 'NETWORK_ERROR' || RETRYABLE_STATUS.has(error.status));
      if (method !== 'GET' || attempt >= 1 || !retryable || opt.signal?.aborted) throw error;
      attempt += 1;
      await new Promise<void>((resolve) => setTimeout(resolve, RETRY_DELAY_MS));
    }
  }
}

function createDownload(transport: Transport): (path: string, opt?: RequestOptions) => Promise<Blob> {
  const downloadTransport: BlobDownloadTransport = {
    baseUrl: API_BASE_URL,
    fetchFn: transport.fetchFn,
    credentials: transport.credentials,
    stripOrigin: transport.stripOrigin,
    onUnauthorized: notifyUnauthorized,
    onAuthorized: () => {
      unauthorizedHandled = false;
    }
  };
  return (path, opt = {}) =>
    fetchBlob(path, downloadTransport, {
      query: opt.query,
      signal: opt.signal,
      timeoutMs: opt.timeoutMs
    });
}

function createClient(transport: Transport): ApiClient {
  const download = createDownload(transport);
  return {
    get: <T>(path: string, opt: RequestOptions = {}) =>
      request<T>('GET', path, opt, transport, TIMEOUT.get),
    post: <T>(path: string, body?: unknown, opt: RequestOptions = {}) =>
      request<T>('POST', path, { ...opt, body }, transport, TIMEOUT.mutation),
    patch: <T>(path: string, body?: unknown, opt: RequestOptions = {}) =>
      request<T>('PATCH', path, { ...opt, body }, transport, TIMEOUT.mutation),
    put: <T>(path: string, body?: unknown, opt: RequestOptions = {}) =>
      request<T>('PUT', path, { ...opt, body }, transport, TIMEOUT.mutation),
    del: <T = void>(path: string, opt: RequestOptions = {}) =>
      request<T>('DELETE', path, opt, transport, TIMEOUT.mutation),
    upload: <T>(path: string, form: FormData, opt: RequestOptions = {}) =>
      request<T>('POST', path, { ...opt, body: form }, transport, TIMEOUT.upload),
    download
  };
}

const browserClient = createClient({
  fetchFn: (input, init) => fetch(input, init),
  credentials: 'include'
});

/** Adapter server untuk load SSR public: memakai fetch milik load, tanpa cookie. */
export function apiServer(fetchFn: FetchLike): ApiClient {
  return createClient({ fetchFn, stripOrigin: true });
}

export const get = browserClient.get;
export const post = browserClient.post;
export const patch = browserClient.patch;
export const put = browserClient.put;
export const del = browserClient.del;
export const upload = browserClient.upload;
export const download = browserClient.download;
