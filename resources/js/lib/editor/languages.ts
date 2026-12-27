import { completeFromList, ifNotIn } from '@codemirror/autocomplete';
import { LanguageSupport } from '@codemirror/language';
import type { Extension } from '@codemirror/state';
import { styleTags, tags } from '@lezer/highlight';

// languageExtension loads the CodeMirror language of a course language. The
// page loads only the language that it needs. Languages that CodeMirror does
// not know (yaml, text) get no highlight.
export async function languageExtension(language: string): Promise<Extension> {
    switch (normalize(language)) {
        case 'go':
            return go(await import('@codemirror/lang-go'));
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

// go is the go() of the package without its keywords and its names of the
// file. completion() gives these, and the names have their types.
function go({ goLanguage, snippets }: typeof import('@codemirror/lang-go')): Extension {
    const quiet = ['String', 'LineComment', 'BlockComment', 'DefName', 'LabelName', 'FieldName', '.'];
    // The package gives a color to sum() but not to fmt.Println().
    const calls = styleTags({
        'CallExpr/SelectorExpr/FieldName MethodDecl/FieldName': tags.function(tags.propertyName),
    });
    return new LanguageSupport(goLanguage.configure({ props: [calls] }), [
        goLanguage.data.of({ autocomplete: ifNotIn(quiet, completeFromList(snippets)) }),
    ]);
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
