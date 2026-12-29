import { animate, inView, stagger } from 'motion';
import { prefersReducedMotion } from '#lib/shared/motion/reduced-motion.ts';
import { EASE_MAIN, STAGGER } from '#lib/shared/motion/transitions.ts';

type InViewOptions = NonNullable<Parameters<typeof inView>[2]>;
type AnimationControls = ReturnType<typeof animate>;

export interface RevealStaggerOptions {
  staggerStep?: number;
  duration?: number;
  y?: number;
  extraDelayStep?: number;
  margin?: InViewOptions['margin'];
  amount?: InViewOptions['amount'];
}

/**
 * Stagger anak saat container pertama kali masuk viewport (sekali).
 * Delay tiap anak: stagger(staggerStep) + index * extraDelayStep.
 * Saat reduced motion aktif, anak dibiarkan terlihat tanpa animasi.
 */
export function revealStagger(
  container: Element,
  items: Element[],
  options: RevealStaggerOptions = {}
): () => void {
  const elements = items.filter((item): item is HTMLElement => item instanceof HTMLElement);
  if (prefersReducedMotion() || elements.length === 0) return () => {};

  const {
    staggerStep = STAGGER.parent,
    duration = STAGGER.childDuration,
    y = STAGGER.childY,
    extraDelayStep = STAGGER.childDelayStep,
    margin = '-100px',
    amount = 'some'
  } = options;

  for (const el of elements) {
    el.style.opacity = '0';
    el.style.transform = `translateY(${y}px)`;
  }

  const controls: AnimationControls[] = [];
  const staggerDelay = stagger(staggerStep);
  let stopObserver: (() => void) | undefined;
  let started = false;

  stopObserver = inView(
    container,
    (_target, entry) => {
      if (!entry?.isIntersecting || started) return;
      started = true;
      const total = elements.length;
      elements.forEach((el, index) => {
        const delay = staggerDelay(index, total) + index * extraDelayStep;
        controls.push(
          animate(el, { opacity: [0, 1], y: [y, 0] }, { duration, delay, ease: [...EASE_MAIN] })
        );
      });
      stopObserver?.();
    },
    { margin, amount }
  );

  return () => {
    stopObserver?.();
    for (const control of controls) control.stop();
  };
}
