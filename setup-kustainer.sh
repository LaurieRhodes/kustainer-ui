#!/bin/bash

# Kustainer Shared Data Setup Script
# Automates the setup of shared directory structure and container reconfiguration
# Supports both Docker and Podman

set -e  # Exit on error

# Auto-detect container runtime
if command -v docker &>/dev/null; then
    RUNTIME="docker"
elif command -v podman &>/dev/null; then
    RUNTIME="podman"
else
    echo "Error: Neither docker nor podman found. Please install one of them."
    exit 1
fi

SHARED_DIR="$HOME/.kustainer"
CONTAINER_NAME="kustainer"
CONTAINER_IMAGE="mcr.microsoft.com/azuredataexplorer/kustainer-linux:latest"
CONTAINER_PORT="9080:8080"

echo "========================================="
echo "Kustainer Shared Data Setup"
echo "========================================="
echo "Container runtime: $RUNTIME"
echo ""

# Step 1: Create directory structure
echo "Step 1: Creating directory structure..."
echo "Location: $SHARED_DIR"

mkdir -p "$SHARED_DIR/data"
mkdir -p "$SHARED_DIR/external"
mkdir -p "$SHARED_DIR/config"

echo "✓ Directories created"
echo ""

# Step 2: Set permissions
echo "Step 2: Setting permissions..."
chmod -R 755 "$SHARED_DIR"
echo "✓ Permissions set to 755"
echo ""

# Step 3: Create README
echo "Step 3: Creating README..."
cat > "$SHARED_DIR/config/README.txt" << 'EOF'
Kustainer Shared Data Directory
================================

This directory is shared between Kustainer container and Kustainer UI.

Structure:
- data/      : Kustainer's persistent database storage (Kustainer R/W)
- external/  : External data sources synced by UI (UI R/W, Kustainer R)
- config/    : Shared configuration files

DO NOT manually modify files in data/ while Kustainer is running.
DO NOT delete external/ subdirectories while sync is active.
EOF

echo "✓ README created"
echo ""

# Step 4: Check if Kustainer is running
echo "Step 4: Checking for existing Kustainer container..."
if $RUNTIME ps -a | grep -q "$CONTAINER_NAME"; then
    echo "Found existing container: $CONTAINER_NAME"
    
    read -p "Do you want to stop and remove the existing container? (y/N): " -n 1 -r
    echo
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        echo "Stopping container..."
        $RUNTIME stop "$CONTAINER_NAME" 2>/dev/null || true
        
        echo "Removing container..."
        $RUNTIME rm "$CONTAINER_NAME" 2>/dev/null || true
        
        echo "✓ Old container removed"
    else
        echo "Aborted. Please manually stop/remove the container first."
        exit 1
    fi
else
    echo "No existing container found"
fi
echo ""

# Step 5: EULA acceptance
echo "Step 5: Microsoft License Agreement..."
echo ""
echo "The Kusto Emulator is provided by Microsoft under its own license terms."
echo "You must read and accept these terms before proceeding."
echo ""
echo "  License: https://aka.ms/KustoEmulatorEula"
echo ""
read -p "Have you read and do you accept Microsoft's license terms? (y/N): " -n 1 -r
echo
if [[ ! $REPLY =~ ^[Yy]$ ]]; then
    echo "You must accept Microsoft's license terms to use the Kusto Emulator."
    echo "Review them at: https://aka.ms/KustoEmulatorEula"
    exit 1
fi
echo "✓ License terms accepted"
echo ""

# Step 6: Pull latest image
echo "Step 6: Checking for Kustainer image..."
if $RUNTIME images | grep -q "kustainer-linux"; then
    echo "✓ Image already exists"
else
    echo "Pulling Kustainer image..."
    $RUNTIME pull "$CONTAINER_IMAGE"
    echo "✓ Image pulled"
fi
echo ""

# Step 7: Start new container with mounts
echo "Step 7: Starting Kustainer with volume mounts..."

