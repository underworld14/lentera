<script lang="ts">
    import { Check } from '@lucide/svelte';
    import type { Snippet } from 'svelte';

    import { cn } from '@/lib/utils';

    // ChoiceCard is one radio choice of a group, drawn as a card.
    let {
        checked,
        onselect,
        title,
        detail = '',
        testid = undefined,
        children,
    }: {
        checked: boolean;
        onselect: () => void;
        title: string;
        detail?: string;
        testid?: string;
        children?: Snippet;
    } = $props();
</script>

<button
    type="button"
    role="radio"
    aria-checked={checked}
    class={cn(
        'flex min-h-16 w-full items-center gap-3 rounded-xl border bg-card px-5 py-4 text-left transition-[border-color,background-color,transform] duration-150 hover:bg-muted/50 active:scale-[.99] motion-reduce:active:scale-100',
        checked && 'border-primary shadow-[0_0_0_1px_var(--primary)]',
    )}
    data-testid={testid}
    onclick={onselect}
>
    {@render children?.()}
    <span class="flex min-w-0 flex-1 flex-col gap-0.5">
        <span class="text-[15px] font-semibold">{title}</span>
        {#if detail}<span class="text-[13px] text-muted-foreground">{detail}</span>{/if}
    </span>
    {#if checked}<Check class="size-4 flex-none text-primary" />{/if}
</button>
