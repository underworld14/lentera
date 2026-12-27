import type { Attachment } from 'svelte/attachments';

// taskLists lets the learner tick the task list items of a lesson text.
// The server renders them disabled. The ticks stay in this browser, under
// the key of the lesson.
export function taskLists(key: string): Attachment<HTMLElement> {
    return (article) => {
        // The {@html} content updates in the same flush, so wait for it.
        let stop: (() => void) | undefined;
        let cancelled = false;
        queueMicrotask(() => {
            if (!cancelled) stop = setup(article, key);
        });
        return () => {
            cancelled = true;
            stop?.();
        };
    };
}

function setup(article: HTMLElement, key: string): (() => void) | undefined {
    const storageKey = `lentera:tasks:${key}`;
    const boxes = [...article.querySelectorAll<HTMLInputElement>('li input[type="checkbox"]')];
    if (!boxes.length) return;

    let saved: number[] | null = null;
    try {
        const stored = JSON.parse(localStorage.getItem(storageKey) ?? 'null');
        if (Array.isArray(stored)) saved = stored;
    } catch {
        saved = null;
    }
    boxes.forEach((box, i) => {
        box.disabled = false;
        if (saved) box.checked = saved.includes(i);
        box.setAttribute('aria-label', box.closest('li')?.textContent?.trim() || 'Task');
    });

    const save = () => {
        const ticked = boxes.flatMap((box, i) => (box.checked ? [i] : []));
        try {
            localStorage.setItem(storageKey, JSON.stringify(ticked));
        } catch {
            // Storage is blocked or full: the ticks stay until the page closes.
        }
    };
    article.addEventListener('change', save);
    return () => article.removeEventListener('change', save);
}
