<script lang="ts">
    import { usePoll } from '@inertiajs/svelte';
    import { Check, Copy, Server, X } from '@lucide/svelte';
    import { createSubscriber } from 'svelte/reactivity';

    import LessonFrame from '@/components/lesson/LessonFrame.svelte';
    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import { Checkbox } from '@/components/ui/checkbox';
    import { cn } from '@/lib/utils';
    import type { CourseChapter, LessonLink, LessonVideo } from '@/types/course';

    type CheckStep = { title: string; kind: 'cli' | 'http'; command: string };
    type ManualItem = { kind: string; text: string };
    type StepResult = { title: string; passed: boolean; output: string };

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
        };
        videos: LessonVideo[];
        chapter: CourseChapter;
        previous: LessonLink | null;
        next: LessonLink | null;
        check: {
            command: string;
            server: string;
            needs: string[];
            steps: CheckStep[];
            manual: ManualItem[];
            latest: { passed: boolean; createdAt: string; steps: StepResult[] } | null;
        };
    } = $props();

    // The CLI posts the result to the app, so the page asks for new results.
    usePoll(5000, { only: ['check', 'lesson'] });

    // The CLI cannot run the manual items. The ticks stay on this page only
    // and do not block completion.
    let ticked = $state<boolean[]>([]);
    let copied = $state(false);
    let copyFailed = $state(false);

    const check = $derived(props.check);
    const runs = $derived(check.steps.length > 0);
    const rows = $derived(check.steps.map((step, i) => ({ ...step, result: check.latest?.steps[i] ?? null })));
    const passedCount = $derived(check.latest?.steps.filter((s) => s.passed).length ?? 0);
    const mood = $derived(!check.latest ? 'calm' : check.latest.passed ? 'happy' : 'sad');
    const serverHost = $derived(hostOf(check.server));

    // The "Last check" time reads a clock that ticks every 30 seconds.
    const clock = createSubscriber((update) => {
        const timer = setInterval(update, 30_000);
        return () => clearInterval(timer);
    });

    function hostOf(url: string): string {
        try {
            return new URL(url).host;
        } catch {
            return url;
        }
    }

    async function copy() {
        copyFailed = false;
        try {
            await navigator.clipboard.writeText(check.command);
            copied = true;
            setTimeout(() => (copied = false), 2000);
        } catch {
            copyFailed = true;
        }
    }

    function ago(iso: string): string {
        clock();
        const seconds = Math.round((new Date(iso).getTime() - Date.now()) / 1000);
        const format = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });
        if (Math.abs(seconds) < 60) return format.format(Math.min(seconds, 0), 'second');
        if (Math.abs(seconds) < 3600) return format.format(Math.round(seconds / 60), 'minute');
        if (Math.abs(seconds) < 86400) return format.format(Math.round(seconds / 3600), 'hour');
        return format.format(Math.round(seconds / 86400), 'day');
    }

    // A failed step starts with the conditions that it did not meet.
    function firstLine(output: string): string {
        return output.split('\n').find((line) => line.trim() !== '') ?? '';
    }

    function splitRequest(command: string): { method: string; rest: string } {
        const [first, ...rest] = command.trim().split(' ');
        return /^[A-Z]+$/.test(first) ? { method: first, rest: rest.join(' ') } : { method: '', rest: command };
    }
</script>

