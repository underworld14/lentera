<script lang="ts">
    import LessonFrame from '@/components/lesson/LessonFrame.svelte';
    import QuizQuestions from '@/components/lesson/QuizQuestions.svelte';
    import type { CourseChapter, LessonLink, LessonVideo, QuizQuestion } from '@/types/course';

    let props: {
        course: { slug: string; title: string };
        lesson: {
            id: string;
            title: string;
            kind: string;
            chapterTitle: string;
            html: string;
            done: boolean;
            needsPass: boolean;
        };
        videos: LessonVideo[];
        chapter: CourseChapter;
        previous: LessonLink | null;
        next: LessonLink | null;
        questions: QuizQuestion[];
    } = $props();

    let correct = $state<number[] | null>(null);
    let frame = $state<LessonFrame | null>(null);

    const lessonUrl = $derived(`/courses/${props.course.slug}/lessons/${props.lesson.id}`);
</script>

<LessonFrame
    bind:this={frame}
    {...props}
    answers={correct}
    canComplete={correct !== null}
    cannotCompleteText="Answer all questions correctly to complete this lesson."
>
    {#snippet pane()}
        <QuizQuestions {lessonUrl} questions={props.questions} bind:correct onexplain={(q) => frame?.ask(q)} />
    {/snippet}
</LessonFrame>
