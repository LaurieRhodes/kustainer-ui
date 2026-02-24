#!/usr/bin/env python3
"""Compact all tables in a kustainer database by consolidating extents."""

import json, sys, time, urllib.request

ENDPOINT = "http://localhost:9080"
DB = "AzureInventory"
TIMEOUT = 300  # 5 min per table
MIN_EXTENTS = 2  # Only compact tables with more than this many extents

def kusto_query(csl):
    data = json.dumps({"db": DB, "csl": csl}).encode()
    req = urllib.request.Request(f"{ENDPOINT}/v1/rest/query",
        data=data, headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=TIMEOUT) as resp:
        return json.loads(resp.read())

def kusto_mgmt(csl):
    data = json.dumps({"db": DB, "csl": csl}).encode()
    req = urllib.request.Request(f"{ENDPOINT}/v1/rest/mgmt",
        data=data, headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=TIMEOUT) as resp:
        return json.loads(resp.read())

def get_table_extents():
    """Get extent stats per table."""
    d = kusto_query(
        ".show database AzureInventory extents "
        "| summarize Extents=count(), Rows=sum(RowCount), "
        "Size=sum(CompressedSize) by TableName "
        "| order by Extents desc")
    tables = []
    for r in d['Tables'][0]['Rows']:
        tables.append({
            'name': r[0], 'extents': r[1], 'rows': r[2], 'size': r[3]
        })
    return tables

# Get before stats
print("=" * 70)
print("KUSTAINER EXTENT COMPACTION")
print("=" * 70)
tables = get_table_extents()
total_extents_before = sum(t['extents'] for t in tables)
total_size_before = sum(t['size'] for t in tables)
print(f"\nBefore: {total_extents_before:,} extents, {total_size_before/1024/1024:.1f} MB compressed")
print(f"Tables with >{MIN_EXTENTS} extents: {sum(1 for t in tables if t['extents'] > MIN_EXTENTS)}")
print()

# Compact each table
compacted = 0
errors = 0
for t in tables:
    if t['extents'] <= MIN_EXTENTS:
        continue
    
    name = t['name']
    print(f"  Compacting {name:<45s} {t['extents']:>6,} extents, {t['rows']:>8,} rows ... ", end="", flush=True)
    
    start = time.time()
    try:
        kusto_mgmt(f".set-or-replace {name} <| {name}")
        elapsed = time.time() - start
        
        # Verify
        d = kusto_query(f".show table {name} extents | summarize count(), sum(RowCount)")
        r = d['Tables'][0]['Rows'][0]
        print(f"→ {r[0]} extent(s), {r[1]} rows ({elapsed:.1f}s)")
        compacted += 1
    except Exception as e:
        elapsed = time.time() - start
        print(f"ERROR ({elapsed:.1f}s): {str(e)[:80]}")
        errors += 1

# Get after stats
print()
tables_after = get_table_extents()
total_extents_after = sum(t['extents'] for t in tables_after)
total_size_after = sum(t['size'] for t in tables_after)

print("=" * 70)
print(f"RESULT: {total_extents_before:,} → {total_extents_after:,} extents")
print(f"        {total_size_before/1024/1024:.1f} MB → {total_size_after/1024/1024:.1f} MB compressed")
print(f"        {compacted} tables compacted, {errors} errors")
print("=" * 70)
