/**
 * KQL IntelliSense Provider for Monaco Editor
 * Provides autocomplete suggestions for KQL queries
 */

import { KQL_LANGUAGE_ID } from './kql-language.js';
import { schemaCache } from '../utils/schema-cache.js';

/**
 * KQL Keywords for autocomplete
 */
const KQL_KEYWORDS = [
    'where', 'extend', 'project', 'summarize', 'count', 'take', 'sort', 'order',
    'join', 'union', 'render', 'print', 'let', 'as', 'by', 'on', 'and', 'or',
    'not', 'in', 'has', 'contains', 'startswith', 'endswith', 'between',
    'distinct', 'top', 'limit', 'sample', 'evaluate', 'make-series', 'mv-expand',
    'parse', 'serialize', 'getschema'
];

/**
 * KQL Aggregation Functions
 */
const AGGREGATIONS = [
    { name: 'sum', snippet: 'sum(${1:column})', doc: 'Sum of values' },
    { name: 'count', snippet: 'count()', doc: 'Count of rows' },
    { name: 'countif', snippet: 'countif(${1:condition})', doc: 'Count rows matching condition' },
    { name: 'dcount', snippet: 'dcount(${1:column})', doc: 'Distinct count' },
    { name: 'avg', snippet: 'avg(${1:column})', doc: 'Average of values' },
    { name: 'min', snippet: 'min(${1:column})', doc: 'Minimum value' },
    { name: 'max', snippet: 'max(${1:column})', doc: 'Maximum value' },
    { name: 'percentile', snippet: 'percentile(${1:column}, ${2:percentile})', doc: 'Percentile calculation' },
    { name: 'make_set', snippet: 'make_set(${1:column})', doc: 'Create array of distinct values' },
    { name: 'make_list', snippet: 'make_list(${1:column})', doc: 'Create array of all values' },
    { name: 'any', snippet: 'any(${1:column})', doc: 'Get any value' },
    { name: 'arg_max', snippet: 'arg_max(${1:maxColumn}, ${2:returnColumn})', doc: 'Return column value at max' },
    { name: 'arg_min', snippet: 'arg_min(${1:minColumn}, ${2:returnColumn})', doc: 'Return column value at min' }
];

/**
 * KQL Scalar Functions
 */
const FUNCTIONS = [
    { name: 'ago', snippet: 'ago(${1:1d})', doc: 'Time before now' },
    { name: 'now', snippet: 'now()', doc: 'Current datetime' },
    { name: 'bin', snippet: 'bin(${1:column}, ${2:1h})', doc: 'Round down to timespan' },
    { name: 'datetime', snippet: 'datetime(${1:value})', doc: 'Convert to datetime' },
    { name: 'strcat', snippet: 'strcat(${1:str1}, ${2:str2})', doc: 'Concatenate strings' },
    { name: 'split', snippet: 'split(${1:string}, ${2:delimiter})', doc: 'Split string' },
    { name: 'extract', snippet: 'extract("${1:regex}", ${2:group}, ${3:text})', doc: 'Extract using regex' },
    { name: 'parse_json', snippet: 'parse_json(${1:string})', doc: 'Parse JSON string' },
    { name: 'todynamic', snippet: 'todynamic(${1:value})', doc: 'Convert to dynamic' },
    { name: 'tostring', snippet: 'tostring(${1:value})', doc: 'Convert to string' },
    { name: 'toint', snippet: 'toint(${1:value})', doc: 'Convert to int' },
    { name: 'todouble', snippet: 'todouble(${1:value})', doc: 'Convert to double' },
    { name: 'tobool', snippet: 'tobool(${1:value})', doc: 'Convert to bool' },
    { name: 'iif', snippet: 'iif(${1:condition}, ${2:trueValue}, ${3:falseValue})', doc: 'Conditional expression' },
    { name: 'case', snippet: 'case(${1:condition}, ${2:value}, ${3:default})', doc: 'Multi-condition expression' },
    { name: 'isnotnull', snippet: 'isnotnull(${1:value})', doc: 'Check if not null' },
    { name: 'isnull', snippet: 'isnull(${1:value})', doc: 'Check if null' }
];

