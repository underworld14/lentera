<script lang="ts">
    import { MessageCircle } from '@lucide/svelte';

    import { cn } from '@/lib/utils';

    let { open, onclick }: { open: boolean; onclick: () => void } = $props();

    let button = $state<HTMLButtonElement | null>(null);

    export function focus() {
        button?.focus();
    }
</script>

<button
    bind:this={button}
    type="button"
    aria-pressed={open}
    class={cn(
        'inline-flex h-10 flex-none items-center gap-2 rounded-lg px-3 text-sm font-medium transition-[background-color,transform] duration-150 active:scale-[.97] motion-reduce:active:scale-100 max-sm:size-11 max-sm:justify-center max-sm:px-0',
        open ? 'bg-accent text-accent-foreground' : 'text-muted-foreground hover:bg-muted hover:text-foreground',
    )}
    {onclick}
    data-testid="ask-tutor"
>
    <MessageCircle class="size-5 sm:size-4" />
    <span class="max-sm:sr-only">Ask tutor</span>
</button>
