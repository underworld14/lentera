// The types of the practice pages. They match the Go views in
// handlers/practice_handler.go and handlers/practice_pages_handler.go.

export interface PracticeFile {
    name: string;
    language: string;
    content: string;
}

export interface PracticeLanguage {
    signature: string;
    starter: PracticeFile[];
    tests: PracticeFile[];
}

export interface PracticeProblem {
    id: number;
    slug: string;
    title: string;
    statement: string;
    concepts: string[];
    rating: number;
    source: string;
    license: string;
    languages: Record<string, PracticeLanguage>;
}

// PracticeFeatures turns on the parts that need more than the sandbox.
// generate and explain need the LLM. reviewAI is true only on a problem that
// has a buggy AI variant. flag is always on.
export interface PracticeFeatures {
    generate: boolean;
    flag: boolean;
    reviewAI: boolean;
    explain: boolean;
}

export interface PracticeQueueItem {
    problemId: number;
    title: string;
    concepts: string[];
    review: boolean;
    difficulty: Difficulty;
    generated: boolean;
    url: string;
}

export interface PracticeQueue {
    size: number;
    done: number;
    items: PracticeQueueItem[];
}

export interface LessonLink {
    title: string;
    url: string;
}

export interface PracticeSkill {
    concept: string;
    rating: number;
    rated: boolean;
    solved: number;
    locked: boolean;
    lessons: LessonLink[];
    next: string;
    memory: PracticeMemory | null;
}

// PracticeMemory is how well the student remembers a concept. strength is from
// 0 to 1. reviewIn is the number of days to the next review, and review is the
// URL of the due problem.
export interface PracticeMemory {
    strength: number;
    reviewIn: number;
    review: string;
}

export type Difficulty = 'Easy' | 'Medium' | 'Hard';

// PracticeResult is the result of a practice submit. The page keeps it in
// sessionStorage, so the next problem in the queue can show it.
export interface PracticeResult {
    title: string;
    passed: boolean;
    rated: boolean;
    concept: string;
    before: number;
    after: number;
    nextReview: string | null;
}

export const languageNames: Record<string, string> = {
    go: 'Go',
    python: 'Python',
    typescript: 'TypeScript',
};

// conceptName makes a concept tag readable: "binary-trees" is "Binary trees".
export function conceptName(concept: string): string {
    const words = concept.replace(/[-_]+/g, ' ').trim();
    return words.charAt(0).toUpperCase() + words.slice(1);
}

// ratingWidth gives the width of a rating bar in percent. The bar goes from
// 600 to 1,600.
export function ratingWidth(rating: number): number {
    return Math.max(4, Math.min(100, ((rating - 600) / 1000) * 100));
}

export function formatRating(rating: number): string {
    return Math.round(rating).toLocaleString('en-US');
}

// PracticeReviewAI is the buggy AI variant of a generated problem.
export interface PracticeReviewAI {
    language: string;
    file: string;
    code: string;
    targetTest: string;
    lineCheck: boolean;
}

// PracticeExplanation is the grade that the tutor gives to an explanation.
export interface PracticeExplanation {
    id: number;
    grade: number;
    maxGrade: number;
    feedback: string;
}
