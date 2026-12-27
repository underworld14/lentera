// An upcoming lesson is not locked: the learner can open it.
export type ProgressState = 'done' | 'current' | 'upcoming';

export interface CourseLesson {
    id: string;
    number: string;
    title: string;
    kind: string;
    state: ProgressState;
}

export interface CourseChapter {
    number: number;
    title: string;
    state: ProgressState;
    done: number;
    lessons: CourseLesson[];
}

export interface CourseSummary {
    slug: string;
    title: string;
    language: string;
}

export interface LessonLink {
    id: string;
    title: string;
}

export interface LessonVideo {
    title: string;
    // file: MEDIA_DIR, drive: Drive preview player, missing: no source.
    source: 'file' | 'drive' | 'link' | 'missing';
    src: string;
}

export interface QuizQuestion {
    question: string;
    options: string[];
}

export interface SearchLesson {
    courseSlug: string;
    courseTitle: string;
    id: string;
    number: string;
    title: string;
    chapterTitle: string;
    kind: string;
}

export interface SearchCourse {
    slug: string;
    title: string;
    lessons: number;
}

export interface SearchResults {
    lessons: SearchLesson[];
    courses: SearchCourse[];
}
