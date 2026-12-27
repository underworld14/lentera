<script lang="ts">
    import { cn } from '@/lib/utils';
    import { conceptName } from '@/types/practice';

    let { concept, class: className = '' }: { concept: string; class?: string } = $props();
</script>

<span
    class={cn(
        'inline-flex h-6 flex-none items-center rounded-md bg-muted px-2 text-xs font-medium whitespace-nowrap',
        className,
    )}
>
    {conceptName(concept)}
</span>
