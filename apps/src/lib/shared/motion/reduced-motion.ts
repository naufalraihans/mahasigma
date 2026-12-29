/**
 * SSR-safe check for the user's reduced-motion preference.
 * When true, motion helpers must not attach scroll/inView/drag at all.
 */
export function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return false;
  }

  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

/** Subscribe to changes of the reduced-motion preference. Returns an unsubscribe function. */
export function onReducedMotionChange(callback: (reduced: boolean) => void): () => void {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return () => {};
  }

  const query = window.matchMedia('(prefers-reduced-motion: reduce)');
  const handleChange = (event: MediaQueryListEvent) => callback(event.matches);

  query.addEventListener('change', handleChange);
  return () => query.removeEventListener('change', handleChange);
}
