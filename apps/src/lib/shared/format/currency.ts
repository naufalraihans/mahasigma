/** Format nominal integer rupiah untuk tampilan UI. Nilai <= 0 / tidak valid menjadi "Gratis". */
export function formatRupiah(amount: number): string {
  if (!Number.isFinite(amount) || amount <= 0) return 'Gratis';
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    maximumFractionDigits: 0
  }).format(amount);
}