<LessonFrame {...props} needsPassText="Pass the project check to complete this lesson.">
    {#snippet aside()}
        {#if runs}
            <section aria-labelledby="check-title" class="flex flex-col gap-3">
                <h2 id="check-title" class="text-[17px] font-semibold">Check your project</h2>
                {#if serverHost}
                    <span
                        class="inline-flex h-[26px] items-center gap-1.5 self-start rounded-full border px-2.5 text-xs font-medium"
                        data-testid="needs-server"
                    >
                        <Server class="size-3.5" aria-hidden="true" />
                        Needs a server on {serverHost}
                    </span>
                {/if}
                {#each check.needs as need (need)}
                    <span
                        class="inline-flex h-[26px] items-center self-start rounded-full border px-2.5 text-xs font-medium"
                    >
                        Needs {need}
                    </span>
                {/each}
                <span class="text-[13px] text-muted-foreground">Run in your project folder:</span>
                <div class="flex items-center gap-2 rounded-[10px] bg-[#1C1917] py-1.5 pr-1.5 pl-3.5 text-[#F4F2EF]">
                    <code
                        class="min-w-0 flex-1 overflow-x-auto font-mono text-[13.5px] whitespace-nowrap max-sm:break-all max-sm:whitespace-normal"
                        data-testid="check-command"
                    >
                        <span class="mr-2 text-[#F5B451] select-none" aria-hidden="true">$</span>{check.command}
                    </code>
                    <button
                        type="button"
                        class="inline-flex size-9 flex-none items-center justify-center rounded-lg bg-white/10 transition-[background-color,transform] duration-150 hover:bg-white/20 active:scale-[.97] motion-reduce:active:scale-100"
                        aria-label={copied ? 'Command copied' : 'Copy command'}
                        title="Copy"
                        onclick={copy}
                    >
                        {#if copied}
                            <Check class="size-4" aria-hidden="true" />
                        {:else}
                            <Copy class="size-4" aria-hidden="true" />
                        {/if}
                    </button>
                </div>
                <p class="sr-only" aria-live="polite">{copied ? 'Command copied.' : ''}</p>
                {#if copyFailed}
                    <p role="alert" class="text-[13px] text-destructive">
                        The browser did not copy. Select the command and copy it.
                    </p>
                {/if}
                {#if check.server && check.command.includes('--base-url')}
                    <p class="text-[13px] text-muted-foreground">Change the URL if your server uses another port.</p>
                {/if}
            </section>

            <div class="my-6 h-px bg-border"></div>

            <section aria-label="Latest check" class="flex flex-col gap-3.5" data-testid="latest-check">
                <div class="flex items-center gap-3">
                    <LanternMascot width={36} {mood} />
                    <div class="flex flex-1 flex-col gap-0.5">
                        {#if check.latest}
                            <span class="text-[15px] font-semibold">
                                {passedCount} / {check.steps.length} checks passed
                            </span>
                            <span class="text-[13px] text-muted-foreground">
                                Last check <time datetime={check.latest.createdAt}>{ago(check.latest.createdAt)}</time>
                            </span>
                        {:else}
                            <span class="text-[15px] font-semibold">No check yet</span>
                            <span class="text-[13px] text-muted-foreground">
                                Run the command. The result shows here.
                            </span>
                        {/if}
                    </div>
                </div>
                <ol class="overflow-hidden rounded-[10px] border">
                    {#each rows as row, i (i)}
                        {@const request = row.kind === 'http' ? splitRequest(row.command) : null}
                        <li
                            class={cn(
                                'flex gap-3 border-b px-4 py-3.5 last:border-b-0',
                                row.result && !row.result.passed && 'bg-destructive-bg',
                            )}
                        >
                            {#if !row.result}
                                <span
                                    class="mt-1 size-3.5 flex-none rounded-full border-2 border-muted-foreground/40"
                                    role="img"
                                    aria-label="Not checked"
                                ></span>
                            {:else if row.result.passed}
                                <Check
                                    class="mt-0.5 size-4 flex-none text-success"
                                    strokeWidth={2.5}
                                    role="img"
                                    aria-label="Passed"
                                />
                            {:else}
                                <X
                                    class="mt-0.5 size-4 flex-none text-destructive"
                                    strokeWidth={2.5}
                                    role="img"
                                    aria-label="Failed"
                                />
                            {/if}
                            <div class="flex min-w-0 flex-1 flex-col gap-1">
                                <span class="font-mono text-[13px] break-words">
                                    {#if request?.method}<span class="font-medium">{request.method}</span>
                                        {request.rest}{:else}{row.command}{/if}
                                </span>
                                <span class="text-[13px] text-muted-foreground">
                                    {row.result && !row.result.passed ? firstLine(row.result.output) : row.title}
                                </span>
                                {#if row.result && !row.result.passed && row.result.output}
                                    <details class="text-[13px]">
                                        <summary class="cursor-pointer text-muted-foreground hover:text-foreground">
                                            Show output
                                        </summary>
                                        <pre
                                            class="mt-2 max-h-64 overflow-auto rounded-lg bg-[#1C1917] p-3 font-mono text-xs whitespace-pre-wrap text-[#F4F2EF]">{row
                                                .result.output}</pre>
                                    </details>
                                {/if}
                            </div>
                        </li>
                    {/each}
                </ol>
            </section>
        {/if}

        {#if check.manual.length > 0}
            {#if runs}<div class="my-6 h-px bg-border"></div>{/if}
            <section aria-labelledby="manual-title" class="flex flex-col gap-3" data-testid="manual-checks">
                <h2 id="manual-title" class="text-[17px] font-semibold">Do these yourself</h2>
                <p class="text-[13px] text-muted-foreground">
                    The CLI cannot check these. Tick each one when it is done.
                </p>
                <ul class="overflow-hidden rounded-[10px] border">
                    {#each check.manual as item, i (i)}
                        <li class="flex items-start gap-3 border-b px-4 py-3.5 last:border-b-0">
                            <Checkbox
                                id={`manual-${i}`}
                                checked={ticked[i] ?? false}
                                onCheckedChange={(value) => (ticked[i] = value)}
                                class="mt-0.5"
                            />
                            <label for={`manual-${i}`} class="min-w-0 flex-1 text-[14px] break-words">
                                {item.text}
                            </label>
                        </li>
                    {/each}
                </ul>
            </section>
        {/if}
    {/snippet}
</LessonFrame>
