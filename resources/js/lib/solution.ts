import { signedOut } from '@/lib/session';
import { xsrfToken } from '@/lib/xsrf';

export type SolutionFile = { name: string; language: string; content: string };

// fetchSolution gets the reference solution of a lesson. The server records
// the view, so the first pass after it gives no XP.
export async function fetchSolution(lessonUrl: string): Promise<SolutionFile[]> {
    const response = await fetch(`${lessonUrl}/solution`, {
        method: 'POST',
        headers: { Accept: 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
    });
    if (signedOut(response) || !response.ok) {
        throw new Error(`solution request failed: ${response.status}`);
    }
    const body = (await response.json()) as { files: SolutionFile[] };
    return body.files;
}
