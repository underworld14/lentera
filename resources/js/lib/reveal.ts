// reveal scrolls to an element that is below the screen, or almost below it. On a phone the panels are
// under each other, so a student does not see that a panel at the bottom changed.
export function reveal(element: HTMLElement | null): void {
    if (!element || element.getBoundingClientRect().top < window.innerHeight * 0.7) return;
    const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    element.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'start' });
}
