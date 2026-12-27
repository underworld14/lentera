<script lang="ts">
    import LessonFrame from '@/components/lesson/LessonFrame.svelte';
    import type { CourseChapter, LessonLink, LessonVideo } from '@/types/course';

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
            referenceMissing: boolean;
        };
        videos: LessonVideo[];
        chapter: CourseChapter;
        previous: LessonLink | null;
        next: LessonLink | null;
    } = $props();
</script>

<LessonFrame {...props} />
