/**
 * Nilai motion standar dari design.md. Jangan menambah easing baru;
 * pakai EASE_MAIN atau EASE_CROSSFADE.
 */

/** ease-main: cubic-bezier(0.21, 0.47, 0.32, 0.98), array angka untuk motion. */
export const EASE_MAIN = [0.21, 0.47, 0.32, 0.98] as const;

/** ease-crossfade untuk pergantian latar Materials. */
export const EASE_CROSSFADE = 'easeInOut' as const;

export const DURATION = {
  crossfade: 0.4,
  reveal: 0.6,
  headerEnter: 0.6,
  heroZoom: 1.2,
  char: 0.5,
  child: 0.8,
  hover: 0.2,
  markSwap: 0.3,
  materialText: 0.3
} as const;

export const DELAY = {
  char: 0.03,
  heroLine1: 0.5,
  heroLine2: 1.1,
  stagger: 0.3,
  footerGroup: 0.1,
  footerBottom: 0.3
} as const;

export const REVEAL = {
  y: 4,
  duration: DURATION.reveal,
  ease: EASE_MAIN,
  once: true,
  margin: '-100px'
} as const;

export const REVEAL_TRANSITION = {
  duration: REVEAL.duration,
  ease: REVEAL.ease
} as const;

export const HEADER_ENTER = {
  fromY: -100,
  toY: 0,
  duration: DURATION.headerEnter,
  ease: EASE_MAIN
} as const;

export const HERO = {
  scrollOffset: ['start start', 'end start'] as const,
  imageScale: [1.05, 0.95] as const,
  imageY: [0, -50] as const,
  contentY: [0, 100] as const,
  contentFadeUntil: 0.5,
  introScale: [1.05, 1] as const,
  introDuration: DURATION.heroZoom,
  ease: EASE_MAIN
} as const;

export const STAGGER = {
  parent: DELAY.stagger,
  childDuration: DURATION.child,
  childY: 30,
  childDelayStep: 0.1,
  ease: EASE_MAIN
} as const;
