<script lang="ts">
    import { ArrowUp, X } from '@lucide/svelte';
    import { tick } from 'svelte';

    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import TutorAnswer from '@/components/tutor/TutorAnswer.svelte';
    import { askTutor, type TutorQuestion, type TutorStatus } from '@/lib/tutor-stream';
    import { cn } from '@/lib/utils';

    export type TutorChip = { label: string; tone?: 'muted' | 'accent' | 'danger'; mono?: boolean };
    type Context = Omit<TutorQuestion, 'question' | 'courseSlug' | 'lessonId' | 'history' | 'reveal'>;
    type Message =
        | { role: 'user'; content: string; selection?: string }
        | { role: 'assistant'; content: string; status: TutorStatus; message?: string };

    // TutorPanel is the chat with the tutor. context gives the newest code,
    // test output or selected text at the time of each question.
    let {
        courseSlug,
        lessonId,
        chips = [],
        context = () => ({}),
        suggestions = [],
        onclose,
        class: className = '',
    }: {
        courseSlug: string;
        lessonId: string;
        chips?: TutorChip[];
        context?: () => Context;
        suggestions?: string[];
        onclose: () => void;
        class?: string;
    } = $props();

    let messages = $state<Message[]>([]);
    let input = $state('');
    let list = $state<HTMLElement | null>(null);
    let field = $state<HTMLTextAreaElement | null>(null);
    let controller: AbortController | null = null;
    // reveal is true after the learner confirms. The server then lets the
    // tutor give the full solution. It also does this after three failed runs.
    let reveal = $state(false);
    let confirming = $state(false);

    const streaming = $derived(messages.some((m) => m.role === 'assistant' && m.status === 'streaming'));

    export function focus() {
        field?.focus();
    }

    async function scrollDown() {
        await tick();
        list?.scrollTo({ top: list.scrollHeight });
    }

    // ask sends a question. The page calls it for a button such as "Ask why
    // it failed". While an answer streams, the question waits in the field.
    export async function ask(question: string) {
        question = question.trim();
        if (!question) return;
        if (streaming) {
            input = question;
            field?.focus();
            return;
        }
        const extra = context();
        const history = messages
            .filter((m) => m.content && (m.role === 'user' || m.status === 'done'))
            .slice(-10)
            .map((m) => ({
                role: m.role,
                content: m.role === 'user' && m.selection ? `> ${m.selection}\n\n${m.content}` : m.content,
            }));
        messages.push({ role: 'user', content: question, selection: extra.selection || undefined });
        messages.push({ role: 'assistant', content: '', status: 'streaming' });
        const answer = messages[messages.length - 1] as Extract<Message, { role: 'assistant' }>;
        input = '';
        scrollDown();

        controller = new AbortController();
        const result = await askTutor(
            { question, courseSlug, lessonId, history, reveal: reveal || undefined, ...extra },
            {
                onDelta: (text) => {
                    answer.content += text;
                    scrollDown();
                },
                signal: controller.signal,
            },
        );
        answer.status = result.status;
        answer.message = result.message;
        controller = null;
        scrollDown();
    }

    function close() {
        controller?.abort();
        onclose();
    }

    function onkeydown(event: KeyboardEvent) {
        if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
            event.preventDefault();
            ask(input);
        }
    }
</script>

