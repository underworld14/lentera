import type { Extension } from '@codemirror/state';

// languageExtension loads the CodeMirror language of a course language. The
// page loads only the language that it needs. Languages that CodeMirror does
// not know (yaml, text) get no highlight.
export async function languageExtension(language: string): Promise<Extension> {
    switch (normalize(language)) {
        case 'go':
            return (await import('@codemirror/lang-go')).go();
        case 'python':
            return (await import('@codemirror/lang-python')).python();
        case 'javascript':
            return (await import('@codemirror/lang-javascript')).javascript();
        case 'typescript':
            return (await import('@codemirror/lang-javascript')).javascript({ typescript: true });
        case 'sql':
            return (await import('@codemirror/lang-sql')).sql();
        case 'c':
            return (await import('@codemirror/lang-cpp')).cpp();
        default:
            return [];
    }
}

// normalize maps file and course language names to one name.
export function normalize(language: string): string {
    const name = language.toLowerCase();
    if (name === 'js') return 'javascript';
    if (name === 'ts') return 'typescript';
    if (name === 'py') return 'python';
    if (name === 'golang') return 'go';
    if (name === 'h' || name === 'cpp') return 'c';
    return name;
}
