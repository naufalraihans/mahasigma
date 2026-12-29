import { get, post, type ApiClient, type Page } from '#lib/api/client.ts';
import type {
  Order,
  OrderDetail,
  OrderPackageRef,
  OrderStatus,
  OrderSummary
} from '#lib/api/types.ts';

export type {
  Order,
  OrderDetail,
  OrderPackageRef,
  OrderStatus,
  OrderSummary
} from '#lib/api/types.ts';

export type OrderListParams = {
  page?: number;
  per_page?: number;
};

/**
 * POST /v1/user/orders - buat (201) atau pakai ulang (200) order pending milik user.
 * Hanya dipanggil dari browser (cookie session via `credentials: 'include'`).
 * Respons 200 dan 201 sama-sama bertipe `Order` dengan `payment_url` opsional.
 */
export function createOrder(packageId: number, client?: ApiClient): Promise<Order> {
  const body = { package_id: packageId };
  return client
    ? client.post<Order>('/v1/user/orders', body)
    : post<Order>('/v1/user/orders', body);
}

/** GET /v1/user/orders - list order milik user (paginasi, tanpa payment_token/payment_url). */
export function listOrders(
  params: OrderListParams = {},
  client?: ApiClient
): Promise<Page<OrderSummary>> {
  const opt = { query: { page: params.page, per_page: params.per_page } };
  return client
    ? client.get<Page<OrderSummary>>('/v1/user/orders', opt)
    : get<Page<OrderSummary>>('/v1/user/orders', opt);
}

/** GET /v1/user/orders/{order_id} - detail order + entitlement; `order_id` numerik. */
export function getOrder(
  orderId: number,
  client?: ApiClient,
  signal?: AbortSignal
): Promise<OrderDetail> {
  const path = `/v1/user/orders/${encodeURIComponent(String(orderId))}`;
  return client
    ? client.get<OrderDetail>(path, { signal })
    : get<OrderDetail>(path, { signal });
}

/** POST /v1/user/orders/{order_id}/sync - cek status pembayaran ke DOKU (throttle 60 detik). */
export function syncOrder(
  orderId: number,
  client?: ApiClient,
  signal?: AbortSignal
): Promise<OrderDetail> {
  const path = `/v1/user/orders/${encodeURIComponent(String(orderId))}/sync`;
  return client
    ? client.post<OrderDetail>(path, undefined, { signal })
    : post<OrderDetail>(path, undefined, { signal });
}
