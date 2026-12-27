import { RangeSet, StateEffect, StateField, type Extension } from '@codemirror/state';
import { Decoration, EditorView, GutterMarker, lineNumberMarkers, lineNumbers } from '@codemirror/view';

// The bug line extension lets the student click a line number to flag the
// line of a bug, as in "Review AI code". The flagged number shows a dot and
// the line has a red background.

const flag = StateEffect.define<number>();

const flagged = StateField.define<number>({
    create: () => 0,
    update(line, tr) {
        for (const effect of tr.effects) if (effect.is(flag)) line = effect.value;
        return line <= tr.state.doc.lines ? line : 0;
    },
});

class FlagMarker extends GutterMarker {
    constructor(readonly line: number) {
        super();
    }
    eq(other: FlagMarker) {
        return other.line === this.line;
    }
    toDOM() {
        const span = document.createElement('span');
        span.className = 'cm-bugFlag';
        span.title = 'Flagged';
        span.textContent = `● ${this.line}`;
        return span;
    }
}

const theme = EditorView.theme({
    '.cm-lineNumbers .cm-gutterElement': { cursor: 'pointer' },
    '.cm-lineNumbers .cm-gutterElement:hover': { color: 'var(--foreground)' },
    '.cm-bugFlag': { color: 'var(--destructive)' },
    '.cm-bugLine': { backgroundColor: 'var(--destructive-bg) !important' },
});

// bugLine gives the extension. onflag gets the 1-based line that the student
// clicked.
export function bugLine(onflag: (line: number) => void): Extension {
    return [
        flagged,
        theme,
        lineNumbers({
            domEventHandlers: {
                mousedown(view, block) {
                    const line = view.state.doc.lineAt(block.from).number;
                    view.dispatch({ effects: flag.of(line) });
                    onflag(line);
                    return true;
                },
            },
        }),
        lineNumberMarkers.compute([flagged], (state) => {
            const line = state.field(flagged);
            if (!line) return RangeSet.empty;
            return RangeSet.of([new FlagMarker(line).range(state.doc.line(line).from)]);
        }),
        EditorView.decorations.compute([flagged], (state) => {
            const line = state.field(flagged);
            if (!line) return Decoration.none;
            return Decoration.set([Decoration.line({ class: 'cm-bugLine' }).range(state.doc.line(line).from)]);
        }),
    ];
}