/**
 * KQL Management Commands
 */
const COMMANDS = [
    { name: '.create table', snippet: '.create table ${1:TableName} (${2:col1:string})' },
    { name: '.create-merge table', snippet: '.create-merge table ${1:TableName} (${2:col1:string})' },
    { name: '.drop table', snippet: '.drop table ${1:TableName}' },
    { name: '.show tables', snippet: '.show tables' },
    { name: '.show table', snippet: '.show table ${1:TableName}' },
    { name: '.show database', snippet: '.show database ${1:DatabaseName} schema' }
];

/**
 * Get current database from UI
 */
function getCurrentDatabase() {
    const dbSelect = document.getElementById('databaseSelect');
    return dbSelect ? dbSelect.value : '';
}

/**
 * Register KQL IntelliSense provider
 */
export function registerKQLIntelliSense() {
    monaco.languages.registerCompletionItemProvider(KQL_LANGUAGE_ID, {
        triggerCharacters: ['.', '|', ' '],
        
        provideCompletionItems: function(model, position) {
            const textUntilPosition = model.getValueInRange({
                startLineNumber: 1,
                startColumn: 1,
                endLineNumber: position.lineNumber,
                endColumn: position.column
            });
            
            const word = model.getWordUntilPosition(position);
            const range = {
                startLineNumber: position.lineNumber,
                endLineNumber: position.lineNumber,
                startColumn: word.startColumn,
                endColumn: word.endColumn
            };
            
            const suggestions = [];
            const currentDb = getCurrentDatabase();
            
            // Add keyword suggestions
            KQL_KEYWORDS.forEach(keyword => {
                suggestions.push({
                    label: keyword,
                    kind: monaco.languages.CompletionItemKind.Keyword,
                    insertText: keyword,
                    range: range,
                    documentation: `KQL keyword: ${keyword}`
                });
            });
            
            // Add aggregation function suggestions
            AGGREGATIONS.forEach(agg => {
                suggestions.push({
                    label: agg.name,
                    kind: monaco.languages.CompletionItemKind.Function,
                    insertText: agg.snippet,
                    insertTextRules: monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet,
                    range: range,
                    documentation: agg.doc
                });
            });
            
            // Add scalar function suggestions
            FUNCTIONS.forEach(func => {
                suggestions.push({
                    label: func.name,
                    kind: monaco.languages.CompletionItemKind.Function,
                    insertText: func.snippet,
                    insertTextRules: monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet,
                    range: range,
                    documentation: func.doc
                });
            });
            
            // Add table suggestions from current database
            if (currentDb) {
                const tables = schemaCache.getTables(currentDb);
                tables.forEach(tableName => {
                    suggestions.push({
                        label: tableName,
                        kind: monaco.languages.CompletionItemKind.Class,
                        insertText: tableName,
                        range: range,
                        documentation: `Table: ${tableName}`,
                        sortText: '0' + tableName // Prioritize tables
                    });
                });
            }
            
            // Add column suggestions based on tables mentioned in query
            if (currentDb) {
                const tablesInQuery = [];
                const tables = schemaCache.getTables(currentDb);
                
                tables.forEach(tableName => {
                    if (textUntilPosition.includes(tableName)) {
                        tablesInQuery.push(tableName);
                    }
                });
                
                // Add columns from those tables
                tablesInQuery.forEach(tableName => {
                    const columns = schemaCache.getColumns(currentDb, tableName);
                    columns.forEach(column => {
                        suggestions.push({
                            label: column.name,
                            kind: monaco.languages.CompletionItemKind.Field,
                            insertText: column.name,
                            range: range,
                            documentation: `Column: ${column.name} (${column.type})`,
                            detail: column.type,
                            sortText: '1' + column.name
                        });
                    });
                });
            }
            
            // Add management command suggestions
            COMMANDS.forEach(cmd => {
                suggestions.push({
                    label: cmd.name,
                    kind: monaco.languages.CompletionItemKind.Snippet,
                    insertText: cmd.snippet,
                    insertTextRules: monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet,
                    range: range,
                    documentation: `Management command: ${cmd.name}`
                });
            });
            
            return { suggestions: suggestions };
        }
    });
}
