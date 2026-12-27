import { signedOut } from '@/lib/session';
import { xsrfToken } from '@/lib/xsrf';

// checkQuizAnswer asks the server if option is the answer to a question.
// The page never gets the answer index.
export async function checkQuizAnswer(lessonUrl: string, question: number, option: number): Promise<boolean> {
    const response = await fetch(`${lessonUrl}/quiz-answers`, {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
            Accept: 'application/json',
            'X-XSRF-TOKEN': xsrfToken(),
        },
        body: JSON.stringify({ question, option }),
    });
    if (signedOut(response) || !response.ok) {
        throw new Error(`answer check failed: ${response.status}`);
    }
    const body = (await response.json()) as { correct: boolean };
    return body.correct;
}
