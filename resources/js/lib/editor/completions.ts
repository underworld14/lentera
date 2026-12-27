import {
    autocompletion,
    completeAnyWord,
    completeFromList,
    completionKeymap,
    ifNotIn,
    snippetCompletion as snippet,
    type Completion,
    type CompletionSource,
} from '@codemirror/autocomplete';
import { EditorState, type Extension } from '@codemirror/state';
import { keymap } from '@codemirror/view';

import { goNames, type CodeFile } from './go-names';
import { normalize } from './languages';

const keywords: Record<string, string[]> = {
    go: 'break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var true false nil'.split(
        ' ',
    ),
    python: 'and as assert async await break class continue def del elif else except False finally for from global if import in is lambda None nonlocal not or pass raise return True try while with yield'.split(
        ' ',
    ),
    javascript:
        'async await break case catch class const continue default delete do else export extends false finally for function if import in instanceof let new null return switch this throw true try typeof undefined var void while yield'.split(
            ' ',
        ),
    sql: 'SELECT FROM WHERE GROUP BY ORDER HAVING LIMIT OFFSET JOIN LEFT INNER ON AS AND OR NOT NULL IS IN LIKE INSERT INTO VALUES UPDATE SET DELETE CREATE TABLE PRIMARY KEY DISTINCT COUNT SUM AVG MIN MAX'.split(
        ' ',
    ),
    c: 'auto break case char const continue default do double else enum extern float for goto if int long return short signed sizeof static struct switch typedef union unsigned void while'.split(
        ' ',
    ),
};
keywords.typescript = [...keywords.javascript, 'interface', 'type', 'enum', 'implements', 'readonly', 'as'];

// The language packages have snippets for func, for, if and class. These
// lists add short snippets that they do not have.
const snippets: Record<string, Completion[]> = {
    go: [
        snippet('for ${i} := 0; ${i} < ${n}; ${i}++ {\n\t${}\n}', {
            label: 'fori',
            detail: 'for loop',
            type: 'snippet',
        }),
        snippet('if err != nil {\n\treturn ${err}\n}', { label: 'iferr', detail: 'error check', type: 'snippet' }),
        snippet('fmt.Println(${})', { label: 'println', detail: 'fmt.Println', type: 'snippet' }),
    ],
    python: [
        snippet('if __name__ == "__main__":\n\t${main()}', { label: 'ifmain', detail: 'main guard', type: 'snippet' }),
        snippet('class ${Name}:\n\tdef __init__(self${}):\n\t\t${pass}', {
            label: 'class',
            detail: 'class',
            type: 'snippet',
        }),
        snippet('print(${})', { label: 'print', detail: 'print', type: 'snippet' }),
    ],
    javascript: [
        snippet('for (let ${i} = 0; ${i} < ${n}; ${i}++) {\n\t${}\n}', {
            label: 'fori',
            detail: 'for loop',
            type: 'snippet',
        }),
        snippet('for (const ${item} of ${items}) {\n\t${}\n}', {
            label: 'forof',
            detail: 'for of loop',
            type: 'snippet',
        }),
        snippet('const ${name} = (${params}) => {\n\t${}\n};', {
            label: 'arrow',
            detail: 'arrow function',
            type: 'snippet',
        }),
        snippet('console.log(${});', { label: 'log', detail: 'console.log', type: 'snippet' }),
    ],
    sql: [
        snippet('SELECT ${columns}\nFROM ${table}\nWHERE ${condition};', {
            label: 'select',
            detail: 'query',
            type: 'snippet',
        }),
        snippet('INSERT INTO ${table} (${columns})\nVALUES (${values});', {
            label: 'insert',
            detail: 'insert',
            type: 'snippet',
        }),
    ],
    c: [
        snippet('int main(void) {\n\t${}\n\treturn 0;\n}', { label: 'main', detail: 'main function', type: 'snippet' }),
        snippet('for (int ${i} = 0; ${i} < ${n}; ${i}++) {\n\t${}\n}', {
            label: 'fori',
            detail: 'for loop',
            type: 'snippet',
        }),
        snippet('printf("${}\\n");', { label: 'printf', detail: 'printf', type: 'snippet' }),
        snippet('#include <${stdio.h}>', { label: 'include', detail: 'include', type: 'snippet' }),
    ],
};
snippets.typescript = snippets.javascript;

// Strings and comments, in the names of the language packages.
const text = ['String', 'FormatString', 'TemplateString', 'Rune', 'Comment', 'LineComment', 'BlockComment'];

// atNewWord stops a list in a string or a comment and after a dot, where a
// keyword never fits.
function atNewWord(source: CompletionSource): CompletionSource {
    return ifNotIn(text, (context) => (context.matchBefore(/\.\s*\w*$/) ? null : source(context)));
}

// completion gives keyword and snippet completion for a course language, and
// words from the file where the language package has no local completion. For
// Go, the server gives the names; others are the other Go files of the lesson.
export function completion(language: string, others: () => CodeFile[] = () => []): Extension {
    const name = normalize(language);
    const list: Completion[] = [
        ...(keywords[name] ?? []).map((label) => ({ label, type: 'keyword' })),
        ...(snippets[name] ?? []),
    ];
    // The sources must keep the same identity. A new function on each call
    // makes the editor start the source again and drop its result.
    const data: { autocomplete: CompletionSource }[] = [{ autocomplete: atNewWord(completeFromList(list)) }];
    if (name === 'go') data.push({ autocomplete: goNames(others) });
    // The Python and JavaScript packages already give the names in the
    // file. Words from the file would show these names two times.
    if (name === 'sql' || name === 'c') data.push({ autocomplete: completeAnyWord });
    return [autocompletion({ icons: true }), keymap.of(completionKeymap), EditorState.languageData.of(() => data)];
}
