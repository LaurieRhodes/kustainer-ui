/**
 * KQL Theme for Monaco Editor
 * Defines color scheme for syntax highlighting
 */

export const KQL_THEME_NAME = 'kusto-light';

/**
 * KQL Light Theme Definition
 */
export const KQL_THEME = {
    base: 'vs',
    inherit: true,
    rules: [
        { token: 'keyword', foreground: '0000FF', fontStyle: 'bold' },
        { token: 'keyword.operator', foreground: '0000FF', fontStyle: 'bold' },
        { token: 'keyword.function', foreground: '795E26' },
        { token: 'keyword.function.agg', foreground: '795E26', fontStyle: 'bold' },
        { token: 'keyword.command', foreground: 'AF00DB', fontStyle: 'bold' },
        { token: 'keyword.type', foreground: '267F99' },
        { token: 'operator.pipe', foreground: '0000FF', fontStyle: 'bold' },
        { token: 'comment', foreground: '008000', fontStyle: 'italic' },
        { token: 'string', foreground: 'A31515' },
        { token: 'number', foreground: '098658' }
    ],
    colors: {}
};

/**
 * Define KQL theme in Monaco
 */
export function defineKQLTheme() {
    monaco.editor.defineTheme(KQL_THEME_NAME, KQL_THEME);
}
