<script lang="ts">
    import { Moon, Sun } from '@lucide/svelte';
    import { mode, setMode } from 'mode-watcher';

    import { cn } from '@/lib/utils';

    let { class: className = '' }: { class?: string } = $props();

    const dark = $derived(mode.current === 'dark');
    const label = $derived(dark ? 'Switch to light mode' : 'Switch to dark mode');
</script>

<button
    type="button"
    class={cn(
        'inline-flex size-10 flex-none items-center justify-center rounded-lg text-muted-foreground transition-[background-color,transform] duration-150 hover:bg-muted hover:text-foreground active:scale-[.97] motion-reduce:active:scale-100',
        className,
    )}
    aria-label={label}
    title={label}
    onclick={() => setMode(dark ? 'light' : 'dark')}
>
    {#if dark}<Sun class="size-4" />{:else}<Moon class="size-4" />{/if}
</button>