<section class={cn('flex min-h-0 flex-col bg-card', className)} aria-label="Tutor" data-testid="tutor-panel">
    <header class="flex h-14 flex-none items-center gap-3 border-b px-4">
        <LanternMascot width={26} />
        <h2 class="flex-1 text-[15px] font-semibold">Tutor</h2>
        <span class="text-xs text-muted-foreground">{reveal ? 'Solution allowed' : 'Hints first'}</span>
        <button
            type="button"
            class="inline-flex size-9 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
            aria-label="Close the tutor"
            onclick={close}
        >
            <X class="size-4" />
        </button>
    </header>

    {#if chips.length}
        <ul class="flex flex-none flex-wrap gap-1.5 border-b px-4 py-3" aria-label="What the tutor sees">
            {#each chips as chip (chip.label)}
                <li
                    class={cn(
                        'max-w-full truncate rounded-md px-2 py-0.5 text-xs',
                        chip.mono && 'font-mono',
                        chip.tone === 'accent' && 'bg-accent text-accent-foreground',
                        chip.tone === 'danger' && 'bg-destructive-bg text-destructive',
                        (!chip.tone || chip.tone === 'muted') && 'bg-muted text-muted-foreground',
                    )}
                >
                    {chip.label}
                </li>
            {/each}
        </ul>
    {/if}

    <div
        bind:this={list}
        class="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-5"
        data-testid="tutor-messages"
    >
        {#if !messages.length}
            <div class="flex flex-col items-center gap-3 px-4 py-6 text-center">
                <LanternMascot width={44} />
                <p class="text-sm text-muted-foreground">
                    Ask about this lesson. I give a hint first, so you can find the answer yourself.
                </p>
                {#if suggestions.length}
                    <div class="flex flex-wrap justify-center gap-2">
                        {#each suggestions as suggestion (suggestion)}
                            <button
                                type="button"
                                class="rounded-full border px-3 py-1.5 text-[13px] transition-colors hover:bg-muted"
                                onclick={() => ask(suggestion)}
                            >
                                {suggestion}
                            </button>
                        {/each}
                    </div>
                {/if}
            </div>
        {/if}
        {#each messages as message, i (i)}
            {#if message.role === 'user'}
                <div class="flex flex-col items-end gap-1.5">
                    {#if message.selection}
                        <blockquote
                            class="max-w-[88%] rounded-xl bg-accent px-3 py-2.5 text-[13px] leading-relaxed text-accent-foreground"
                        >
                            {message.selection}
                        </blockquote>
                    {/if}
                    <p
                        class="max-w-[88%] rounded-xl bg-muted px-3.5 py-2.5 text-sm leading-relaxed whitespace-pre-wrap"
                    >
                        {message.content}
                    </p>
                </div>
            {:else}
                <div class="flex gap-2.5" data-testid="tutor-answer">
                    <LanternMascot width={20} />
                    <div class="min-w-0 flex-1">
                        {#if message.status === 'streaming' && !message.content}
                            <p class="text-sm text-muted-foreground">Thinking…</p>
                        {/if}
                        <TutorAnswer markdown={message.content} status={message.status} message={message.message} />
                    </div>
                </div>
            {/if}
        {/each}
    </div>

    {#if !reveal}
        <div class="flex flex-none items-center gap-3 border-t px-4 py-2.5 text-[13px]">
            {#if confirming}
                <p class="flex-1 text-muted-foreground">Try a hint first. Show the full solution anyway?</p>
                <button
                    type="button"
                    class="rounded-md px-2 py-1 font-medium text-foreground hover:bg-muted"
                    onclick={() => {
                        reveal = true;
                        confirming = false;
                    }}
                >
                    Show it
                </button>
                <button
                    type="button"
                    class="rounded-md px-2 py-1 text-muted-foreground hover:bg-muted"
                    onclick={() => (confirming = false)}
                >
                    Keep hints
                </button>
            {:else}
                <button
                    type="button"
                    class="text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
                    onclick={() => (confirming = true)}
                >
                    Show the full solution
                </button>
            {/if}
        </div>
    {/if}

    <form
        class="flex-none border-t p-4"
        onsubmit={(event) => {
            event.preventDefault();
            ask(input);
        }}
    >
        <div class="flex items-end gap-2 rounded-xl bg-muted px-3 py-2 focus-within:ring-2 focus-within:ring-ring/40">
            <label for="tutor-question" class="sr-only">Question for the tutor</label>
            <textarea
                id="tutor-question"
                bind:this={field}
                bind:value={input}
                {onkeydown}
                rows="2"
                maxlength="2000"
                placeholder="Ask about this lesson"
                class="min-h-12 flex-1 resize-none bg-transparent py-1 text-sm outline-none placeholder:text-muted-foreground"
            ></textarea>
            <button
                type="submit"
                class="inline-flex size-9 flex-none items-center justify-center rounded-lg border bg-card text-foreground transition-colors hover:bg-background disabled:opacity-50"
                aria-label="Send the question"
                disabled={streaming || !input.trim()}
            >
                <ArrowUp class="size-4" />
            </button>
        </div>
    </form>
</section>
