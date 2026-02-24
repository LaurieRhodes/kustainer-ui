/**
 * TabManager.js
 * 
 * Manages query tabs:
 * - Create/close tabs
 * - Switch between tabs
 * - Save/restore tab state
 * - Persist tabs to localStorage
 */

import { EditorManager } from './EditorManager.js';

export const TabManager = (() => {
    // ========================================================================
    // PRIVATE STATE
    // ========================================================================
    
    let tabs = [];
    let activeTabId = null;
    let nextTabId = 1;
    
    const STORAGE_KEY = 'kustainer_query_tabs';
    
    // ========================================================================
    // TAB STORAGE
    // ========================================================================
    
    /**
     * Load tabs from localStorage
     */
    function loadTabsFromStorage() {
        try {
            const stored = localStorage.getItem(STORAGE_KEY);
            if (stored) {
                const data = JSON.parse(stored);
                tabs = data.tabs || [];
                activeTabId = data.activeTabId || null;
                nextTabId = data.nextTabId || 1;
                
                debug.log(`Loaded ${tabs.length} tabs from storage`);
                return tabs.length > 0;
            }
        } catch (e) {
            console.error('Failed to load tabs from storage:', e);
        }
        return false;
    }
    
    /**
     * Save tabs to localStorage
     */
    function saveTabsToStorage() {
        try {
            const data = {
                tabs: tabs,
                activeTabId: activeTabId,
                nextTabId: nextTabId
            };
            localStorage.setItem(STORAGE_KEY, JSON.stringify(data));
            debug.log('Tabs saved to storage');
        } catch (e) {
            console.error('Failed to save tabs to storage:', e);
        }
    }
    
    // ========================================================================
    // TAB CREATION
    // ========================================================================
    
    /**
     * Create a new tab
     */
    function createTab(title = null, query = '') {
        const tabId = nextTabId++;
        const tabTitle = title || `Query ${tabId}`;
        
        const tab = {
            id: tabId,
            title: tabTitle,
            query: query,
            database: '',
            createdAt: new Date().toISOString()
        };
        
        tabs.push(tab);
        saveTabsToStorage();
        renderTabs();
        
        debug.log('Created tab:', tab);
        
        return tab;
    }
    
    /**
     * Close a tab
     */
    function closeTab(tabId) {
        const index = tabs.findIndex(t => t.id === tabId);
        if (index === -1) return;
        
        const wasActive = activeTabId === tabId;
        
        tabs.splice(index, 1);
        
        // If we closed the active tab, switch to another
        if (wasActive && tabs.length > 0) {
            const newActiveIndex = Math.max(0, index - 1);
            switchTab(tabs[newActiveIndex].id);
        } else if (tabs.length === 0) {
            // If no tabs left, create a default one
            const newTab = createTab();
            switchTab(newTab.id);
        }
        
        saveTabsToStorage();
        renderTabs();
        
        debug.log('Closed tab:', tabId);
    }
    
    // ========================================================================
    // TAB SWITCHING
    // ========================================================================
    
    /**
     * Switch to a different tab
     */
    function switchTab(tabId) {
        // Save current tab's query before switching
        if (activeTabId !== null) {
            const currentTab = tabs.find(t => t.id === activeTabId);
            if (currentTab) {
                currentTab.query = EditorManager.getQuery();
            }
        }
        
        // Switch to new tab
        activeTabId = tabId;
        const newTab = tabs.find(t => t.id === tabId);
        
        if (newTab) {
            // Load the tab's query into editor
            EditorManager.setQuery(newTab.query);
            
            // Update database selection if needed
            if (newTab.database && window.QueryApp) {
                window.QueryApp.setDatabase(newTab.database);
            }
            
            debug.log('Switched to tab:', tabId);
        }
        
        saveTabsToStorage();
        renderTabs();
    }
    
    // ========================================================================
    // TAB RENDERING
    // ========================================================================
    
    /**
     * Render all tabs
     */
    function renderTabs() {
        const container = document.getElementById('tabs-container');
        if (!container) {
            console.error('tabs-container not found');
            return;
        }
        
        container.innerHTML = '';
        
        // Render each tab
        tabs.forEach(tab => {
            const tabElement = createTabElement(tab);
            container.appendChild(tabElement);
        });
        
        // Add "+" button to create new tab
        const addButton = document.createElement('button');
        addButton.className = 'px-3 py-1 text-gray-600 hover:text-gray-900 hover:bg-gray-100 text-sm';
        addButton.innerHTML = '+';
        addButton.title = 'New query tab';
        addButton.onclick = () => {
            const newTab = createTab();
            switchTab(newTab.id);
        };
        container.appendChild(addButton);
    }
    
    /**
     * Create a tab element
     */
    function createTabElement(tab) {
        const isActive = tab.id === activeTabId;
        
        const tabDiv = document.createElement('div');
        tabDiv.className = `flex items-center space-x-2 px-3 py-1 border-r border-gray-300 cursor-pointer ${
            isActive 
                ? 'bg-white border-b-2 border-blue-600 text-blue-600 font-medium' 
                : 'bg-gray-50 text-gray-600 hover:bg-gray-100'
        }`;
        tabDiv.style.minWidth = '100px';
        tabDiv.style.maxWidth = '200px';
        
        // Tab title
        const titleSpan = document.createElement('span');
        titleSpan.className = 'text-sm truncate flex-1';
        titleSpan.textContent = tab.title;
        titleSpan.onclick = () => switchTab(tab.id);
        
        // Close button (only show if more than 1 tab)
        if (tabs.length > 1) {
            const closeButton = document.createElement('button');
            closeButton.className = 'text-gray-400 hover:text-gray-700';
            closeButton.innerHTML = '×';
            closeButton.onclick = (e) => {
                e.stopPropagation();
                closeTab(tab.id);
            };
            
            tabDiv.appendChild(titleSpan);
            tabDiv.appendChild(closeButton);
        } else {
            tabDiv.appendChild(titleSpan);
        }
        
        return tabDiv;
    }
    
    // ========================================================================
    // PUBLIC API
    // ========================================================================
    
    return {
        /**
         * Initialize tab manager
         */
        init() {
            debug.log('TabManager: Initializing');
            
            // Try to load tabs from storage
            const hasStoredTabs = loadTabsFromStorage();
            
            // If no stored tabs, create a default one
            if (!hasStoredTabs || tabs.length === 0) {
                debug.log('No stored tabs, creating default tab');
                const defaultTab = createTab('Query 1', '// Enter your KQL query here\n// Example: MyTable | take 10\n');
                activeTabId = defaultTab.id;
            }
            
            // Render tabs
            renderTabs();
            
            // Load the active tab's query into editor
            const activeTab = tabs.find(t => t.id === activeTabId);
            if (activeTab) {
                EditorManager.setQuery(activeTab.query);
            }
            
            debug.log('TabManager: Initialized with', tabs.length, 'tabs');
        },
        
        /**
         * Create a new tab
         */
        createTab(title, query) {
            return createTab(title, query);
        },
        
        /**
         * Close a tab
         */
        closeTab(tabId) {
            closeTab(tabId);
        },
        
        /**
         * Switch to a tab
         */
        switchTab(tabId) {
            switchTab(tabId);
        },
        
        /**
         * Get current tab
         */
        getCurrentTab() {
            return tabs.find(t => t.id === activeTabId);
        },
        
        /**
         * Get all tabs
         */
        getAllTabs() {
            return [...tabs];
        },
        
        /**
         * Update current tab's query
         */
        updateCurrentTabQuery() {
            if (activeTabId !== null) {
                const currentTab = tabs.find(t => t.id === activeTabId);
                if (currentTab) {
                    currentTab.query = EditorManager.getQuery();
                    saveTabsToStorage();
                }
            }
        },
        
        /**
         * Destroy and cleanup
         */
        destroy() {
            debug.log('TabManager: Destroying');
            
            // Save current state before destroying
            this.updateCurrentTabQuery();
            
            tabs = [];
            activeTabId = null;
            
            const container = document.getElementById('tabs-container');
            if (container) {
                container.innerHTML = '';
            }
            
            debug.log('TabManager: Destroyed');
        }
    };
})();
