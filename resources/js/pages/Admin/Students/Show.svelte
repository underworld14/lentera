<script lang="ts">
    import { Link } from '@inertiajs/svelte';
    import { Ban, BookOpen, ChevronLeft, CircleCheck, Key, Trash2 } from '@lucide/svelte';

    import StudentActionDialogs, { type StudentAction } from '@/components/admin/StudentActionDialogs.svelte';
    import StudentStatusBadge from '@/components/admin/StudentStatusBadge.svelte';
    import { Button } from '@/components/ui/button';
    import AppLayout from '@/layouts/AppLayout.svelte';
    import { initials, numberFormat, timeAgo, type StudentRow } from '@/lib/students';

    interface CourseProgress {
        slug: string;
        title: string;
        done: number;
        lessons: number;
    }
    interface Activity {
        title: string;
        courseTitle: string;
        xp: number;
        at: string;
    }

    let {
        student,
        streak,
        courses,
        recent,
    }: { student: StudentRow; streak: number; courses: CourseProgress[]; recent: Activity[] } = $props();

    let selected = $state<StudentRow | null>(null);
    let action = $state<StudentAction | null>(null);

    function act(next: StudentAction) {
        selected = student;
        action = next;
    }

    const stats = $derived([
        { label: 'XP', value: numberFormat.format(student.xp) },
        { label: 'Streak', value: `${streak} ${streak === 1 ? 'day' : 'days'}` },
        { label: 'Lessons done', value: numberFormat.format(student.lessonsDone) },
        { label: 'Last active', value: student.lastActiveAt ? timeAgo(student.lastActiveAt) : 'Never' },
    ]);

    const percent = (c: CourseProgress) => (c.lessons > 0 ? Math.round((c.done / c.lessons) * 100) : 0);
</script>

<AppLayout width="max-w-[960px]">
    <div class="flex flex-col gap-6">
        <Link
            href="/admin/students"
            class="inline-flex items-center gap-1 self-start text-sm text-muted-foreground hover:text-foreground"
        >
            <ChevronLeft class="size-4" />Students
        </Link>

        <div class="flex flex-wrap items-center gap-4">
            <span
                aria-hidden="true"
                class="flex size-14 flex-none items-center justify-center rounded-full bg-muted text-lg font-semibold text-muted-foreground"
            >
                {initials(student.name)}
            </span>
            <div class="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
                <div class="flex flex-wrap items-center gap-3">
                    <h1 class="text-[28px] leading-tight font-semibold tracking-[-0.02em]">{student.name}</h1>
                    <StudentStatusBadge status={student.status} />
                </div>
                <span class="truncate text-sm text-muted-foreground">{student.email}</span>
            </div>
            <div class="flex flex-wrap gap-2">
                <Button variant="outline" onclick={() => act('reset')}><Key />Reset password</Button>
                {#if student.status === 'disabled'}
                    <Button variant="outline" onclick={() => act('enable')}><CircleCheck />Enable</Button>
                {:else}
                    <Button variant="outline" onclick={() => act('disable')}><Ban />Disable</Button>
                {/if}
                <Button variant="outline" class="text-destructive hover:text-destructive" onclick={() => act('delete')}>
                    <Trash2 />Delete
                </Button>
            </div>
        </div>

        <dl class="flex flex-wrap gap-4">
            {#each stats as stat (stat.label)}
                <div class="flex flex-[1_1_200px] flex-col-reverse gap-1 rounded-xl bg-card px-5 py-[18px] shadow-sm">
                    <dt class="text-[13px] text-muted-foreground">{stat.label}</dt>
                    <dd class="text-2xl leading-8 font-semibold tracking-[-0.01em] tabular-nums">{stat.value}</dd>
                </div>
            {/each}
        </dl>

        <section aria-labelledby="courses-heading" class="overflow-hidden rounded-xl bg-card shadow-sm">
            <div class="flex h-[52px] items-center border-b px-5">
                <h2 id="courses-heading" class="text-base font-semibold">Courses</h2>
            </div>
            {#if courses.length === 0}
                <p class="px-5 py-4 text-sm text-muted-foreground">No course started yet.</p>
            {:else}
                <ul>
                    {#each courses as course (course.slug)}
                        <li class="flex flex-wrap items-center gap-4 border-b px-5 py-3.5 last:border-b-0">
                            <span class="flex-[1_1_180px] text-sm font-medium">{course.title}</span>
                            <div
                                class="h-1.5 flex-[2_1_200px] overflow-hidden rounded-full bg-muted"
                                role="img"
                                aria-label="{course.title}: {percent(course)}% done"
                            >
                                <i class="block h-full rounded-full bg-ring" style="width: {percent(course)}%"></i>
                            </div>
                            <span class="w-[88px] flex-none text-right text-[13px] text-muted-foreground tabular-nums">
                                {course.done} / {course.lessons}
                            </span>
                        </li>
                    {/each}
                </ul>
            {/if}
        </section>

        <section aria-labelledby="activity-heading" class="overflow-hidden rounded-xl bg-card shadow-sm">
            <div class="flex h-[52px] items-center border-b px-5">
                <h2 id="activity-heading" class="text-base font-semibold">Recent activity</h2>
            </div>
            {#if recent.length === 0}
                <p class="px-5 py-4 text-sm text-muted-foreground">No activity yet.</p>
            {:else}
                <ul>
                    {#each recent as item (`${item.at}|${item.courseTitle}|${item.title}`)}
                        <li class="flex items-center gap-3 border-b px-5 py-3 last:border-b-0">
                            <BookOpen class="size-4 flex-none text-muted-foreground" aria-hidden="true" />
                            <span class="flex min-w-0 flex-1 flex-col gap-0.5">
                                <span class="truncate text-sm font-medium">{item.title}</span>
                                <span class="truncate text-[13px] text-muted-foreground">
                                    {item.courseTitle} · {timeAgo(item.at)}
                                </span>
                            </span>
                            {#if item.xp > 0}
                                <span
                                    class="inline-flex h-6 flex-none items-center rounded-full bg-accent px-2.5 text-[13px] font-semibold text-accent-foreground"
                                >
                                    +{item.xp} XP
                                </span>
                            {/if}
                        </li>
                    {/each}
                </ul>
            {/if}
        </section>
    </div>
</AppLayout>

<StudentActionDialogs bind:student={selected} bind:action />
