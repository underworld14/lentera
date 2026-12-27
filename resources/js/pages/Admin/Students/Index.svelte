<script lang="ts">
    import { Link } from '@inertiajs/svelte';
    import { Ban, ChartLine, CircleCheck, EllipsisVertical, Key, Plus, Trash2, Users } from '@lucide/svelte';

    import AddStudentDialog from '@/components/admin/AddStudentDialog.svelte';
    import StudentActionDialogs, { type StudentAction } from '@/components/admin/StudentActionDialogs.svelte';
    import StudentStatusBadge from '@/components/admin/StudentStatusBadge.svelte';
    import { Button } from '@/components/ui/button';
    import * as DropdownMenu from '@/components/ui/dropdown-menu';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { initials, numberFormat, timeAgo, type StudentRow } from '@/lib/students';

    let { students }: { students: StudentRow[] } = $props();

    let adding = $state(false);
    let selected = $state<StudentRow | null>(null);
    let action = $state<StudentAction | null>(null);

    function act(student: StudentRow, next: StudentAction) {
        selected = student;
        action = next;
    }

    const cell = 'px-5 py-3 border-b align-middle';
    const headCell = 'px-5 py-3 border-b text-left text-[13px] font-medium text-muted-foreground';
</script>

<AppLayout width="max-w-[1120px]">
    <div class="flex flex-col gap-6">
        <div class="flex flex-wrap items-center gap-3">
            <h1 class="flex-1 text-[32px] leading-tight font-semibold tracking-[-0.02em]">Students</h1>
            {#if students.length > 0}
                <Button onclick={() => (adding = true)}><Plus />Add student</Button>
            {/if}
        </div>

        {#if students.length === 0}
            <section class="flex flex-col items-center gap-4 rounded-xl bg-card px-6 py-14 text-center shadow-sm">
                <span
                    aria-hidden="true"
                    class="flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground"
                >
                    <Users class="size-5" />
                </span>
                <h2 class="text-base font-semibold">No students yet</h2>
                <Button onclick={() => (adding = true)}><Plus />Add student</Button>
            </section>
        {:else}
            <div class="-m-0.5 overflow-x-auto p-0.5">
                <table
                    class="w-full min-w-[760px] border-separate border-spacing-0 overflow-clip rounded-xl bg-card text-sm tabular-nums shadow-sm [&_tbody_tr:last-child>*]:border-b-0"
                >
                    <thead>
                        <tr>
                            <th scope="col" class="{headCell} w-[36%]">Student</th>
                            <th scope="col" class="{headCell} w-[22%]">Status</th>
                            <th scope="col" class="{headCell} w-[14%]">Last active</th>
                            <th scope="col" class="{headCell} w-[12%]">Lessons done</th>
                            <th scope="col" class="{headCell} w-[9%]">XP</th>
                            <th scope="col" class="{headCell} w-[7%]"><span class="sr-only">Actions</span></th>
                        </tr>
                    </thead>
                    <tbody>
                        {#each students as student (student.id)}
                            <tr>
                                <th scope="row" class="{cell} text-left font-normal">
                                    <div class="flex min-w-0 items-center gap-3">
                                        <span
                                            aria-hidden="true"
                                            class="flex size-8 flex-none items-center justify-center rounded-full bg-muted text-xs font-semibold text-muted-foreground"
                                        >
                                            {initials(student.name)}
                                        </span>
                                        <span class="flex min-w-0 flex-col gap-0.5">
                                            <Link
                                                href="/admin/students/{student.id}"
                                                class="truncate font-medium hover:underline hover:decoration-ring hover:underline-offset-4"
                                            >
                                                {student.name}
                                            </Link>
                                            <span class="truncate text-[13px] text-muted-foreground">
                                                {student.email}
                                            </span>
                                        </span>
                                    </div>
                                </th>
                                <td class={cell}><StudentStatusBadge status={student.status} /></td>
                                <td class="{cell} text-muted-foreground">
                                    {#if student.lastActiveAt}
                                        {timeAgo(student.lastActiveAt)}
                                    {:else}
                                        <span aria-hidden="true">–</span><span class="sr-only">Never</span>
                                    {/if}
                                </td>
                                <td class={cell}>{numberFormat.format(student.lessonsDone)}</td>
                                <td class={cell}>{numberFormat.format(student.xp)}</td>
                                <td class="{cell} text-right">
                                    <DropdownMenu.Root>
                                        <DropdownMenu.Trigger>
                                            {#snippet child({ props })}
                                                <Button
                                                    {...props}
                                                    variant="ghost"
                                                    size="icon"
                                                    class="text-muted-foreground"
                                                    aria-label="Actions for {student.name}"
                                                >
                                                    <EllipsisVertical />
                                                </Button>
                                            {/snippet}
                                        </DropdownMenu.Trigger>
                                        <DropdownMenu.Content align="end" class="w-[200px]">
                                            <DropdownMenu.Item>
                                                {#snippet child({ props })}
                                                    <Link {...props} href="/admin/students/{student.id}">
                                                        <ChartLine class="text-muted-foreground" />View progress
                                                    </Link>
                                                {/snippet}
                                            </DropdownMenu.Item>
                                            <DropdownMenu.Item onSelect={() => act(student, 'reset')}>
                                                <Key class="text-muted-foreground" />Reset password
                                            </DropdownMenu.Item>
                                            {#if student.status === 'disabled'}
                                                <DropdownMenu.Item onSelect={() => act(student, 'enable')}>
                                                    <CircleCheck class="text-muted-foreground" />Enable
                                                </DropdownMenu.Item>
                                            {:else}
                                                <DropdownMenu.Item onSelect={() => act(student, 'disable')}>
                                                    <Ban class="text-muted-foreground" />Disable
                                                </DropdownMenu.Item>
                                            {/if}
                                            <DropdownMenu.Separator />
                                            <DropdownMenu.Item
                                                variant="destructive"
                                                onSelect={() => act(student, 'delete')}
                                            >
                                                <Trash2 />Delete
                                            </DropdownMenu.Item>
                                        </DropdownMenu.Content>
                                    </DropdownMenu.Root>
                                </td>
                            </tr>
                        {/each}
                    </tbody>
                </table>
            </div>
        {/if}
    </div>
</AppLayout>

<AddStudentDialog bind:open={adding} />
<StudentActionDialogs bind:student={selected} bind:action />
