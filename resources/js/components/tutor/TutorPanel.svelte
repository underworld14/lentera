<script lang="ts">
    import { ArrowUp, X } from '@lucide/svelte';
    import { onMount, tick } from 'svelte';

    import LanternMascot from '@/components/shell/LanternMascot.svelte';
    import TutorAnswer from '@/components/tutor/TutorAnswer.svelte';
    import { deleteTutorChat, loadTutorChat } from '@/lib/tutor-chat';
    import { askTutor, type TutorQuestion, type TutorStatus } from '@/lib/tutor-stream';
    import { cn } from '@/lib/utils';

    export type TutorChip = { label: string; tone?: 'muted' | 'accent' | 'danger'; mono?: boolean };
    type Context = Omit<TutorQuestion, 'question' | 'courseSlug' | 'lessonId' | 'reveal'>;
    type Message =
        | { role: 'user'; content: string; selection?: string }
        | { role: 'assistant'; content: string; status: TutorStatus; message?: string };

    // TutorPanel is the saved chat of one lesson. It stays in the page while it
    // is closed, so an answer goes on. The page puts it in a {#key} block of
    // the lesson. context gives the newest code, test output or selected text
    // at the time of each question.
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

    // saved holds the messages that the server had when the page opened. asked
    // holds the messages since then.
    let saved = $state<Message[]>([]);
    let asked = $state<Message[]>([]);
    let load = $state<'loading' | 'ready' | 'failed'>('loading');
    // answering is true while the server still makes the answer to the last
    // saved question.
    let answering = $state(false);
    let input = $state('');
    let list = $state<HTMLElement | null>(null);
    let field = $state<HTMLTextAreaElement | null>(null);
    let startOverButton = $state<HTMLButtonElement | null>(null);
    // leaving stops the requests of this panel when the learner leaves the
    // lesson. The server still completes and saves the answer.
    const leaving = new AbortController();
    // reveal is true after the learner confirms. The server then lets the
    // tutor give the full solution. It also does this after three failed runs.
    let reveal = $state(false);
    let confirming = $state(false);
    let confirmingDelete = $state(false);
    let deleting = $state(false);
    let deleteError = $state('');

    const messages = $derived([...saved, ...asked]);
    const streaming = $derived(asked.some((m) => m.role === 'assistant' && m.status === 'streaming'));
    const busy = $derived(streaming || answering);

    // loaded ends when the saved chat is complete, or when it did not load.
    let loaded = Promise.resolve();
    onMount(() => {
        loaded = loadSaved();
        return () => leaving.abort();
    });

    async function loadSaved() {
        load = 'loading';
        try {
            for (;;) {
                const chat = await loadTutorChat(courseSlug, lessonId, leaving.signal);
                saved = chat.messages.map((m) =>
                    m.role === 'user' ? { ...m, role: 'user' } : { ...m, role: 'assistant', status: 'done' },
                );
                answering = chat.answering;
                load = 'ready';
                scrollDown();
                if (!chat.answering) return;
                await new Promise((resolve) => setTimeout(resolve, 2000));
                if (leaving.signal.aborted) return;
            }
        } catch {
            if (leaving.signal.aborted) return;
            answering = false;
            load = 'failed';
        }
    }

    // The saved chat also has the questions of this visit.
    async function loadAgain() {
        loaded = loadSaved();
        await loaded;
        if (load === 'ready' && !streaming) asked = [];
    }

    async function startOver() {
        deleting = true;
        deleteError = '';
        const result = await deleteTutorChat(courseSlug, lessonId);
        deleting = false;
        if (!result.ok) {
            deleteError = result.message ?? 'The chat was not deleted. Try again.';
            return;
        }
        saved = [];
        asked = [];
        load = 'ready';
        reveal = false;
        confirming = false;
        confirmingDelete = false;
        focus();
    }

    export function focus() {
        field?.focus({ preventScroll: true });
    }

    // scrollDown shows the newest text. While an answer streams, it leaves a
    // learner alone who scrolled up to read.
    async function scrollDown(following = false) {
        if (following && list && list.scrollHeight - list.scrollTop - list.clientHeight > 40) return;
        await tick();
        list?.scrollTo({ top: list.scrollHeight });
    }

    // ask sends a question. The page calls it for a button such as "Ask why
    // it failed". While an answer streams, the question waits in the field.
    export async function ask(question: string) {
        question = question.trim();
        if (!question) return;
        if (busy) {
            input = question;
            focus();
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
        asked.push({ role: 'user', content: question, selection: extra.selection || undefined });
        asked.push({ role: 'assistant', content: '', status: 'streaming' });
        const answer = asked[asked.length - 1] as Extract<Message, { role: 'assistant' }>;
        input = '';
        scrollDown();

        await loaded;
        const result = await askTutor(
            { question, courseSlug, lessonId, reveal: reveal || undefined, ...extra },
            {
                onDelta: (text) => {
                    scrollDown(true);
                    answer.content += text;
                },
                signal: leaving.signal,
            },
        );
        answer.status = result.status;
        answer.message = result.message;
        scrollDown(true);
    }

    function onkeydown(event: KeyboardEvent) {
        if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
            event.preventDefault();
            ask(input);
        }
    }
