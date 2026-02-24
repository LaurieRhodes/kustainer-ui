/**
 * KQL (Kusto Query Language) Syntax Definition for Monaco Editor
 * Defines tokens, keywords, operators, and syntax highlighting rules
 */

export const KQL_LANGUAGE_ID = 'kusto';

/**
 * Register KQL language with Monaco
 */
export function registerKQLLanguage() {
    monaco.languages.register({ id: KQL_LANGUAGE_ID });
}

/**
 * KQL Language Configuration
 * Defines comments, brackets, and auto-closing pairs
 */
export const KQL_LANGUAGE_CONFIG = {
    comments: {
        lineComment: '//',
        blockComment: ['/*', '*/']
    },
    brackets: [
        ['{', '}'],
        ['[', ']'],
        ['(', ')']
    ],
    autoClosingPairs: [
        { open: '{', close: '}' },
        { open: '[', close: ']' },
        { open: '(', close: ')' },
        { open: '"', close: '"' },
        { open: "'", close: "'" }
    ],
    surroundingPairs: [
        { open: '{', close: '}' },
        { open: '[', close: ']' },
        { open: '(', close: ')' },
        { open: '"', close: '"' },
        { open: "'", close: "'" }
    ]
};

/**
 * KQL Tokens Provider
 * Defines syntax highlighting rules for Monaco
 */
export const KQL_TOKENS_PROVIDER = {
    defaultToken: '',
    tokenPostfix: '.kusto',
    ignoreCase: true,
    
    // KQL keywords
    keywords: [
        'and', 'or', 'not', 'between', 'in', 'has', 'contains', 'startswith', 'endswith',
        'matches', 'regex', 'like', 'true', 'false', 'null', 'let', 'as', 'by', 'on',
        'kind', 'with', 'join', 'union', 'range', 'sample', 'distinct', 'top', 'limit'
    ],
    
    // KQL operators
    operators: [
        'where', 'extend', 'project', 'summarize', 'count', 'take', 'sort', 'order',
        'render', 'print', 'evaluate', 'invoke', 'serialize', 'parse', 'make-series',
        'mv-expand', 'mv-apply', 'partition', 'scan', 'search', 'find', 'getschema',
        'datatable', 'externaldata', 'materialize'
    ],
    
    // Aggregation functions
    aggregations: [
        'sum', 'avg', 'min', 'max', 'count', 'dcount', 'countif', 'sumif', 'avgif',
        'minif', 'maxif', 'dcountif', 'percentile', 'percentiles', 'stdev', 'variance',
        'make_set', 'make_list', 'make_bag', 'any', 'anyif', 'arg_max', 'arg_min'
    ],
    
    // Scalar functions
    functions: [
        'ago', 'now', 'datetime', 'timespan', 'bin', 'floor', 'ceiling', 'round',
        'abs', 'exp', 'log', 'log10', 'sqrt', 'pow', 'substring', 'strlen', 'strcat',
        'split', 'replace', 'trim', 'tolower', 'toupper', 'extract', 'parse_json',
        'todynamic', 'tostring', 'toint', 'tolong', 'todouble', 'tobool', 'todatetime',
        'format_datetime', 'format_timespan', 'dayofweek', 'dayofmonth', 'dayofyear',
        'hourofday', 'monthofyear', 'getyear', 'getmonth', 'startofday', 'startofweek',
        'startofmonth', 'startofyear', 'endofday', 'endofweek', 'endofmonth', 'endofyear',
        'iif', 'iff', 'case', 'isempty', 'isnotempty', 'isnull', 'isnotnull'
    ],
    
    // Data types
    builtinTypes: [
        'bool', 'boolean', 'datetime', 'date', 'dynamic', 'guid', 'int', 'long',
        'real', 'double', 'string', 'timespan', 'time', 'decimal'
    ],
    
    // Management commands
    commandKeywords: [
        '.create', '.create-merge', '.alter', '.alter-merge', '.drop', '.delete',
        '.show', '.clear', '.set', '.append', '.set-or-append', '.set-or-replace',
        '.ingest', '.purge', '.move', '.rename', '.undo'
    ],
    
    brackets: [
        { open: '[', close: ']', token: 'delimiter.square' },
        { open: '(', close: ')', token: 'delimiter.parenthesis' },
        { open: '{', close: '}', token: 'delimiter.curly' }
    ],
    
    tokenizer: {
        root: [
            // Management commands (start with dot)
            [/\.[a-z_][\w-]*/, {
                cases: {
                    '@commandKeywords': 'keyword.command',
                    '@default': 'identifier'
                }
            }],
            
            // Identifiers and keywords
            [/[a-z_][\w]*/, {
                cases: {
                    '@keywords': 'keyword',
                    '@operators': 'keyword.operator',
                    '@aggregations': 'keyword.function.agg',
                    '@functions': 'keyword.function',
                    '@builtinTypes': 'keyword.type',
                    '@default': 'identifier'
                }
            }],
            
            // Whitespace
            { include: '@whitespace' },
            
            // Numbers
            [/\d*\.\d+([eE][\-+]?\d+)?/, 'number.float'],
            [/0[xX][0-9a-fA-F]+/, 'number.hex'],
            [/\d+/, 'number'],
            
            // Delimiters
            [/[;,.]/, 'delimiter'],
            [/[()]/, '@brackets'],
            [/[[\]]/, '@brackets'],
            [/[{}]/, '@brackets'],
            
            // Operators
            [/[<>=!]+/, 'operator'],
            [/[+\-*/%|&^~]/, 'operator'],
            
            // Strings
            [/"([^"\\]|\\.)*$/, 'string.invalid'],
            [/'([^'\\]|\\.)*$/, 'string.invalid'],
            [/"/, 'string', '@string_double'],
            [/'/, 'string', '@string_single'],
            
            // Pipe operator (important in KQL)
            [/\|/, 'operator.pipe']
        ],
        
        whitespace: [
            [/[ \t\r\n]+/, ''],
            [/\/\/.*$/, 'comment'],
            [/\/\*/, 'comment', '@comment']
        ],
        
        comment: [
            [/[^\/*]+/, 'comment'],
            [/\*\//, 'comment', '@pop'],
            [/[\/*]/, 'comment']
        ],
        
        string_double: [
            [/[^\\"]+/, 'string'],
            [/\\./, 'string.escape'],
            [/"/, 'string', '@pop']
        ],
        
        string_single: [
            [/[^\\']+/, 'string'],
            [/\\./, 'string.escape'],
            [/'/, 'string', '@pop']
        ]
    }
};

/**
 * Set KQL language configuration
 */
export function setKQLLanguageConfiguration() {
    monaco.languages.setLanguageConfiguration(KQL_LANGUAGE_ID, KQL_LANGUAGE_CONFIG);
}

/**
 * Set KQL tokens provider
 */
export function setKQLTokensProvider() {
    monaco.languages.setMonarchTokensProvider(KQL_LANGUAGE_ID, KQL_TOKENS_PROVIDER);
}
