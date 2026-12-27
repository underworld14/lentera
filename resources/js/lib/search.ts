import { signedOut } from '@/lib/session';
import type { SearchResults } from '@/types/course';

// searchContent asks the server for lessons and courses that match q.
export async function searchContent(q: string, signal: AbortSignal): Promise<SearchResults> {
    const response = await fetch(`/search?${new URLSearchParams({ q })}`, {
        headers: { Accept: 'application/json' },
        signal,
    });
    if (signedOut(response) || !response.ok) {
        throw new Error(`search failed: ${response.status}`);
    }
    return (await response.json()) as SearchResults;
}
