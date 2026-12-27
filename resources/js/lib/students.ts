// Helpers of the admin's Students pages.

export type StudentStatus = 'active' | 'must_change_password' | 'disabled';

export interface StudentRow {
    id: number;
    name: string;
    email: string;
    status: StudentStatus;
    lastActiveAt: string | null;
    lessonsDone: number;
    xp: number;
}

export const statusLabels: Record<StudentStatus, string> = {
    active: 'Active',
    must_change_password: 'Must change password',
    disabled: 'Disabled',
};

// The letters leave out 0, o, 1, l and i, so the password is easy to read
// out and to type.
const alphabet = 'abcdefghjkmnpqrstuvwxyz23456789';

// generatePassword makes a temporary password such as "k7mq-x4tp-9hzr":
// 12 random letters and digits, about 59 bits.
export function generatePassword(): string {
    // Bytes of 248 and up are drawn again, so every character is equally
    // likely (248 is the largest multiple of 31 under 256).
    const limit = 256 - (256 % alphabet.length);
    const chars: string[] = [];
    const bytes = new Uint8Array(1);
    while (chars.length < 12) {
        crypto.getRandomValues(bytes);
        if (bytes[0] < limit) chars.push(alphabet[bytes[0] % alphabet.length]);
    }
    return [0, 4, 8].map((i) => chars.slice(i, i + 4).join('')).join('-');
}

export function initials(name: string): string {
    return name
        .trim()
        .split(/\s+/)
        .slice(0, 2)
        .map((part) => part[0]?.toUpperCase() ?? '')
        .join('');
}

export function firstName(name: string): string {
    return name.trim().split(/\s+/)[0] ?? name;
}

const relative = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });
const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['year', 365 * 24 * 3600],
    ['month', 30 * 24 * 3600],
    ['week', 7 * 24 * 3600],
    ['day', 24 * 3600],
    ['hour', 3600],
    ['minute', 60],
];

// timeAgo says how long ago a time was, such as "2 hours ago" or
// "yesterday". It says "Just now" under a minute.
export function timeAgo(iso: string, now = Date.now()): string {
    const seconds = Math.round((new Date(iso).getTime() - now) / 1000);
    for (const [unit, size] of units) {
        if (Math.abs(seconds) >= size) {
            const text = relative.format(Math.round(seconds / size), unit);
            return text.charAt(0).toUpperCase() + text.slice(1);
        }
    }
    return 'Just now';
}

export const numberFormat = new Intl.NumberFormat('en');
