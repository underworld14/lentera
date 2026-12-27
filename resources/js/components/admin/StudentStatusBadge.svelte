<script lang="ts">
    import { cn } from '@/lib/utils';
    import { statusLabels, type StudentStatus } from '@/lib/students';

    let { status }: { status: StudentStatus } = $props();

    const tones: Record<StudentStatus, string> = {
        active: 'bg-success-bg text-success',
        must_change_password: 'bg-accent text-accent-foreground',
        disabled: 'bg-muted text-muted-foreground',
    };
</script>

<span
    class={cn(
        'inline-flex h-[22px] items-center gap-1 rounded-full px-2 text-xs font-medium whitespace-nowrap',
        tones[status],
    )}
>
    <span aria-hidden="true" class="size-1.5 rounded-full bg-current"></span>
    {statusLabels[status]}
</span>
