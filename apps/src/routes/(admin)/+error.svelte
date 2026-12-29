<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { ShieldAlert } from 'lucide-svelte';

  const status = $derived(page.status);
  const title = $derived(status === 403 ? 'Akses admin ditolak' : status === 404 ? 'Data tidak ditemukan' : 'Halaman admin bermasalah');
  const message = $derived(
    status === 403
      ? 'Akun ini tidak memiliki izin untuk membuka area admin.'
      : status === 404
        ? 'Halaman atau data yang diminta tidak tersedia.'
        : 'Terjadi kendala saat membuka halaman. Silakan coba lagi.'
  );
</script>

<main class="grid min-h-screen place-items-center px-5 py-12">
  <section class="w-full max-w-lg rounded-3xl border border-border bg-card p-7 text-center shadow-card sm:p-10">
    <span class="mx-auto grid size-14 place-items-center rounded-2xl bg-destructive/10 text-destructive">
      <ShieldAlert size={25} aria-hidden="true" />
    </span>
    <p class="mt-6 text-xs font-bold uppercase tracking-[0.16em] text-muted-foreground">Admin Mahasigma · {status}</p>
    <h1 class="mt-2 text-2xl font-bold tracking-tight sm:text-3xl">{title}</h1>
    <p class="mt-3 leading-relaxed text-muted-foreground">{message}</p>
    <button
      type="button"
      onclick={() => goto('/admin')}
      class="mt-7 inline-flex min-h-11 items-center justify-center rounded-xl bg-primary px-5 font-semibold text-primary-foreground hover:bg-primary-hover"
    >
      Kembali ke ringkasan
    </button>
  </section>
</main>
