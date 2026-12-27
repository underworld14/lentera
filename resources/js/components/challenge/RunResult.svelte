<script lang="ts">
    import {
        CircleCheck,
        CircleX,
        Clock,
        LoaderCircle,
        MemoryStick,
        MessageCircle,
        Square,
        TriangleAlert,
    } from '@lucide/svelte';

    import TestLamps, { type Lamp } from '@/components/challenge/TestLamps.svelte';
    import { Button } from '@/components/ui/button';
    import { compareLines, failingCases, failingTests, isFinal, type RunState } from '@/lib/runs';
    import { cn } from '@/lib/utils';

    // RunResult shows the state of the latest run: waiting, passed, failed,
    // wrong output, time limit, memory limit or error. onask, when it is
    // set, shows a button that asks the tutor why a run failed.
    let {
        state,
        tests,
        expectedOutput = null,
        error = null,
        onask,
    }: {
        state: RunState | null;
        tests: string[];
        expectedOutput?: string | null;
        error?: string | null;
        onask?: () => void;
    } = $props();

    const failing = $derived(state ? [...failingTests(state.output), ...failingCases(state.output)] : []);
    // When the output names no listed test, all the tests show as failed.
    const failedTests = $derived(tests.filter((name) => failing.includes(name)));
    const passedCount = $derived(
        state?.outcome === 'passed' ? tests.length : failedTests.length ? tests.length - failedTests.length : 0,
    );
    const tone = $derived.by(() => {
        if (error || state?.status === 'error') return 'error';
        if (!state || !isFinal(state)) return 'waiting';
        if (state.status === 'stopped') return 'stopped';
        return state.outcome === 'passed' ? 'passed' : 'failed';
    });
    const title = $derived.by(() => {
        if (error) return error;
        if (!state) return '';
        if (state.status === 'queued') return 'Waiting for the sandbox';
        if (state.status === 'running') return 'Running your code';
        if (state.status === 'error') return 'The check did not run';
        if (state.status === 'stopped') return 'You stopped the run';
        switch (state.outcome) {
            case 'passed':
                if (state.completed) return state.completion?.chapter ? 'Chapter complete' : 'Lesson complete';
                return tests.length ? `${tests.length} / ${tests.length} tests passed` : 'Your output is correct';
            case 'wrong_output':
                return 'Your output is not correct';
            case 'time_limit':
                return 'Your code ran longer than 10 seconds';
            case 'memory_limit':
                return 'Your code used more than 512 MB';
            default:
                return tests.length && failedTests.length
                    ? `${passedCount} / ${tests.length} tests passed`
                    : 'The tests failed';
        }
    });
    const detail = $derived.by(() => {
        if (!state || error) return '';
        if (state.status === 'error') return state.output || 'Try again in a moment.';
        if (state.outcome === 'time_limit') return 'Look for a loop that does not stop.';
        if (state.outcome === 'memory_limit') return 'Look for a loop that adds to a list without a stop.';
        return '';
    });
    const lines = $derived(
        state?.outcome === 'wrong_output' ? compareLines(state.expected || expectedOutput || '', state.got) : [],
    );
    // One lamp for each test, or one for the output of a lesson with no named test. When the output
    // names no failed test, such as after a compile error, the lamps stay off.
    const lamps = $derived.by((): Lamp[] => {
        if (tone === 'passed') return tests.length ? tests.map(() => 'passed') : ['passed'];
        if (tone === 'failed') {
            if (state?.outcome === 'wrong_output') return ['failed'];
            if (state?.outcome === 'failed' && failedTests.length)
                return tests.map((name) => (failedTests.includes(name) ? 'failed' : 'passed'));
        }
        return tests.length ? tests.map(() => 'off') : ['off'];
    });
    const showOutput = $derived(
        !!state &&
            isFinal(state) &&
            state.status !== 'error' &&
            state.outcome !== 'passed' &&
            state.outcome !== 'wrong_output' &&
            state.output.trim() !== '',
    );
</script>