</script>

{#snippet thinking()}
    {#if answering}
        <div class="flex gap-2.5" role="status">
            <LanternMascot width={20} />
            <p class="text-sm text-muted-foreground">Thinking…</p>
        </div>
    {/if}
{/snippet}

<section class={cn('flex min-h-0 flex-col bg-card', className)} aria-label="Tutor" data-testid="tutor-panel">
    <header class="flex h-14 flex-none items-center gap-3 border-b px-4">
        <LanternMascot width={26} />
        <h2 class="flex-1 text-[15px] font-semibold">Tutor</h2>
        {#if messages.length && !busy}
            <button
                bind:this={startOverButton}
                type="button"
                class="h-9 rounded-lg px-2.5 text-[13px] max-sm:h-11 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
                onclick={() => (confirmingDelete = true)}
            >
                Start over
            </button>
        {/if}
        <button
            type="button"
            class="inline-flex size-9 items-center justify-center rounded-lg text-muted-foreground max-sm:size-11 transition-colors hover:bg-muted hover:text-foreground"
            aria-label="Close the tutor"
            onclick={onclose}
        >
            <X class="size-4" />
        </button>
    </header>

    {#if confirmingDelete && !busy}
        <div class="flex flex-none flex-wrap items-center gap-x-3 gap-y-1 border-b px-4 py-2.5 text-[13px]">
            <p class="flex-1 text-muted-foreground">Delete this chat?</p>
            <button
                type="button"
                class="rounded-md px-2 py-1 font-medium text-destructive max-sm:h-11 max-sm:px-3 hover:bg-muted disabled:opacity-50"
                disabled={deleting}
                onclick={startOver}
            >
                Delete
            </button>
            <button
                type="button"
                class="rounded-md px-2 py-1 text-muted-foreground max-sm:h-11 max-sm:px-3 hover:bg-muted"
                onclick={() => {
                    confirmingDelete = false;
                    deleteError = '';
                    startOverButton?.focus();
                }}
            >
                Keep
            </button>
            {#if deleteError}
                <p role="alert" class="basis-full text-destructive">{deleteError}</p>
            {/if}
        </div>
    {:else if chips.length}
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
        {#if load === 'failed'}
            <div class="flex items-center gap-3 text-[13px] text-muted-foreground" role="status">
                <p class="flex-1">The earlier chat did not load.</p>
                {#if !streaming}
                    <button
                        type="button"
                        class="rounded-md px-2 py-1 font-medium text-foreground max-sm:h-11 max-sm:px-3 hover:bg-muted"
                        onclick={loadAgain}
                    >
                        Try again
                    </button>
                {/if}
            </div>
        {/if}
        {#if !messages.length && load === 'loading'}
            <p class="text-center text-sm text-muted-foreground">Loading the chat…</p>
        {:else if !messages.length && !answering}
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
            {#if i === saved.length}{@render thinking()}{/if}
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
        {#if !asked.length}{@render thinking()}{/if}
    </div>

    <div class="flex flex-none items-center gap-3 border-t px-4 py-2.5 text-[13px]">
        {#if reveal}
            <p class="text-muted-foreground">Solution allowed</p>
        {:else if confirming}
            <p class="flex-1 text-muted-foreground">Try a hint first. Show the full solution anyway?</p>
            <button
                type="button"
                class="rounded-md px-2 py-1 font-medium text-foreground max-sm:h-11 max-sm:px-3 hover:bg-muted"
                onclick={() => {
                    reveal = true;
                    confirming = false;
                }}
            >
                Show it
            </button>
            <button
                type="button"
                class="rounded-md px-2 py-1 text-muted-foreground max-sm:h-11 max-sm:px-3 hover:bg-muted"
                onclick={() => (confirming = false)}
            >
                Keep hints
            </button>
        {:else}
            <button
                type="button"
                class="text-muted-foreground underline-offset-2 hover:text-foreground hover:underline max-sm:h-11"
                onclick={() => (confirming = true)}
            >
                Show the full solution
            </button>
        {/if}
    </div>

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
                class="min-h-12 flex-1 resize-none bg-transparent py-1 text-sm outline-none max-sm:text-base placeholder:text-muted-foreground"
            ></textarea>
            <button
                type="submit"
                class="inline-flex size-9 flex-none items-center justify-center rounded-lg border bg-card max-sm:size-11 text-foreground transition-colors hover:bg-background disabled:opacity-50"
                aria-label="Send the question"
                disabled={busy || !input.trim()}
            >
                <ArrowUp class="size-4" />
            </button>
        </div>
    </form>
</section>
