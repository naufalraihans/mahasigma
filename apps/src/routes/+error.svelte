<script lang="ts">
  import { page } from '$app/state';
  import BrandMark from '#lib/shared/components/BrandMark.svelte';
  import SeoHead from '#lib/shared/components/SeoHead.svelte';

  const isNotFound = $derived(page.status === 404);
  const heading = $derived(isNotFound ? 'Halaman tidak ditemukan' : 'Terjadi kesalahan');
  const message = $derived(
    isNotFound
      ? 'Halaman yang kamu cari mungkin sudah dipindahkan atau tidak tersedia.'
      : (page.error?.message ?? 'Silakan coba beberapa saat lagi.')
  );
</script>

<SeoHead title={`${page.status}: ${heading} | Mahasigma`} description={message} />

<main class="container-custom flex min-h-screen flex-col items-center justify-center py-20 text-center">
  <div class="mb-8">
    <BrandMark
      variant="full"
      height={48}
      href="/"
      linkLabel="Beranda Mahasigma"
      loading="eager"
      class="h-12 w-auto"
    />
  </div>
  <p class="text-label text-muted-foreground">Galat {page.status}</p>
  <h1 class="mt-3 text-4xl font-bold tracking-tight lg:text-6xl">{heading}</h1>
  <p class="mt-4 max-w-lg text-lg leading-relaxed text-muted-foreground">{message}</p>
  <a
    href="/"
    class="mt-8 inline-flex min-h-11 items-center justify-center rounded-full bg-primary px-6 py-3 font-medium text-primary-foreground transition-colors duration-200 hover:bg-primary-hover focus-visible:outline-2 focus-visible:outline-offset-2"
  >
    Kembali ke beranda
  </a>
</main>
