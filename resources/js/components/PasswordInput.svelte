<script lang="ts">
    import { Eye, EyeOff } from '@lucide/svelte';
    import type { HTMLInputAttributes } from 'svelte/elements';

    import { Input } from '@/components/ui/input';
    import { cn } from '@/lib/utils';

    // A password field with a show and hide button inside it.
    let {
        value = $bindable(),
        class: className,
        mono = false,
        initiallyShown = false,
        ...rest
    }: Omit<HTMLInputAttributes, 'type' | 'files'> & { mono?: boolean; initiallyShown?: boolean } = $props();

    // svelte-ignore state_referenced_locally
    let shown = $state(initiallyShown);
</script>

<div class="relative min-w-0 flex-1">
    <Input
        bind:value
        type={shown ? 'text' : 'password'}
        class={cn('pr-11', mono && 'font-mono', className)}
        {...rest}
    />
    <button
        type="button"
        class="absolute top-1 right-1 flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
        aria-label="Show password"
        aria-pressed={shown}
        onclick={() => (shown = !shown)}
    >
        {#if shown}<EyeOff class="size-4" />{:else}<Eye class="size-4" />{/if}
    </button>
</div>
