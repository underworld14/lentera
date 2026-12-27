<script lang="ts">
    import { closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete';
    import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
    import { bracketMatching, indentOnInput, indentUnit, syntaxHighlighting } from '@codemirror/language';
    import { Compartment, EditorState, type Extension } from '@codemirror/state';
    import {
        drawSelection,
        EditorView,
        highlightActiveLine,
        highlightActiveLineGutter,
        keymap,
        lineNumbers,
    } from '@codemirror/view';
    import { onMount } from 'svelte';

    import { languageExtension, normalize } from '@/lib/editor/languages';
    import { highlight, theme } from '@/lib/editor/theme';

    let {
        value,
        language,
        label,
        readonly = false,
        extensions = [],
        onchange,
        class: className = '',
    }: {
        value: string;
        language: string;
        label: string;
        readonly?: boolean;
        // More extensions, such as autocomplete and key bindings.
        extensions?: Extension[];
        onchange?: (value: string) => void;
        class?: string;
    } = $props();

    let host = $state<HTMLDivElement | null>(null);
    let view: EditorView | null = null;
    const languageSlot = new Compartment();

    function indent(lang: string): string {
        const name = normalize(lang);
        return name === 'go' || name === 'c' ? '\t' : name === 'python' ? '    ' : '  ';
    }

    onMount(() => {
        const state = EditorState.create({
            doc: value,
            extensions: [
                lineNumbers(),
                highlightActiveLineGutter(),
                highlightActiveLine(),
                drawSelection(),
                history(),
                indentOnInput(),
                bracketMatching(),
                closeBrackets(),
                indentUnit.of(indent(language)),
                EditorState.tabSize.of(4),
                syntaxHighlighting(highlight),
                languageSlot.of([]),
                theme,
                EditorState.readOnly.of(readonly),
                EditorView.editable.of(!readonly),
                EditorView.contentAttributes.of({ 'aria-label': label }),
                ...extensions,
                keymap.of([...closeBracketsKeymap, ...defaultKeymap, ...historyKeymap, indentWithTab]),
                EditorView.updateListener.of((update) => {
                    if (update.docChanged) onchange?.(update.state.doc.toString());
                }),
            ],
        });
        view = new EditorView({ state, parent: host! });
        let stopped = false;
        languageExtension(language).then((extension) => {
            if (!stopped) view?.dispatch({ effects: languageSlot.reconfigure(extension) });
        });
        return () => {
            stopped = true;
            view?.destroy();
            view = null;
        };
    });

    // replace puts new text in the editor as one change, so Undo brings the
    // old text back.
    export function replace(text: string) {
        if (!view) return;
        view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } });
    }

    export function focus() {
        view?.focus();
    }
</script>

<div bind:this={host} class={className} data-testid="code-editor" data-language={normalize(language)}></div>