# Podman on SELinux systems needs :Z suffix for volume mounts
MOUNT_SUFFIX=""
if [ "$RUNTIME" = "podman" ]; then
    MOUNT_SUFFIX=":Z"
fi

$RUNTIME run -d \
  --name "$CONTAINER_NAME" \
  -p "$CONTAINER_PORT" \
  -e ACCEPT_EULA=Y \
  -v "$SHARED_DIR/data:/kusto/tmp/Kusto.Personal${MOUNT_SUFFIX}" \
  -v "$SHARED_DIR/external:/data/external:ro${MOUNT_SUFFIX}" \
  --restart unless-stopped \
  "$CONTAINER_IMAGE"

echo "✓ Container started"
echo ""

# Step 8: Wait for container to be ready
echo "Step 8: Waiting for Kustainer to be ready..."
sleep 3

if $RUNTIME ps | grep -q "$CONTAINER_NAME"; then
    echo "✓ Container is running"
else
    echo "✗ Container failed to start"
    echo "Check logs with: $RUNTIME logs $CONTAINER_NAME"
    exit 1
fi
echo ""

# Step 9: Verify mounts
echo "Step 9: Verifying mounts..."
echo "Container mounts:"
$RUNTIME inspect "$CONTAINER_NAME" --format '{{range .Mounts}}{{.Source}} -> {{.Destination}} ({{.Mode}}){{"\n"}}{{end}}'
echo ""

# Step 10: Test file access
echo "Step 10: Testing file access..."

TEST_FILE="$SHARED_DIR/external/test-setup.txt"
echo "Setup test file - $(date)" > "$TEST_FILE"

if $RUNTIME exec "$CONTAINER_NAME" ls /data/external/test-setup.txt > /dev/null 2>&1; then
    echo "✓ Container can access external files"
    rm "$TEST_FILE"
else
    echo "✗ Container cannot access external files"
    echo "Check SELinux settings or mount permissions"
    rm -f "$TEST_FILE"
fi
echo ""

# Step 11: Test Kustainer API
echo "Step 11: Testing Kustainer API..."
sleep 2

if curl -s http://localhost:9080/v1/rest/mgmt \
    -H "Content-Type: application/json" \
    -d '{"csl": ".show databases"}' | grep -q "Tables"; then
    echo "✓ Kustainer API is responding"
else
    echo "✗ Kustainer API not responding yet"
    echo "Wait a few more seconds and test with:"
    echo "  curl -X POST http://localhost:9080/v1/rest/mgmt -H 'Content-Type: application/json' -d '{\"csl\": \".show databases\"}'"
fi
echo ""

# Summary
echo "========================================="
echo "Setup Complete!"
echo "========================================="
echo ""
echo "Runtime:          $RUNTIME"
echo "Shared directory: $SHARED_DIR"
echo "Container name:   $CONTAINER_NAME"
echo "Container port:   $CONTAINER_PORT"
echo ""
echo "Directory structure:"
echo "  $SHARED_DIR/data/      - Kustainer database files"
echo "  $SHARED_DIR/external/  - External data for queries"
echo "  $SHARED_DIR/config/    - Configuration files"
echo ""
echo "Container mounts:"
echo "  $SHARED_DIR/data      -> /kusto/tmp/Kusto.Personal (read/write)"
echo "  $SHARED_DIR/external  -> /data/external (read-only)"
echo ""
echo "Next steps:"
echo "  1. Update Kustainer UI config.json:"
echo "     \"shared_data_path\": \"$SHARED_DIR\""
echo "  2. Start Kustainer UI: make run"
echo "  3. Open http://localhost:3000/query"
echo ""
echo "Useful commands:"
echo "  View logs:    $RUNTIME logs $CONTAINER_NAME"
echo "  Stop:         $RUNTIME stop $CONTAINER_NAME"
echo "  Restart:      $RUNTIME restart $CONTAINER_NAME"
echo "  Shell access: $RUNTIME exec -it $CONTAINER_NAME /bin/sh"
echo ""
