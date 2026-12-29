import { animate, drag, motionValue } from 'motion';
import { prefersReducedMotion } from '#lib/shared/motion/reduced-motion.ts';
import { EASE_MAIN } from '#lib/shared/motion/transitions.ts';

export interface AttachDragXOptions {
  elastic?: number;
  onStart?: () => void;
  /** Dipanggil saat besar overflow horizontal berubah (0 = tidak ada overflow). */
  onOverflowChange?: (overflow: number) => void;
  /** true saat drag transform aktif; false saat viewport memakai scroll native (reduced motion / tanpa overflow). */
  onDragModeChange?: (active: boolean) => void;
}

/** Langkah keyboard setara satu kartu: w-80 (320px) + gap-8 (32px). */
const KEY_STEP = 352;

/**
 * Drag horizontal pada track selebar kontennya, tanpa mencampur scroll container
 * native dengan transform (keduanya tidak saling bentrok).
 *
 * Satu motion value `x` menggerakkan transform track: drag pointer (dengan momentum
 * dan elastic) maupun navigasi keyboard (ArrowLeft/ArrowRight/Home/End). Overflow
 * diukur ulang lewat ResizeObserver; drag hanya terpasang saat track benar-benar
 * overflow. Saat reduced motion aktif, drag tidak dipasang sama sekali dan pemanggil
 * menampilkan viewport sebagai scroll container native.
 */
export function attachDragX(
  track: HTMLElement,
  viewport: HTMLElement,
  options: AttachDragXOptions = {}
): () => void {
  const reduced = prefersReducedMotion();
  const x = motionValue(0);

  let stopDrag: (() => void) | undefined;
  let lastMax = -1;
  let lastReported = -1;
  let keyListenerAttached = false;

  const applyX = (value: number) => {
    track.style.transform = `translate3d(${value}px, 0, 0)`;
  };
  const stopX = x.on('change', applyX);

  const goTo = (target: number) => {
    const clamped = Math.min(0, Math.max(-lastMax, target));
    x.stop();
    animate(x, clamped, { duration: 0.45, ease: [...EASE_MAIN] });
  };

  const onKeyDown = (event: KeyboardEvent) => {
    if (lastMax <= 0) return;
    const current = x.get();
    let next: number | null = null;
    if (event.key === 'ArrowLeft') next = current + KEY_STEP;
    else if (event.key === 'ArrowRight') next = current - KEY_STEP;
    else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = -lastMax;
    if (next === null) return;

    event.preventDefault();
    goTo(next);
  };

  const detach = () => {
    stopDrag?.();
    stopDrag = undefined;
    if (keyListenerAttached) {
      viewport.removeEventListener('keydown', onKeyDown);
      keyListenerAttached = false;
    }
  };

  const resetX = () => {
    x.stop();
    x.set(0);
  };

  const measure = () => {
    const max = Math.max(0, track.scrollWidth - viewport.clientWidth);
    if (max !== lastReported) {
      lastReported = max;
      options.onOverflowChange?.(max);
    }
    if (max === lastMax) return;

    lastMax = max;
    const canDrag = max > 0 && !reduced;

    if (!canDrag) {
      detach();
      resetX();
      options.onDragModeChange?.(false);
      return;
    }

    stopDrag?.();
    stopDrag = undefined;
    x.set(Math.min(0, Math.max(-max, x.get())));
    options.onDragModeChange?.(true);

    if (!keyListenerAttached) {
      viewport.addEventListener('keydown', onKeyDown);
      keyListenerAttached = true;
    }

    stopDrag = drag(track, {
      axis: 'x',
      x,
      constraints: { left: -max, right: 0 },
      elastic: options.elastic ?? 0.1,
      momentum: true,
      onStart: () => {
        x.stop();
        options.onStart?.();
      }
    });
  };

  measure();

  const resizeObserver = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(measure) : null;
  resizeObserver?.observe(viewport);
  resizeObserver?.observe(track);
  window.addEventListener('resize', measure, { passive: true });

  return () => {
    resizeObserver?.disconnect();
    window.removeEventListener('resize', measure);
    detach();
    stopX();
    x.stop();
    track.style.transform = '';
  };
}
