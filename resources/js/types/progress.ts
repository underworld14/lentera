export interface DailyProgress {
    todayXp: number;
    goalXp: number;
    streak: number;
    totalXp: number;
    // The last seven study days. The last one is today.
    week: WeekDay[];
}

export interface WeekDay {
    date: string;
    studied: boolean;
}

// The server's "completion" flash, or the data of a passed challenge.
export interface Completion {
    lesson: string;
    xp: number;
    chapter?: { title: string; lessons: number } | null;
}
