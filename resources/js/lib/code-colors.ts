import { highlightCode } from '@lezer/highlight';
import { LanguageSupport } from '@codemirror/language';
import type { Attachment } from 'svelte/attachments';

import { languageExtension } from '@/lib/editor/languages';
import { highlight } from '@/lib/editor/theme';

// codeColors gives the code blocks of a lesson the colors of the editor. The
// server colors them with chroma, which does not know the types and calls in
// the same way. A language that the editor does not know keeps these colors.
// html is the lesson text: a new text runs the attachment again.
export function codeColors(html: string): Attachment<HTMLElement> {
    return (article) => {
        if (!html) return;
        let cancelled = false;
        // The {@html} content updates in the same flush, so wait for it.
        queueMicrotask(() => {
            for (const block of article.querySelectorAll<HTMLElement>('.code-block[data-language]')) {
                void color(block, () => cancelled);
            }
        });
        return () => {
            cancelled = true;
        };
    };
}

async function color(block: HTMLElement, cancelled: () => boolean) {
    const target = block.querySelector('pre code');
    const support = await languageExtension(block.dataset.language ?? '');
    if (!target || cancelled() || !(support instanceof LanguageSupport)) return;

    const code = target.textContent ?? '';
    const colored = document.createDocumentFragment();
    highlightCode(
        code,
        support.language.parser.parse(code),
        highlight,
        (text, classes) => {
            if (!classes) return colored.append(text);
            const span = document.createElement('span');
            span.className = classes;
            span.textContent = text;
            colored.append(span);
        },
        () => colored.append('\n'),
    );
    target.replaceChildren(colored);
}
