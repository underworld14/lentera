<script lang="ts">
    import { formatJSONLines } from '@/lib/json-output';

    // RunOutput shows the output of a run. Lines with JSON are indented;
    // the toggle shows the raw text that the program printed.
    let { output }: { output: string } = $props();

    let raw = $state(false);
    const formatted = $derived(formatJSONLines(output));

    const toggle =
        'rounded-md px-2.5 py-1 text-xs font-medium transition-colors hover:text-foreground aria-pressed:bg-muted aria-pressed:text-foreground';
</script>

{#if formatted.changed}
    <div class="mb-3 flex justify-end gap-1 text-muted-foreground" role="group" aria-label="Output view">
        <button type="button" class={toggle} aria-pressed={!raw} onclick={() => (raw = false)}>Formatted</button>
        <button type="button" class={toggle} aria-pressed={raw} onclick={() => (raw = true)}>Raw</button>
    </div>
{/if}
<pre
    class="font-mono text-[12.5px] leading-relaxed wrap-break-word whitespace-pre-wrap"
    data-testid="run-output">{formatted.changed && !raw ? formatted.text : output}</pre>
