// current: the course to continue. started: done lessons, but not current.
export type PathCourseState = 'done' | 'current' | 'started' | 'todo';

export interface PathCourse {
    slug: string;
    title: string;
    language: string;
    lessons: number;
    done: number;
    percent: number;
    state: PathCourseState;
}

export interface PathSummary {
    id: string;
    title: string;
    languages: string[];
    lessons: number;
    doneLessons: number;
    doneCourses: number;
    percent: number;
    courses: PathCourse[];
}

// A path on the index page. recent: the path with the latest activity, which gets the main action.
export interface PathCard extends PathSummary {
    next: NextLesson | null;
    recent: boolean;
}

export interface NextLesson {
    course: string;
    id: string;
    number: string;
}
