<script lang="ts">
  import type { OrderSummary } from '#lib/api/types.ts';
  import { formatRupiah } from '#lib/shared/format/currency.ts';
  import { formatDateTimeWIB } from '#lib/shared/format/date.ts';
  import OrderStatusBadge from './OrderStatusBadge.svelte';

  interface Props {
    orders: OrderSummary[];
    activeOrderId: number | null;
    onSelect: (orderId: number) => void;
  }

  let { orders, activeOrderId, onSelect }: Props = $props();
</script>

<div class="overflow-x-auto rounded-2xl border border-border bg-card">
  <table class="w-full min-w-[720px] text-left text-sm">
    <caption class="sr-only">Daftar transaksi paket tryout</caption>
    <thead class="bg-surface/70 text-xs uppercase tracking-[0.08em] text-muted-foreground">
      <tr>
        <th scope="col" class="px-4 py-3 font-medium">Kode order</th>
        <th scope="col" class="px-4 py-3 font-medium">Paket</th>
        <th scope="col" class="px-4 py-3 font-medium">Nominal</th>
        <th scope="col" class="px-4 py-3 font-medium">Status</th>
        <th scope="col" class="px-4 py-3 font-medium">Dibuat</th>
        <th scope="col" class="px-4 py-3 text-right font-medium">Aksi</th>
      </tr>
    </thead>
    <tbody class="divide-y divide-border">
      {#each orders as order (order.id)}
        {@const active = activeOrderId === order.id}
        <tr class={active ? 'bg-surface/60' : undefined}>
          <td class="px-4 py-3">
            <span class="break-all font-semibold text-foreground">{order.order_code}</span>
          </td>
          <td class="max-w-[14rem] px-4 py-3">
            <span class="break-words text-foreground">{order.package.name}</span>
          </td>
          <td class="whitespace-nowrap px-4 py-3 font-semibold tabular-nums text-foreground">
            {formatRupiah(order.amount)}
          </td>
          <td class="px-4 py-3">
            <OrderStatusBadge status={order.status} />
          </td>
          <td class="whitespace-nowrap px-4 py-3 text-muted-foreground">
            <time datetime={order.created_at}>{formatDateTimeWIB(order.created_at)}</time>
          </td>
          <td class="px-4 py-3 text-right">
            <button
              type="button"
              aria-label={`Lihat detail order ${order.order_code}`}
              aria-pressed={active}
              class="inline-flex min-h-11 items-center justify-center rounded-full border border-input bg-card px-4 py-2 text-sm font-medium text-foreground transition-colors duration-200 hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              onclick={() => onSelect(order.id)}
            >
              Lihat detail
            </button>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
</div>
