import { scroll } from 'motion';
import { prefersReducedMotion } from '#lib/shared/motion/reduced-motion.ts';

type ScrollOptions = NonNullable<Parameters<typeof scroll>[1]>;
export type ScrollOffset = NonNullable<ScrollOptions['offset']>;

export interface TrackScrollOptions {
  offset?: ScrollOffset;
  target?: Element;
}

const DEFAULT_OFFSET: ScrollOffset = ['start start', 'end start'];

/**
 * Lacak progress scroll (0..1) untuk elemen target dan panggil callback.
 * No-op saat prefers-reduced-motion aktif; mengembalikan cleanup untuk {@attach}.
 */
export function trackScroll(
  element: Element,
  onProgress: (progress: number) => void,
  options: TrackScrollOptions = {}
): () => void {
  if (prefersReducedMotion()) return () => {};

  const { offset = DEFAULT_OFFSET, target } = options;
  return scroll((progress) => onProgress(progress), { target: target ?? element, offset });
}
