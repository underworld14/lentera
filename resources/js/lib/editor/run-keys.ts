import { keymap } from '@codemirror/view';

// CodeMirror reads Mod as Cmd on a Mac and as Ctrl on other systems.
const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent);

// The shortcuts of Run and Check solution, for the title and the
// aria-keyshortcuts of the buttons.
export const runShortcut = mac
    ? { label: '⌘Enter', aria: 'Meta+Enter' }
    : { label: 'Ctrl+Enter', aria: 'Control+Enter' };
export const checkShortcut = mac
    ? { label: '⇧⌘Enter', aria: 'Shift+Meta+Enter' }
    : { label: 'Ctrl+Shift+Enter', aria: 'Control+Shift+Enter' };

// runKeys binds Mod+Enter to run and Mod+Shift+Enter to check in the editor.
// They come before the default keymap, which binds Mod+Enter to a new line.
export function runKeys(run: () => void, check: () => void) {
    return keymap.of([
        { key: 'Mod-Enter', run: () => (run(), true) },
        { key: 'Mod-Shift-Enter', run: () => (check(), true) },
    ]);
}
