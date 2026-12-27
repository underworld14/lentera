<script lang="ts">
    import CircleAlert from '@lucide/svelte/icons/circle-alert';
    import WifiOff from '@lucide/svelte/icons/wifi-off';
    import { renderTutorMarkdown } from '@/lib/tutor-markdown';
    import type { TutorStatus } from '@/lib/tutor-stream';

    type Props = {
        markdown: string;
        status: TutorStatus;
        message?: string;
    };

    let { markdown, status, message }: Props = $props();

    let html = $derived(renderTutorMarkdown(markdown));
</script>

{#if status === 'offline'}
    <div class="flex items-start gap-2 rounded-lg border border-border bg-muted/40 p-3 text-sm" role="status">
        <WifiOff class="mt-0.5 size-4 shrink-0 text-muted-foreground" />
        <div>
            <p class="font-medium">Offline</p>
            <p class="text-muted-foreground">The tutor needs internet. Your lesson still works.</p>
        </div>
    </div>
{:else if status === 'limited' || status === 'error'}
    <div class="flex items-start gap-2 rounded-lg border border-border bg-muted/40 p-3 text-sm" role="alert">
        <CircleAlert class="mt-0.5 size-4 shrink-0 text-muted-foreground" />
        <p>{message ?? 'The tutor is not available.'}</p>
    </div>
{/if}

{#if markdown}
    <!-- html comes from renderTutorMarkdown, which sanitizes it with DOMPurify. -->
    <div class="tutor-answer text-sm leading-relaxed" aria-live="polite" aria-busy={status === 'streaming'}>
        {@html html}
    </div>
{/if}

<style>
    .tutor-answer :global {
        p,
        ul,
        ol,
        pre {
            margin-block: 0.5rem;
        }
        ul {
            list-style: disc;
            padding-inline-start: 1.25rem;
        }
        ol {
            list-style: decimal;
            padding-inline-start: 1.25rem;
        }
        code {
            font-family: var(--font-mono, ui-monospace, monospace);
            font-size: 0.85em;
        }
        pre {
            overflow-x: auto;
            border-radius: 0.5rem;
            background: var(--muted);
            padding: 0.75rem;
        }
        a {
            text-decoration: underline;
        }
    }
</style>
