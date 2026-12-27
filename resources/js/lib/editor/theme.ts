import { HighlightStyle } from '@codemirror/language';
import { EditorView } from '@codemirror/view';
import { tags } from '@lezer/highlight';

// The colors of the classes are in app.css. The code blocks of a lesson use
// the same classes (codeColors).
export const highlight = HighlightStyle.define([
    { tag: [tags.keyword, tags.controlKeyword, tags.moduleKeyword, tags.operatorKeyword], class: 'syn-k' },
    { tag: [tags.string, tags.special(tags.string), tags.regexp], class: 'syn-s' },
    { tag: [tags.typeName, tags.className, tags.namespace, tags.standard(tags.typeName)], class: 'syn-t' },
    {
        tag: [tags.function(tags.variableName), tags.function(tags.propertyName), tags.macroName],
        class: 'syn-f',
    },
    { tag: [tags.comment, tags.lineComment, tags.blockComment], class: 'syn-c' },
    { tag: [tags.number, tags.bool, tags.null, tags.atom], class: 'syn-n' },
]);

export const theme = EditorView.theme({
    '&': { height: '100%', backgroundColor: 'var(--code-bg)', color: 'var(--foreground)', fontSize: '13.5px' },
    '&.cm-focused': { outline: 'none' },
    '.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: '1.75', padding: '14px 0' },
    '.cm-content': { caretColor: 'var(--foreground)', paddingRight: '24px' },
    '.cm-gutters': { backgroundColor: 'var(--code-bg)', color: 'var(--syn-c)', border: 'none' },
    '.cm-lineNumbers .cm-gutterElement': { padding: '0 14px 0 18px', minWidth: '44px' },
    '.cm-activeLine': { backgroundColor: 'color-mix(in oklab, var(--accent) 55%, transparent)' },
    '.cm-activeLineGutter': { backgroundColor: 'transparent', color: 'var(--foreground)' },
    '.cm-cursor': { borderLeftColor: 'var(--foreground)' },
    '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection': {
        backgroundColor: 'color-mix(in oklab, var(--ring) 30%, transparent) !important',
    },
    '.cm-matchingBracket': { backgroundColor: 'var(--muted)', outline: '1px solid var(--border)' },
    '.cm-tooltip': {
        backgroundColor: 'var(--popover)',
        color: 'var(--popover-foreground)',
        border: 'none',
        borderRadius: '10px',
        boxShadow: 'var(--shadow-toast)',
        overflow: 'hidden',
    },
    '.cm-tooltip.cm-tooltip-autocomplete > ul': {
        fontFamily: 'var(--font-mono)',
        fontSize: '13px',
        padding: '4px',
        minWidth: '260px',
        maxWidth: 'min(560px, 95vw)',
        maxHeight: '248px',
    },
    '.cm-tooltip.cm-tooltip-autocomplete > ul > li': {
        display: 'flex',
        alignItems: 'center',
        borderRadius: '6px',
        padding: '4px 8px',
        lineHeight: '22px',
    },
    '.cm-tooltip.cm-tooltip-autocomplete > ul > li[aria-selected]': {
        backgroundColor: 'var(--accent)',
        color: 'var(--foreground)',
    },
    '.cm-completionDetail': {
        color: 'var(--muted-foreground)',
        fontStyle: 'normal',
        fontSize: '12px',
        marginLeft: 'auto',
        paddingLeft: '16px',
        minWidth: '0',
        overflow: 'hidden',
        textOverflow: 'ellipsis',
    },
    // A small badge with one letter for the kind, as in the design.
    '.cm-completionIcon': {
        width: '18px',
        height: '18px',
        flex: 'none',
        padding: '0',
        marginRight: '10px',
        borderRadius: '4px',
        backgroundColor: 'color-mix(in oklab, var(--syn-t) 18%, transparent)',
        color: 'var(--syn-t)',
        fontSize: '11px',
        lineHeight: '18px',
        textAlign: 'center',
        opacity: '1',
    },
    '.cm-completionIcon:after, .cm-completionIcon-text:after': { content: "'w'", fontSize: '11px' },
    '.cm-completionIcon-variable:after, .cm-completionIcon-property:after': { content: "'v'" },
    '.cm-completionIcon-function:after, .cm-completionIcon-method:after': { content: "'f'" },
    '.cm-completionIcon-constant:after': { content: "'c'" },
    '.cm-completionIcon-namespace:after': { content: "'p'" },
    '.cm-completionIcon-keyword:after': { content: "'k'" },
    '.cm-completionIcon-type:after, .cm-completionIcon-class:after, .cm-completionIcon-interface:after': {
        content: "'t'",
    },
    '.cm-completionIcon-snippet:after': { content: "'s'" },
    '.cm-completionIcon-function, .cm-completionIcon-method': {
        backgroundColor: 'color-mix(in oklab, var(--syn-f) 18%, transparent)',
        color: 'var(--syn-f)',
    },
    '.cm-completionIcon-keyword, .cm-completionIcon-snippet': {
        backgroundColor: 'color-mix(in oklab, var(--syn-k) 18%, transparent)',
        color: 'var(--syn-k)',
    },
});
