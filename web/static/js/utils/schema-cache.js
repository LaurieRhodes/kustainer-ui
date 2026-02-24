/**
 * Schema Cache for KQL IntelliSense
 * Manages database, table, and column metadata
 */

export class SchemaCache {
    constructor() {
        this.databases = [];
        this.tables = {};
        this.columns = {};
    }

    /**
     * Refresh schema from API
     */
    async refresh() {
        try {
            // Fetch databases
            const dbResponse = await fetch('/api/databases');
            const databases = await dbResponse.json();
            this.databases = databases.map(db => db.Name);
            
            // Fetch tables and columns for each database
            for (const db of databases) {
                const tablesResponse = await fetch(`/api/databases/${db.Name}/tables`);
                const tables = await tablesResponse.json();
                this.tables[db.Name] = tables.map(t => t.Name);
                
                // Fetch columns for each table
                for (const table of tables) {
                    const columnsResponse = await fetch(`/api/databases/${db.Name}/tables/${table.Name}/schema`);
                    const columns = await columnsResponse.json();
                    const tableKey = `${db.Name}.${table.Name}`;
                    this.columns[tableKey] = columns.map(c => ({
                        name: c.ColumnName,
                        type: c.DataType
                    }));
                }
            }
            
            debug.log('Schema cache loaded:', this);
        } catch (error) {
            console.error('Error loading schema:', error);
        }
    }

    /**
     * Get tables for a database
     */
    getTables(databaseName) {
        return this.tables[databaseName] || [];
    }

    /**
     * Get columns for a table
     */
    getColumns(databaseName, tableName) {
        const tableKey = `${databaseName}.${tableName}`;
        return this.columns[tableKey] || [];
    }

    /**
     * Get all databases
     */
    getDatabases() {
        return this.databases;
    }
}

// Global schema cache instance
export const schemaCache = new SchemaCache();
