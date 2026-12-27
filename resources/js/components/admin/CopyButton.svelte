<script lang="ts">
    import { Check, Copy } from '@lucide/svelte';

    import { Button, type ButtonSize, type ButtonVariant } from '@/components/ui/button';

    // A button that copies text and says so for two seconds.
    let {
        text,
        label = 'Copy',
        variant = 'outline',
        size = 'default',
        class: className,
        ref = $bindable(null),
    }: {
        text: string;
        label?: string;
        variant?: ButtonVariant;
        size?: ButtonSize;
        class?: string;
        ref?: HTMLButtonElement | null;
    } = $props();

    // The result belongs to the text that was copied. A new text shows the label again.
    let result = $state<{ text: string; kind: 'copied' | 'failed' } | null>(null);
    const status = $derived(result?.text === text ? result.kind : 'idle');
    const shown = $derived(status === 'copied' ? 'Copied' : status === 'failed' ? 'Copy failed' : label);
    let timer: ReturnType<typeof setTimeout> | undefined;
    $effect(() => () => clearTimeout(timer));

    async function copy() {
        clearTimeout(timer);
        const copying = text;
        try {
            await navigator.clipboard.writeText(copying);
            result = { text: copying, kind: 'copied' };
        } catch {
            result = { text: copying, kind: 'failed' };
        }
        timer = setTimeout(() => (result = null), 2000);
    }
</script>

<Button bind:ref type="button" aria-label={shown} {variant} {size} class={className} onclick={copy}>
    {#if status === 'copied'}<Check />{:else}<Copy />{/if}
    <!-- The hidden texts keep the width of the longest text, so the buttons next to it do not move. -->
    <span class="inline-grid">
        <span aria-live="polite" class="col-start-1 row-start-1">{shown}</span>
        {#each [label, 'Copied', 'Copy failed'] as sizer (sizer)}
            <span aria-hidden="true" class="invisible col-start-1 row-start-1">{sizer}</span>
        {/each}
    </span>
</Button>
