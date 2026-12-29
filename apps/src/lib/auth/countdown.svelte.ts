export const RATE_LIMIT_COOLDOWN_SECONDS = 60;

/**
 * Hitung mundur cooldown rate-limit (429). Timer dibersihkan saat komponen pemanggil unmount.
 * Dipanggil di inisialisasi komponen karena memakai runes `$state` dan `$effect`.
 */
export function createRateLimitCountdown(seconds = RATE_LIMIT_COOLDOWN_SECONDS) {
  let remaining = $state(0);
  let timer: ReturnType<typeof setInterval> | null = null;

  function stop(): void {
    if (timer !== null) {
      clearInterval(timer);
      timer = null;
    }
  }

  function start(duration = seconds): void {
    stop();
    remaining = Math.max(1, Math.ceil(duration));
    timer = setInterval(() => {
      remaining = Math.max(0, remaining - 1);
      if (remaining === 0) stop();
    }, 1000);
  }

  $effect(() => {
    return () => stop();
  });

  return {
    get remaining(): number {
      return remaining;
    },
    get active(): boolean {
      return remaining > 0;
    },
    start,
    stop
  };
}

export type RateLimitCountdown = ReturnType<typeof createRateLimitCountdown>;