<div class="flex flex-col gap-4" data-testid="run-result" data-outcome={state?.outcome || state?.status || ''}>
    <p role="status" class="sr-only">{title}</p>
    {#if title}
        <div aria-hidden="true" class="flex-none overflow-hidden rounded-xl">
            <TestLamps
                {lamps}
                result={tone === 'passed' ? 'passed' : tone === 'failed' || tone === 'error' ? 'failed' : 'waiting'}
            />
            <div
                class={cn(
                    'flex items-center gap-3 px-4 py-3.5 text-[15px] font-semibold',
                    tone === 'passed' && 'bg-success-bg text-success',
                    (tone === 'failed' || tone === 'error') && 'bg-destructive-bg text-destructive',
                    (tone === 'waiting' || tone === 'stopped') && 'bg-muted text-muted-foreground',
                )}
            >
                {#if tone === 'waiting'}
                    <LoaderCircle class="size-5 flex-none animate-spin motion-reduce:animate-none" />
                {:else if tone === 'stopped'}
                    <Square class="size-5 flex-none" />
                {:else if tone === 'passed'}
                    <CircleCheck class="size-5 flex-none" />
                {:else if state?.outcome === 'time_limit'}
                    <Clock class="size-5 flex-none" />
                {:else if state?.outcome === 'memory_limit'}
                    <MemoryStick class="size-5 flex-none" />
                {:else if tone === 'error'}
                    <TriangleAlert class="size-5 flex-none" />
                {:else}
                    <CircleX class="size-5 flex-none" />
                {/if}
                <span class="flex-1">{title}</span>
                {#if tone === 'passed' && state && state.xp > 0}
                    <span class="text-[13px] font-semibold tabular-nums">+{state.xp} XP</span>
                {/if}
            </div>
        </div>
    {/if}

    {#if detail}
        <p class="text-sm text-muted-foreground">{detail}</p>
    {/if}

    {#if tone === 'failed' && onask}
        <Button type="button" variant="ghost" class="-mt-2 self-start" onclick={onask} data-testid="ask-why">
            <MessageCircle class="size-4" />
            Ask why it failed
        </Button>
    {/if}

    {#if state?.outcome === 'wrong_output'}
        <!-- Lines that differ have a tint and their number. Lines that are the same stay muted. -->
        <dl class="flex flex-col gap-1.5 font-mono text-[12.5px]">
            <dt class="font-sans text-[13px] text-muted-foreground">Expected</dt>
            <dd data-testid="expected-output">
                {#each lines as line (line.number)}
                    {#if line.expected !== null}
                        <div
                            class={cn(
                                'min-h-[1.6em] px-2 py-0.5 wrap-break-word whitespace-pre-wrap',
                                line.same ? 'text-muted-foreground' : 'text-success',
                            )}
                        >
                            {line.expected}
                        </div>
                    {/if}
                {/each}
            </dd>
            <dt class="mt-2 font-sans text-[13px] text-muted-foreground">Got</dt>
            <dd data-testid="got-output">
                {#if !state.got.trim()}
                    <div class="rounded-md bg-destructive-bg px-2 py-0.5 text-destructive">
                        {state.got ? '(an empty line)' : '(no output)'}
                    </div>
                {:else}
                    {#each lines as line (line.number)}
                        {#if line.same}
                            <div
                                class="min-h-[1.6em] px-2 py-0.5 wrap-break-word whitespace-pre-wrap text-muted-foreground"
                            >
                                {line.got}
                            </div>
                        {:else}
                            <div
                                class="flex min-h-[1.6em] items-start gap-3 rounded-md bg-destructive-bg px-2 py-0.5 text-destructive"
                                data-testid="differing-line"
                            >
                                <span class="min-w-0 flex-1 wrap-break-word whitespace-pre-wrap">
                                    {#if line.got === null}<span class="italic">(missing)</span>{:else}{line.got}{/if}
                                </span>
                                <span class="flex-none font-sans text-[11px] leading-[1.6rem] font-medium tabular-nums">
                                    Line {line.number}
                                </span>
                            </div>
                        {/if}
                    {/each}
                {/if}
            </dd>
        </dl>
    {/if}

    {#if tests.length && state && isFinal(state) && state.status !== 'error'}
        <ul class="flex flex-col" data-testid="test-list">
            {#each tests as name (name)}
                {@const failed = state.outcome !== 'passed' && (failedTests.includes(name) || !failedTests.length)}
                <li class="flex items-start gap-3 border-b py-3 last:border-b-0">
                    {#if failed}
                        <CircleX class="mt-0.5 size-4 flex-none text-destructive" aria-hidden="true" />
                    {:else}
                        <CircleCheck class="mt-0.5 size-4 flex-none text-success" aria-hidden="true" />
                    {/if}
                    <span class="font-mono text-[13px] break-all">{name}</span>
                    <span class="sr-only">{failed ? 'failed' : 'passed'}</span>
                </li>
            {/each}
        </ul>
    {/if}

    {#if showOutput && state}
        <pre
            class="max-h-64 overflow-auto rounded-lg bg-muted px-3 py-2 font-mono text-[12px] leading-relaxed whitespace-pre-wrap"
            data-testid="run-output-short">{state.output}</pre>
    {/if}
</div>
