import { ifNotIn, pickedCompletion, type Completion, type CompletionSource } from '@codemirror/autocomplete';
import type { ChangeSpec } from '@codemirror/state';
import type { EditorView } from '@codemirror/view';

import { xsrfToken } from '@/lib/xsrf';

export type CodeFile = { name: string; content: string };

// The Go language package has these words as keywords, and the println
// snippet writes fmt.Println, which the lessons use.
const known = new Set(['true', 'false', 'nil', 'print', 'println']);

// withImport writes the name and also adds the import that it needs.
function withImport(path: string) {
    return (view: EditorView, completion: Completion, from: number, to: number) => {
        const code = view.state.doc.toString();
        const block = /^import[ \t]*\(/m.exec(code);
        const start = block ?? /^package[ \t]+\w+/m.exec(code);
        const changes: ChangeSpec[] = [{ from, to, insert: completion.label }];
        if (start) {
            changes.push({
                from: start.index + start[0].length,
                insert: block ? `\n\t"${path}"` : `\n\nimport "${path}"`,
            });
        }
        const change = view.state.changes(changes);
        view.dispatch({
            changes: change,
            selection: { anchor: change.mapPos(to, 1) },
            userEvent: 'input.complete',
            annotations: pickedCompletion.of(completion),
            scrollIntoView: true,
        });
    };
}

// goNames asks the server for the names that fit at the cursor: the fields
// and methods of the value before a dot, or the names that the code can use
// here. others gives the other Go files of the lesson.
export function goNames(others: () => CodeFile[]): CompletionSource {
    return ifNotIn(['String', 'Rune', 'LineComment', 'BlockComment', 'DefName', 'LabelName'], async (context) => {
        const word = context.matchBefore(/[\p{L}\p{N}_]*$/u);
        const from = word?.from ?? context.pos;
        const code = context.state.doc.toString();
        const before = code.slice(0, from);
        const afterDot = /[^.]\.\s*$/.test(before);
        if (/^\p{N}/u.test(word?.text ?? '')) return null;
        if (!afterDot && from === context.pos && !context.explicit) return null;

        const request = new AbortController();
        context.addEventListener('abort', () => request.abort());
        try {
            const response = await fetch('/code-names', {
                method: 'POST',
                signal: request.signal,
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-XSRF-TOKEN': xsrfToken(),
                },
                body: JSON.stringify({
                    files: [{ name: 'open.go', content: code }, ...others()],
                    // The server counts bytes, not UTF-16 units.
                    offset: new TextEncoder().encode(code.slice(0, context.pos)).length,
                }),
            });
            if (!response.ok) throw new Error(`code names: ${response.status}`);
            const { names, import: missing } = (await response.json()) as {
                names: { label: string; kind: string; detail: string }[];
                import: string;
            };
            const apply = missing ? withImport(missing) : undefined;
            const options: Completion[] = names
                .filter((n) => !known.has(n.label))
                .map((n) => ({ label: n.label, type: n.kind, detail: n.detail, apply }));
            return { from, options, validFor: /^[\p{L}\p{N}_]*$/u };
        } catch {
            if (context.aborted) return null;
            // Without the server, the names of the open file still help.
            return (await import('@codemirror/lang-go')).localCompletionSource(context);
        }
    });
}
