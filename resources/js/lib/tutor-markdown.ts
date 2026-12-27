import DOMPurify from 'dompurify';
import { Marked } from 'marked';

const marked = new Marked({ gfm: true, async: false });

// Links in a model answer open in a new tab and send no referrer.
DOMPurify.addHook('afterSanitizeAttributes', (node) => {
    if (node.tagName === 'A' && node.hasAttribute('href')) {
        node.setAttribute('target', '_blank');
        node.setAttribute('rel', 'noopener noreferrer nofollow');
    }
});

// renderTutorMarkdown turns a model answer into safe HTML. marked makes the
// HTML, then DOMPurify removes scripts, event attributes and unsafe URLs.
export function renderTutorMarkdown(markdown: string): string {
    const html = marked.parse(markdown) as string;
    return DOMPurify.sanitize(html, {
        USE_PROFILES: { html: true },
        FORBID_TAGS: ['style', 'form', 'input', 'button', 'textarea', 'select', 'img'],
        FORBID_ATTR: ['style'],
    });
}
