<script lang="ts">
    import { MergeView } from '@codemirror/merge';
    import { syntaxHighlighting } from '@codemirror/language';
    import { EditorState, type Extension } from '@codemirror/state';
    import { EditorView, lineNumbers } from '@codemirror/view';
    import { onMount } from 'svelte';

    import { languageExtension } from '@/lib/editor/languages';
    import { highlight, theme } from '@/lib/editor/theme';

    // SolutionDiff shows the code of the learner next to the reference
    // solution. Lines that differ have a red tint on the left and a green
    // tint on the right. Both sides are read only.
    let {
        code,
        solution,
        language,
        class: className = '',
    }: { code: string; solution: string; language: string; class?: string } = $props();

    let host = $state<HTMLDivElement | null>(null);

    const diffTheme = EditorView.theme({
        '&': { height: 'auto' },
        '&.cm-merge-a .cm-changedLine, .cm-deletedChunk': {
            backgroundColor: 'color-mix(in oklab, var(--destructive) 10%, transparent)',
        },
        '&.cm-merge-b .cm-changedLine': {
            backgroundColor: 'color-mix(in oklab, var(--success) 12%, transparent)',
        },
        '&.cm-merge-a .cm-changedText, .cm-deletedChunk .cm-deletedText': {
            background: 'color-mix(in oklab, var(--destructive) 24%, transparent)',
        },
        '&.cm-merge-b .cm-changedText': {
            background: 'color-mix(in oklab, var(--success) 26%, transparent)',
        },
        '&.cm-merge-a .cm-changedLineGutter, .cm-deletedLineGutter': { background: 'var(--destructive)' },
        '&.cm-merge-b .cm-changedLineGutter': { background: 'var(--success)' },
    });

    onMount(() => {
        const side = (label: string, language: Extension): Extension[] => [
            lineNumbers(),
            syntaxHighlighting(highlight),
            theme,
            diffTheme,
            language,
            EditorState.tabSize.of(4),
            EditorView.lineWrapping,
            EditorState.readOnly.of(true),
            EditorView.editable.of(false),
            EditorView.contentAttributes.of({ 'aria-label': label }),
        ];
        let view: MergeView | null = null;
        let stopped = false;
        languageExtension(language).then((extension) => {
            if (stopped) return;
            view = new MergeView({
                a: { doc: code, extensions: side('Your code', extension) },
                b: { doc: solution, extensions: side('Solution', extension) },
                parent: host!,
                gutter: true,
                highlightChanges: true,
            });
        });
        return () => {
            stopped = true;
            view?.destroy();
        };
    });
</script>

<div class={className} data-testid="solution-diff">
    <div class="grid flex-none grid-cols-2 border-b bg-card text-[13px] text-muted-foreground">
        <span class="px-4 py-2">Your code</span>
        <span class="border-l px-4 py-2">Solution</span>
    </div>
    <div bind:this={host} class="min-h-0 flex-1 overflow-auto bg-code-bg [&_.cm-mergeView]:min-h-full"></div>
</div>
