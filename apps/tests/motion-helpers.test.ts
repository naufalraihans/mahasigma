import { afterEach, describe, expect, test } from 'bun:test';
import { revealOnView } from '#lib/shared/motion/in-view.ts';
import {
  onReducedMotionChange,
  prefersReducedMotion
} from '#lib/shared/motion/reduced-motion.ts';
import {
  DELAY,
  DURATION,
  EASE_CROSSFADE,
  EASE_MAIN,
  REVEAL
} from '#lib/shared/motion/transitions.ts';

const originalWindow = (globalThis as { window?: unknown }).window;

afterEach(() => {
  (globalThis as { window?: unknown }).window = originalWindow;
});

function mockWindow(matchesReducedMotion: boolean) {
  const listeners = new Set<(event: MediaQueryListEvent) => void>();
  const query = {
    matches: matchesReducedMotion,
    media: '(prefers-reduced-motion: reduce)',
    addEventListener: (_type: string, listener: (event: MediaQueryListEvent) => void) => {
      listeners.add(listener);
    },
    removeEventListener: (_type: string, listener: (event: MediaQueryListEvent) => void) => {
      listeners.delete(listener);
    }
  };

  (globalThis as { window?: unknown }).window = {
    matchMedia: () => query
  };

  return {
    emit(matches: boolean) {
      for (const listener of listeners) {
        listener({ matches } as MediaQueryListEvent);
      }
    },
    listeners
  };
}

describe('motion transitions', () => {
  test('easing dan durasi mengikuti design.md', () => {
    expect(EASE_MAIN).toEqual([0.21, 0.47, 0.32, 0.98]);
    expect(EASE_CROSSFADE).toBe('easeInOut');
    expect(DURATION.reveal).toBe(0.6);
    expect(DURATION.crossfade).toBe(0.4);
    expect(DURATION.heroZoom).toBe(1.2);
    expect(DELAY.char).toBe(0.03);
    expect(DELAY.heroLine1).toBe(0.5);
    expect(DELAY.heroLine2).toBe(1.1);
    expect(DELAY.stagger).toBe(0.3);
    expect(REVEAL.y).toBe(4);
    expect(REVEAL.margin).toBe('-100px');
    expect(REVEAL.once).toBe(true);
  });
});

describe('reduced motion helpers', () => {
  test('SSR-safe saat window tidak tersedia', () => {
    (globalThis as { window?: unknown }).window = undefined;
    expect(prefersReducedMotion()).toBe(false);
    const unsubscribe = onReducedMotionChange(() => {});
    expect(typeof unsubscribe).toBe('function');
    unsubscribe();
  });

  test('membaca matchMedia dan meneruskan perubahan preferensi', () => {
    const mock = mockWindow(true);
    expect(prefersReducedMotion()).toBe(true);

    const seen: boolean[] = [];
    const unsubscribe = onReducedMotionChange((reduced) => seen.push(reduced));
    mock.emit(false);
    mock.emit(true);
    expect(seen).toEqual([false, true]);

    unsubscribe();
    expect(mock.listeners.size).toBe(0);
  });

  test('revealOnView tidak memasang observer saat reduced motion aktif', () => {
    mockWindow(true);
    const classes = new Set<string>();
    const element = {
      classList: {
        add: (name: string) => classes.add(name),
        remove: (name: string) => classes.delete(name)
      }
    } as unknown as Element;

    let revealed = 0;
    const cleanup = revealOnView(element, {
      className: 'is-visible',
      onReveal: () => {
        revealed += 1;
      }
    });

    expect(classes.has('is-visible')).toBe(true);
    expect(revealed).toBe(1);
    expect(typeof cleanup).toBe('function');
    cleanup();
  });
});
