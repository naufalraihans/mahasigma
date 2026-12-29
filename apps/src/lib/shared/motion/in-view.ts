import { inView } from 'motion';
import { prefersReducedMotion } from '#lib/shared/motion/reduced-motion.ts';

type InViewOptions = NonNullable<Parameters<typeof inView>[2]>;

export type RevealCleanup = () => void;

export interface RevealOnViewOptions {
  /** Root margin passed to inView; default '-100px' from design.md. */
  margin?: InViewOptions['margin'];
  amount?: InViewOptions['amount'];
  root?: InViewOptions['root'];
  /** Class yang ditambahkan saat elemen masuk viewport. Default 'is-visible'. */
  className?: string;
  /** Default true: observer dilepas setelah elemen pertama kali terlihat. */
  once?: boolean;
  onReveal?: (element: Element, entry?: IntersectionObserverEntry) => void;
}

/**
 * Pasang animasi masuk viewport pada elemen. State awal diatur CSS
 * (`[data-reveal] { opacity: 0; transform: translateY(4px) }`), helper ini
 * hanya menambahkan class saat elemen terlihat.
 *
 * prefers-reduced-motion: inView tidak dipasang sama sekali; class langsung
 * ditambahkan supaya konten tetap terlihat tanpa gerakan.
 */
export function revealOnView(element: Element, options: RevealOnViewOptions = {}): RevealCleanup {
  const {
    margin = '-100px',
    amount = 'some',
    root,
    className = 'is-visible',
    once = true,
    onReveal
  } = options;

  if (prefersReducedMotion()) {
    element.classList.add(className);
    onReveal?.(element);
    return () => {};
  }

  return inView(
    element,
    (target, entry) => {
      target.classList.add(className);
      onReveal?.(target, entry);

      if (!once) {
        return () => {
          target.classList.remove(className);
        };
      }
    },
    { margin, amount, root }
  );
}

/** Attachment siap pakai: `{@attach reveal()}` atau `{@attach reveal({ margin: '-80px' })}`. */
export function reveal(options?: RevealOnViewOptions): (element: Element) => RevealCleanup {
  return (element) => revealOnView(element, options);
}
