<script lang="ts">
    import { Lock, LoaderCircle, Play, RotateCcw, ShieldCheck, Square, WandSparkles } from '@lucide/svelte';
    import type { Extension } from '@codemirror/state';
    import { keymap } from '@codemirror/view';
    import { onMount, untrack, type Snippet } from 'svelte';
    import { toast } from 'svelte-sonner';

    import RunOutput from '@/components/challenge/RunOutput.svelte';
    import RunResult from '@/components/challenge/RunResult.svelte';
    import PaneResizer from '@/components/PaneResizer.svelte';
    import CodeEditor from '@/components/editor/CodeEditor.svelte';
    import { Button } from '@/components/ui/button';
    import { completion as codeCompletion } from '@/lib/editor/completions';
    import { canFormat, formatCode } from '@/lib/editor/format';
    import { checkShortcut, runKeys, runShortcut } from '@/lib/editor/run-keys';
    import { PaneWidths } from '@/lib/panes.svelte';
    import { reveal } from '@/lib/reveal';
    import {
        caseNames,
        emptyState,
        isFinal,
        requestStop,
        RunError,
        startRun,
        testNames,
        type RunMode,
        type RunState,
    } from '@/lib/runs';
    import { renderTutorMarkdown } from '@/lib/tutor-markdown';
    import { playCorrectSound } from '@/lib/sound';
    import { cn } from '@/lib/utils';
    import type { Difficulty, PracticeProblem } from '@/types/practice';

    import ConceptChip from './ConceptChip.svelte';
    import DifficultyChip from './DifficultyChip.svelte';

    // PracticeWorkspace is the editor page of one practice problem: the
    // statement, the editor and the result. The practice page and the
    // placement use it. checkMode is submit for a rated attempt, and run for
    // the placement and the AI code review, which are not attempts. draft
    // gives a different key for the draft of the code, so two pages of one
    // problem do not share a draft.
    let {
        problem,
        language,
        checkMode,
        difficulty = null,
        generated = false,
        draft = 'practice',
        checkLabel = 'Check solution',
        editorExtensions = [],
        onfinal,
        statementExtra,
        aside,
        footer,
        resultTop,
        toolbar,
    }: {
        problem: PracticeProblem;
        language: string;
        checkMode: RunMode;
        difficulty?: Difficulty | null;
        generated?: boolean;
        draft?: string;
        checkLabel?: string;
        editorExtensions?: Extension[];
        onfinal?: (state: RunState) => void;
        statementExtra?: Snippet;
        aside?: Snippet;
        footer?: Snippet;
        resultTop?: Snippet<[RunState | null]>;
        toolbar?: Snippet;
    } = $props();

    const files = $derived(problem.languages[language]?.starter ?? []);
    const testFiles = $derived(problem.languages[language]?.tests ?? []);
    // A practice test is a table of cases, so each case is one row.
    const tests = $derived.by(() => {
        const cases = caseNames(testFiles);
        return cases.length ? cases : testNames(testFiles);
    });
    const draftKey = $derived(`lentera:${draft}:${problem.id}:${language}`);
    const statement = $derived(renderTutorMarkdown(problem.statement));

    let code = $state<Record<string, string>>(
        untrack(() => Object.fromEntries((problem.languages[language]?.starter ?? []).map((f) => [f.name, f.content]))),
    );
    let active = $state(untrack(() => problem.languages[language]?.starter[0]?.name ?? ''));
    let run = $state<RunState | null>(null);
    let stopping = $state(false);

    async function stop() {
        if (!run?.id || stopping) return;
        stopping = true;
        const state = await requestStop(run.id);
        if (state && run?.id === state.id) run = { ...run, ...state };
        stopping = false;
    }
    let runError = $state<string | null>(null);
    let panel = $state<'tests' | 'output'>('tests');
    const panes = new PaneWidths();
    let editors = $state<Record<string, CodeEditor>>({});
    let formatting = $state(false);
    let resultHead = $state<HTMLElement | null>(null);
    let stopRun: (() => void) | null = null;

    const activeFile = $derived([...files, ...testFiles].find((f) => f.name === active) ?? null);
    const busy = $derived(!!run && !isFinal(run) && !runError);
    const allFiles = $derived([
        ...files.map((f) => ({ ...f, readonly: false })),
        ...testFiles.map((f) => ({ ...f, readonly: true })),
    ]);
    const formatKeys = keymap.of([{ key: 'Shift-Alt-f', run: () => (format(), true) }]);
    const sendKeys = runKeys(
        () => send('run', false),
        () => send(checkMode, true),
    );

    onMount(() => {
        panes.load();
        try {
            const draft = JSON.parse(localStorage.getItem(draftKey) ?? 'null') as Record<string, string> | null;
            if (draft) {
                for (const file of files) {
                    if (typeof draft[file.name] === 'string' && draft[file.name] !== code[file.name]) {
                        editors[file.name]?.replace(draft[file.name]);
                    }
                }
            }
        } catch {
            localStorage.removeItem(draftKey);
        }
        return () => stopRun?.();
    });

    function edit(name: string, value: string) {
        code[name] = value;
        try {
            localStorage.setItem(draftKey, JSON.stringify(code));
        } catch {
            // The draft is optional. A full storage does not stop the editor.
        }
    }

    function otherGoFiles(name: string) {
        return allFiles
            .filter((f) => f.name !== name && f.name.endsWith('.go') && !f.name.endsWith('_test.go'))
            .map((f) => ({ name: f.name, content: code[f.name] ?? f.content }));
    }

    function reset() {
        for (const file of files) editors[file.name]?.replace(file.content);
        localStorage.removeItem(draftKey);
    }

    async function format() {
        const file = activeFile;
        if (!file || !canFormat(file.language) || formatting) return;
        formatting = true;
        try {
            const result = await formatCode(file.language, code[file.name] ?? '');
            if (result.changed) {
                editors[file.name]?.replace(result.code);
                toast.success('Code formatted.');
            } else {
                toast('The code is already formatted.');
            }
        } catch (error) {
            toast.error(error instanceof Error ? error.message : 'The code was not formatted.');
        } finally {
            formatting = false;
            editors[file.name]?.focus();
        }
    }

    // send starts a run. check is true for Check solution: only that run
    // goes to onfinal.
    async function send(mode: RunMode, check: boolean) {
        if (busy) return;
        stopRun?.();
        runError = null;
        // Run shows what the code prints; Check solution shows the tests.
        panel = check ? 'tests' : 'output';
        run = { ...emptyState(run?.id ?? 0, mode) };
        reveal(resultHead);
        try {
            stopRun = await startRun({
                url: `/practice/problems/${problem.id}/runs`,
                language,
                mode,
                files: files.map((f) => ({ name: f.name, content: code[f.name] ?? '' })),
                onState: (state) => {
                    run = state;
                    if (!isFinal(state) || !check) return;
                    if (state.status === 'passed') playCorrectSound();
                    onfinal?.(state);
                },
            });
        } catch (error) {
            runError = error instanceof RunError ? error.message : 'The code was not sent. Try again.';
            run = null;
        }
    }

    const tab =
        'relative inline-flex h-full items-center gap-1.5 px-4 text-[13px] whitespace-nowrap text-muted-foreground transition-colors hover:text-foreground';
    const panelTab = 'h-8 rounded-md px-3 text-[13px] font-medium text-muted-foreground transition-colors';
