export const signedOutMessage = 'You are signed out. Opening the sign-in page…';

// signedOut tells if a fetch request failed because the session ended:
// Authenticate gives a JSON request 401 and sends any other request to
// /login, and the CSRF check gives 403 with X-CSRF-Error: token-mismatch when
// the session and its token are gone. A retry never helps, so the page
// reloads after a moment. Authenticate then sends the learner to the sign-in
// page and back to this page after the sign-in. The code editors keep their
// drafts in localStorage.
export function signedOut(response: Response): boolean {
    const ended =
        response.status === 401 ||
        (response.status === 403 && response.headers.get('X-CSRF-Error') === 'token-mismatch') ||
        (response.redirected && new URL(response.url).pathname === '/login');
    if (ended) setTimeout(() => window.location.reload(), 1500);
    return ended;
}
