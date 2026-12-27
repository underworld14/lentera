<script lang="ts">
    import { Link, router } from '@inertiajs/svelte';
    import {
        ArrowRight,
        ChevronLeft,
        Eye,
        LoaderCircle,
        Lock,
        Play,
        RotateCcw,
        Square,
        WandSparkles,
    } from '@lucide/svelte';
    import { keymap } from '@codemirror/view';
    import { onMount, tick, untrack } from 'svelte';
    import { toast } from 'svelte-sonner';

    import RunOutput from '@/components/challenge/RunOutput.svelte';
    import RunResult from '@/components/challenge/RunResult.svelte';
    import PaneResizer from '@/components/PaneResizer.svelte';
    import CodeEditor from '@/components/editor/CodeEditor.svelte';
    import SolutionDiff from '@/components/editor/SolutionDiff.svelte';
    import LessonHeader from '@/components/lesson/LessonHeader.svelte';
    import QuizQuestions from '@/components/lesson/QuizQuestions.svelte';
    import AskTutorButton from '@/components/tutor/AskTutorButton.svelte';
    import TutorPanel, { type TutorChip } from '@/components/tutor/TutorPanel.svelte';
    import { Button, buttonVariants } from '@/components/ui/button';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { codeColors } from '@/lib/code-colors';
    import { completion as codeCompletion } from '@/lib/editor/completions';
    import { canFormat, formatCode } from '@/lib/editor/format';
    import { checkShortcut, runKeys, runShortcut } from '@/lib/editor/run-keys';
    import { PaneWidths } from '@/lib/panes.svelte';
    import { reveal } from '@/lib/reveal';
    import { fetchSolution, type SolutionFile } from '@/lib/solution';
    import { taskLists } from '@/lib/task-lists';
    import {
        failingTests,
        isFinal,
        requestStop,
        RunError,
        startRun,
        testNames,
        type RunMode,
        type RunState,
    } from '@/lib/runs';
    import { playCorrectSound } from '@/lib/sound';
    import { cn } from '@/lib/utils';
    import type { CourseChapter, LessonLink, LessonVideo, QuizQuestion } from '@/types/course';
    import type { Completion } from '@/types/progress';

    type EditorFile = { name: string; language: string; content: string };

    let props: {
        course: { slug: string; title: string };
        lesson: {
            id: string;
            title: string;
            kind: string;
            chapterTitle: string;
            html: string;
            done: boolean;
            needsPass: boolean;
            referenceMissing: boolean;
        };
        videos: LessonVideo[];
        chapter: CourseChapter;
        previous: LessonLink | null;
        next: LessonLink | null;
        questions: QuizQuestion[];
        challenge: {
            language: string;
            starter: EditorFile[];
            files: EditorFile[];
            tests: EditorFile[];
            expectedOutput: string | null;
            latest: RunState | null;
            hasSolution: boolean;
            sawSolution: boolean;
        };
    } = $props();

    const lessonUrl = $derived(`/courses/${props.course.slug}/lessons/${props.lesson.id}`);

    let markingDone = $state(false);

    // openSolution asks one time before the first view of an open lesson,
    // because a pass after it gives no XP.
    async function openSolution() {
        if (!sawSolution && !props.lesson.done && !confirmingSolution) {
            confirmingSolution = true;
            return;
        }
        confirmingSolution = false;
        if (!solution) {
            loadingSolution = true;
            try {
                solution = await fetchSolution(lessonUrl);
                sawSolution = true;
            } catch {
                toast.error('The solution did not load. Try again.');
                return;
            } finally {
                loadingSolution = false;
            }
        }
        if (!solution.some((f) => f.name === active)) active = solution[0]?.name ?? active;
        showSolution = true;
    }

    function closeSolution() {
        showSolution = false;
        if (!allFiles.some((f) => f.name === active)) active = allFiles[0]?.name ?? '';
    }

    function markDone() {
        markingDone = true;
        // The server redirects to the next lesson, or to the course page. Keep
        // the page state only on errors, so that the next lesson does not get
        // the code and the run of this lesson.
        router.post(
            `${lessonUrl}/completion`,
            {},
            {
                preserveState: 'errors',
                onFinish: () => (markingDone = false),
            },
        );
    }
    const draftKey = $derived(`lentera:draft:${props.course.slug}/${props.lesson.id}`);
    const nextHref = $derived(
        props.next ? `/courses/${props.course.slug}/lessons/${props.next.id}` : `/courses/${props.course.slug}`,
    );
    const tests = $derived(testNames(props.challenge.tests));

    // The editor keeps the code. These values are the start values only.
    let code = $state<Record<string, string>>(
        untrack(() => Object.fromEntries(props.challenge.files.map((f) => [f.name, f.content]))),
    );
    let active = $state(untrack(() => props.challenge.files[0]?.name ?? ''));
    let run = $state<RunState | null>(untrack(() => props.challenge.latest));
    let runError = $state<string | null>(null);
    let panel = $state<'tests' | 'output'>('tests');
    const panes = new PaneWidths();
    let completion = $state<Completion | null>(null);
    let editors = $state<Record<string, CodeEditor>>({});
    let resultHead = $state<HTMLElement | null>(null);
    let stopRun: (() => void) | null = null;
    let formatting = $state(false);
    let tutorOpen = $state(false);
    let tutor = $state<TutorPanel | null>(null);
    let tutorButton = $state<AskTutorButton | null>(null);
    // The solution view replaces the editor until the learner closes it.
    let solution = $state<SolutionFile[] | null>(null);
    let showSolution = $state(false);
    let confirmingSolution = $state(false);
    let loadingSolution = $state(false);
    let sawSolution = $state(untrack(() => props.challenge.sawSolution));
    const solutionFile = $derived(solution?.find((f) => f.name === active) ?? null);

    const activeFile = $derived(props.challenge.files.find((f) => f.name === active) ?? null);
    const formatKeys = keymap.of([{ key: 'Shift-Alt-f', run: () => (format(), true) }]);
    const sendKeys = runKeys(
        () => send('run'),
        () => send('submit'),
    );

    const busy = $derived(!!run && !isFinal(run) && !runError);
    const allFiles = $derived([
        ...props.challenge.files.map((f) => ({ ...f, readonly: false })),
        ...props.challenge.tests.map((f) => ({ ...f, readonly: true })),
    ]);
    // While the solution shows, files that only the solution has get a tab too.
    const tabFiles = $derived(
        showSolution && solution
            ? [
                  ...allFiles,
                  ...solution
                      .filter((f) => !allFiles.some((a) => a.name === f.name))
                      .map((f) => ({ ...f, readonly: true })),
              ]
            : allFiles,
    );

    // failed is the latest final run that did not pass. The tutor gets its output.
    const failed = $derived(
        run && isFinal(run) && run.outcome && run.outcome !== 'passed' && run.outcome !== 'no_check' ? run : null,
    );
    const tutorChips = $derived.by(() => {
        const chips: TutorChip[] = [{ label: props.lesson.title }];
        if (activeFile) chips.push({ label: activeFile.name, mono: true });
        if (failed) {
            const count = failingTests(failed.output).length;
            chips.push({
                label: count ? `${count} failing test${count === 1 ? '' : 's'}` : 'Check failed',
                tone: 'danger',
            });
        }
        return chips;
    });

    function tutorContext() {
        return {
            files: props.challenge.files.map((f) => ({ name: f.name, content: code[f.name] ?? '' })),
            output: failed
                ? failed.output ||
                  [failed.expected && `Expected: ${failed.expected}`, failed.got && `Got: ${failed.got}`]
                      .filter(Boolean)
                      .join('\n')
                : undefined,
        };
    }

    async function toggleTutor() {
        tutorOpen = !tutorOpen;
        await tick();
        if (tutorOpen) tutor?.focus();
        else tutorButton?.focus();
    }

    // askTutor opens the tutor and sends a question, such as why the last
    // check failed.
    async function askTutor(question: string) {
        if (!tutorOpen) await toggleTutor();
        tutor?.ask(question);
    }

    onMount(() => {
        panes.load();
        // A draft in this browser is newer than the code of the latest run.
        try {
            const draft = JSON.parse(localStorage.getItem(draftKey) ?? 'null') as Record<string, string> | null;
            if (draft) {
                for (const file of props.challenge.files) {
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

    // otherGoFiles are the files that the autocomplete of one file also reads.
    function otherGoFiles(name: string) {
        return allFiles
            .filter((f) => f.name !== name && f.name.endsWith('.go') && !f.name.endsWith('_test.go'))
            .map((f) => ({ name: f.name, content: code[f.name] ?? f.content }));
    }

    function reset() {
        for (const file of props.challenge.starter) editors[file.name]?.replace(file.content);
        localStorage.removeItem(draftKey);
    }

    // format keeps the code when the formatter fails or changes nothing, and
    // shows a message. A change is one undo step.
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

    async function send(mode: RunMode) {
        if (busy) return;
        stopRun?.();
        runError = null;
        // The tutor covers the result.
        tutorOpen = false;
        // Run shows what the code prints; Check solution shows the tests.
        panel = mode === 'run' ? 'output' : 'tests';
        run = { ...(run ?? emptyRun()), mode, status: 'queued', outcome: '', output: '', xp: 0, completed: false };
        reveal(resultHead);
        try {
            stopRun = await startRun({
                course: props.course.slug,
                lesson: props.lesson.id,
                mode,
                files: props.challenge.files.map((f) => ({ name: f.name, content: code[f.name] ?? '' })),
                onState: (state) => {
                    run = state;
                    if (state.completion && state.completed) {
                        completion = state.completion;
                        router.reload({ only: ['progress', 'lesson'] });
                    } else if (mode === 'submit' && state.status === 'passed') {
                        playCorrectSound();
                    }
                },
            });
        } catch (error) {
            runError = error instanceof RunError ? error.message : 'The code was not sent. Try again.';
            run = null;
        }
    }

    let stopping = $state(false);

    async function stop() {
        if (!run?.id || stopping) return;
        stopping = true;
        const state = await requestStop(run.id);
        if (state && run?.id === state.id) run = { ...run, ...state };
        stopping = false;
    }

    function emptyRun(): RunState {
        return {
            id: 0,
            mode: 'run',
            status: 'queued',
            outcome: '',
            output: '',
            outputCut: false,
            expected: '',
            got: '',
            xp: 0,
            completed: false,
        };
    }

    const tab =
        'relative inline-flex h-full items-center gap-1.5 px-4 text-[13px] whitespace-nowrap text-muted-foreground transition-colors hover:text-foreground';
    const panelTab = 'h-8 rounded-md px-3 text-[13px] font-medium text-muted-foreground transition-colors';
</script>

{#snippet resultPanel()}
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
        {#if props.lesson.referenceMissing && !props.lesson.done}
            <div class="mb-4 rounded-lg border bg-muted/50 p-3 text-sm" data-testid="reference-missing">
                <p class="font-medium">Reference missing</p>
                <p class="mt-1 text-muted-foreground">
                    The captured tests or solution of this lesson are not complete, so a run cannot pass. Try your code,
                    then mark the lesson as done.
                </p>
                <Button class="mt-3" variant="outline" size="sm" disabled={markingDone} onclick={markDone}>
                    Mark as done
                </Button>
            </div>
        {/if}
        {#if panel === 'tests'}
            {#if run || runError}
                <RunResult
                    state={run}
                    {tests}
                    expectedOutput={props.challenge.expectedOutput}
                    error={runError}
                    onask={() => askTutor('Why does my code fail?')}
                />
            {:else}
                <p class="text-sm text-muted-foreground">
                    Select Run to test your code, or Check solution to complete the lesson.
                </p>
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
    <div class="flex flex-none gap-2 p-4 pt-0">
        {#if props.previous}
            <Link
                href={`/courses/${props.course.slug}/lessons/${props.previous.id}`}
                class={cn(buttonVariants({ variant: 'outline' }), 'h-12 w-12 flex-none px-0')}
                aria-label={`Previous lesson: ${props.previous.title}`}
            >
                <ChevronLeft class="size-4" />
            </Link>
        {/if}
        <Link
            href={nextHref}
            class={cn(
                buttonVariants({ variant: props.lesson.done ? 'default' : 'outline' }),
                'h-12 flex-1 text-[15px]',
            )}
        >
            {props.lesson.done ? 'Continue' : props.next ? 'Skip for now' : 'Back to course'}
            <ArrowRight class="size-4" />
        </Link>
    </div>
{/snippet}

<AppLayout bleed {completion}>
    {#snippet header({ openSearch }: { openSearch: () => void })}
        <LessonHeader course={props.course} lesson={props.lesson} chapter={props.chapter} {openSearch}>
            {#snippet actions()}
                <AskTutorButton bind:this={tutorButton} open={tutorOpen} onclick={toggleTutor} />
            {/snippet}
        </LessonHeader>
    {/snippet}

    <div
        class="relative flex flex-col lg:grid lg:h-[calc(100dvh-3.5rem)] lg:overflow-hidden"
        style:grid-template-columns={panes.columns()}
        bind:clientWidth={panes.total}
        data-testid="challenge"
    >
        <PaneResizer {panes} side="left" label="Resize the lesson text" />
        <PaneResizer {panes} side="right" label="Resize the result panel" />

        <!-- Lesson text -->
        <section class="border-b px-5 py-6 lg:overflow-y-auto lg:border-r lg:border-b-0 lg:px-7" aria-label="Lesson">
            <h1 class="mb-4 text-2xl leading-tight font-semibold tracking-[-0.02em]">{props.lesson.title}</h1>
            <!-- The server renders this HTML with goldmark without raw HTML (render.HTML). -->
            <article
                class="lesson-prose lesson-prose-compact"
                {@attach taskLists(`${props.course.slug}/${props.lesson.id}`)}
                {@attach codeColors(props.lesson.html)}
            >
                {@html props.lesson.html}
            </article>
            {#if props.questions.length}
                <h2 class="mt-8 text-base font-semibold">Practice questions</h2>
                <QuizQuestions {lessonUrl} questions={props.questions} compact onexplain={askTutor} />
            {/if}
        </section>

        <!-- Editor -->
        <section class="flex min-h-0 flex-col border-b lg:border-b-0" aria-label="Code editor">
            <div class="flex h-11 flex-none items-stretch border-b bg-card">
                <div class="flex min-w-0 flex-1 overflow-x-auto" role="tablist" aria-label="Files">
                    {#each tabFiles as file (file.name)}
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
                {#if showSolution}
                    {#if solutionFile}
                        {#key solutionFile.name}
                            <SolutionDiff
                                class="absolute inset-0 z-10 flex flex-col"
                                code={code[solutionFile.name] ?? ''}
                                solution={solutionFile.content}
                                language={solutionFile.language}
                            />
                        {/key}
                    {:else}
                        <p
                            class="absolute inset-0 z-10 flex items-center justify-center bg-code-bg px-6 text-center text-sm text-muted-foreground"
                        >
                            The solution does not change this file.
                        </p>
                    {/if}
                {/if}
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
                            : [formatKeys, sendKeys, codeCompletion(file.language, () => otherGoFiles(file.name))]}
                        onchange={(value) => edit(file.name, value)}
                    />
                {/each}
            </div>

            <div
                class="sticky bottom-0 z-20 flex flex-none flex-wrap items-center justify-end gap-2 border-t bg-card px-4 py-3 lg:static"
            >
                {#if confirmingSolution && !busy}
                    <p class="mr-auto basis-full text-[13px] text-muted-foreground sm:basis-auto" role="status">
                        Show the solution? This lesson then gives no XP.
                    </p>
                    <Button type="button" variant="ghost" class="h-11" onclick={() => (confirmingSolution = false)}>
                        Cancel
                    </Button>
                    <Button type="button" variant="outline" class="h-11" onclick={openSolution}>Show solution</Button>
                {:else}
                    {#if props.challenge.hasSolution}
                        {#if showSolution}
                            <Button type="button" variant="ghost" class="mr-auto h-11" onclick={closeSolution}>
                                Back to my code
                            </Button>
                        {:else}
                            <Button
                                type="button"
                                variant="ghost"
                                class="mr-auto h-11 text-muted-foreground"
                                disabled={loadingSolution || busy}
                                onclick={openSolution}
                                data-testid="show-solution"
                            >
                                {#if loadingSolution}
                                    <LoaderCircle class="size-4 animate-spin motion-reduce:animate-none" />
                                {:else}
                                    <Eye class="size-4" />
                                {/if}
                                Show solution
                            </Button>
                        {/if}
                    {/if}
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
                            onclick={() => send('run')}
                        >
                            <Play class="size-4" />
                            Run
                        </Button>
                    {/if}
                    <Button
                        type="button"
                        variant={props.lesson.done && run?.outcome === 'passed' ? 'secondary' : 'default'}
                        class="h-11 flex-1 sm:flex-none"
                        disabled={busy}
                        title={`Check solution (${checkShortcut.label})`}
                        aria-keyshortcuts={checkShortcut.aria}
                        onclick={() => send('submit')}
                    >
                        Check solution
                    </Button>
                {/if}
            </div>
        </section>

        <section class="flex min-h-0 flex-col lg:border-l" aria-label="Result" inert={tutorOpen}>
            {@render resultPanel()}
        </section>

        <!-- The tutor slides over the result, so the lesson and the editor stay in place. On a phone it is over the page. -->
        <!-- An open panel is visible at once, so it can get the focus. A closed one hides after the motion. -->
        <div
            inert={!tutorOpen}
            class={cn(
                'fixed inset-x-0 top-14 bottom-0 z-40 overflow-clip',
                'lg:absolute lg:inset-y-0 lg:right-0 lg:left-auto lg:z-10 lg:w-(--tutor-width)',
                !tutorOpen && 'invisible transition-[visibility] duration-200 motion-reduce:transition-none',
            )}
            style:--tutor-width={`${panes.shown.right}px`}
        >
            <div
                class={cn(
                    'h-full transition-transform duration-200 ease-out motion-reduce:transition-none lg:border-l',
                    !tutorOpen && 'translate-x-full',
                )}
            >
                {#key `${props.course.slug}/${props.lesson.id}`}
                    <TutorPanel
                        bind:this={tutor}
                        courseSlug={props.course.slug}
                        lessonId={props.lesson.id}
                        chips={tutorChips}
                        context={tutorContext}
                        suggestions={failed
                            ? ['Why does my test fail?', 'Give me a hint']
                            : ['Give me a hint', 'Where do I start?']}
                        onclose={toggleTutor}
                        class="h-full"
                    />
                {/key}
            </div>
        </div>
    </div>
</AppLayout>