</script>

<div
    class="relative flex flex-col lg:grid lg:h-[calc(100dvh-3.5rem)] lg:overflow-hidden"
    style:grid-template-columns={panes.columns()}
    bind:clientWidth={panes.total}
    data-testid="practice-workspace"
>
    <PaneResizer {panes} side="left" label="Resize the problem text" />
    <PaneResizer {panes} side="right" label="Resize the result panel" />
    <section class="border-b px-5 py-6 lg:overflow-y-auto lg:border-r lg:border-b-0 lg:px-7" aria-label="Problem">
        <h1 class="mb-3 text-2xl leading-tight font-semibold tracking-[-0.02em]">{problem.title}</h1>
        <div class="mb-3 flex flex-wrap gap-1.5">
            {#if difficulty}<DifficultyChip {difficulty} />{/if}
            {#each problem.concepts as concept (concept)}
                <ConceptChip {concept} />
            {/each}
        </div>
        {#if generated}
            <p class="mb-3 flex items-center gap-1.5 text-[13px] text-success">
                <ShieldCheck class="size-4" /> AI-generated · verified
            </p>
        {/if}
        <!-- marked makes the HTML and DOMPurify cleans it (renderTutorMarkdown). -->
        <article class="lesson-prose lesson-prose-compact" data-testid="statement">{@html statement}</article>
        {#if problem.languages[language]?.signature}
            <pre
                class="mt-4 overflow-x-auto rounded-xl border bg-code-bg p-4 font-mono text-[12.5px] leading-relaxed">{problem
                    .languages[language].signature}</pre>
        {/if}
        <p class="mt-4 text-xs text-muted-foreground">
            From <span class="font-mono">{problem.source}</span> · {problem.license}
        </p>
        {@render statementExtra?.()}
    </section>

    <section class="flex min-h-0 flex-col border-b lg:border-b-0" aria-label="Code editor">
        <div class="flex h-11 flex-none items-stretch border-b bg-card">
            <div class="flex min-w-0 flex-1 overflow-x-auto" role="tablist" aria-label="Files">
                {#each allFiles as file (file.name)}
                    <button
                        type="button"
                        role="tab"
                        aria-selected={active === file.name}
                        class={cn(
                            tab,
                            active === file.name &&
                                'bg-code-bg font-medium text-foreground shadow-[inset_0_2px_0_var(--ring)]',
                        )}
                        onclick={() => (active = file.name)}
                    >
                        {file.name}
                        {#if file.readonly}
                            <Lock class="size-3" aria-label="Read only" />
                        {/if}
                    </button>
                {/each}
            </div>
            {#if activeFile && canFormat(activeFile.language)}
                <button
                    type="button"
                    class="inline-flex flex-none items-center gap-1.5 px-3 text-[13px] text-muted-foreground transition-colors hover:text-foreground disabled:opacity-60"
                    title="Format code (Shift+Alt+F)"
                    aria-keyshortcuts="Shift+Alt+F"
                    disabled={formatting}
                    onclick={format}
                >
                    {#if formatting}
                        <LoaderCircle class="size-4 animate-spin motion-reduce:animate-none" />
                    {:else}
                        <WandSparkles class="size-4" />
                    {/if}
                    Format
                </button>
            {/if}
            <button
                type="button"
                class="inline-flex w-11 flex-none items-center justify-center text-muted-foreground transition-colors hover:text-foreground"
                aria-label="Reset to the starter code"
                title="Reset to the starter code"
                onclick={reset}
            >
                <RotateCcw class="size-4" />
            </button>
        </div>

        <div class="relative h-[55dvh] min-h-[320px] lg:h-auto lg:min-h-0 lg:flex-1">
            {#each allFiles as file (file.name)}
                <CodeEditor
                    bind:this={editors[file.name]}
                    class={cn('absolute inset-0 overflow-hidden', active !== file.name && 'hidden')}
                    value={file.content}
                    language={file.language}
                    label={`Code of ${file.name}`}
                    readonly={file.readonly}
                    extensions={file.readonly
                        ? [sendKeys]
                        : [
                              formatKeys,
                              sendKeys,
                              codeCompletion(file.language, () => otherGoFiles(file.name)),
                              ...editorExtensions,
                          ]}
                    onchange={(value) => edit(file.name, value)}
                />
            {/each}
        </div>

        <div
            class="sticky bottom-0 z-20 flex flex-none items-center justify-end gap-2 border-t bg-card px-4 py-3 lg:static"
        >
            {@render toolbar?.()}
            {#if busy}
                <Button
                    type="button"
                    variant="outline"
                    class="h-11 flex-1 sm:flex-none"
                    disabled={!run?.id || stopping}
                    onclick={stop}
                >
                    <Square class="size-4" />
                    Stop
                </Button>
            {:else}
                <Button
                    type="button"
                    variant="outline"
                    class="h-11 flex-1 sm:flex-none"
                    title={`Run (${runShortcut.label})`}
                    aria-keyshortcuts={runShortcut.aria}
                    onclick={() => send('run', false)}
                >
                    <Play class="size-4" />
                    Run
                </Button>
            {/if}
            <Button
                type="button"
                class="h-11 flex-1 sm:flex-none"
                disabled={busy}
                title={`${checkLabel} (${checkShortcut.label})`}
                aria-keyshortcuts={checkShortcut.aria}
                onclick={() => send(checkMode, true)}
            >
                {checkLabel}
            </Button>
        </div>
    </section>

    <section class="flex min-h-0 flex-col lg:border-l" aria-label="Result">
        {@render aside?.()}
        <div
            bind:this={resultHead}
            class="flex h-11 flex-none scroll-mt-14 items-center gap-1 border-b px-3"
            role="tablist"
            aria-label="Result"
        >
            <button
                type="button"
                role="tab"
                aria-selected={panel === 'tests'}
                class={cn(panelTab, panel === 'tests' ? 'bg-muted text-foreground' : 'hover:text-foreground')}
                onclick={() => (panel = 'tests')}
            >
                Tests
            </button>
            <button
                type="button"
                role="tab"
                aria-selected={panel === 'output'}
                class={cn(panelTab, panel === 'output' ? 'bg-muted text-foreground' : 'hover:text-foreground')}
                onclick={() => (panel = 'output')}
            >
                Output
            </button>
        </div>
        <div class="flex-1 overflow-y-auto p-4">
            {@render resultTop?.(run)}
            {#if panel === 'tests'}
                {#if run || runError}
                    <RunResult state={run} {tests} error={runError} />
                {:else}
                    <p class="text-sm text-muted-foreground">
                        Select Run to test your code, or Check solution when you are ready.
                    </p>
                    {#if tests.length}
                        <ul class="mt-4 space-y-1.5 text-[13px]" aria-label="Tests">
                            {#each tests as name, i (`${i}:${name}`)}
                                <li class="truncate font-mono text-muted-foreground">{name}</li>
                            {/each}
                        </ul>
                    {/if}
                {/if}
            {:else if run?.output}
                <RunOutput output={run.output} />
                {#if run.outputCut}
                    <p class="mt-2 text-xs text-muted-foreground">The output is cut. It was too long.</p>
                {/if}
            {:else}
                <p class="text-sm text-muted-foreground">No output yet.</p>
            {/if}
        </div>
        {@render footer?.()}
    </section>
</div>
