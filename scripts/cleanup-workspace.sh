#!/usr/bin/env bash
# cleanup-workspace.sh — Remove regenerable caches and build artifacts
#
# Usage:
#   ./scripts/cleanup-workspace.sh              # dry-run: show what would be deleted
#   ./scripts/cleanup-workspace.sh --execute    # actually delete
#   ./scripts/cleanup-workspace.sh --level 1    # light cleanup (caches only)
#   ./scripts/cleanup-workspace.sh --level 2    # medium (caches + artifacts + bins)
#   ./scripts/cleanup-workspace.sh --level 3    # full (+ dev logs + dev postgres data)
#   ./scripts/cleanup-workspace.sh --execute --level 2
#
# Everything deleted by this script is regenerable:
#   Level 1: Go build caches, atlas-build intermediates, misc caches
#   Level 2: Level 1 + verification artifacts, compiled binaries, node_modules
#   Level 3: Level 2 + VictoriaLogs dev data, PostgreSQL dev data
#
# After cleanup, restore with:
#   npm --prefix frontend install   # node_modules
#   make build                      # bin/ and Go caches
#   (dev services recreate logs-dev and postgres on start)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# Defaults
DRY_RUN=true
LEVEL=2

# Parse arguments
while [[ $# -gt 0 ]]; do
    case "$1" in
        --execute|-x)
            DRY_RUN=false
            shift
            ;;
        --level|-l)
            LEVEL="$2"
            shift 2
            ;;
        --help|-h)
            head -18 "$0" | tail -16
            exit 0
            ;;
        *)
            echo "Unknown option: $1"
            exit 1
            ;;
    esac
done

# ── Helpers ──────────────────────────────────────────────────────────────────

human_size() {
    local path="$1"
    if [[ -e "$path" ]]; then
        du -sh "$path" 2>/dev/null | cut -f1
    else
        echo "0"
    fi
}

remove_target() {
    local path="$1"
    local description="$2"
    local size

    if [[ ! -e "$path" ]]; then
        return
    fi

    size="$(human_size "$path")"

    if $DRY_RUN; then
        printf "  [DRY-RUN] %-12s  %s  (%s)\n" "$size" "$path" "$description"
    else
        printf "  [DELETE]  %-12s  %s  (%s)\n" "$size" "$path" "$description"
        rm -rf "$path"
    fi
}

# ── Size report before cleanup ───────────────────────────────────────────────

echo "=============================================="
echo " NOC Workspace Cleanup — Level $LEVEL"
if $DRY_RUN; then
    echo " Mode: DRY-RUN (pass --execute to delete)"
else
    echo " Mode: EXECUTE (deleting files!)"
fi
echo "=============================================="
echo ""

BEFORE_SIZE="$(human_size "$REPO_ROOT")"
echo "Workspace size before: $BEFORE_SIZE"
echo ""

# ── Level 1: Caches (always safe, rebuild automatically) ─────────────────────

echo "── Level 1: Build caches ──"

# Go build caches (two locations — both regenerate on next build)
remove_target "$REPO_ROOT/.local/atlas-build/go-cache" \
    "Go build cache (atlas-build)"

remove_target "$REPO_ROOT/.cache/go-build" \
    "Go compiler cache"

# Atlas-build intermediate directories (sentinel-*, etc.)
# Keep the go-cache parent dir structure, remove numbered build dirs
if [[ -d "$REPO_ROOT/.local/atlas-build" ]]; then
    for dir in "$REPO_ROOT/.local/atlas-build"/*/; do
        dirname="$(basename "$dir")"
        if [[ "$dirname" != "go-cache" ]]; then
            remove_target "$dir" "Atlas intermediate build"
        fi
    done
fi

# Dashboard and other misc caches
remove_target "$REPO_ROOT/.cache/dashboard-go" \
    "Dashboard Go build cache"
remove_target "$REPO_ROOT/.cache/dashboard-acceptance" \
    "Dashboard acceptance cache"
remove_target "$REPO_ROOT/.cache/dashboard-tmp" \
    "Dashboard temp cache"

# Sentinel caches (all the sentinel-* dirs in .cache)
if [[ -d "$REPO_ROOT/.cache" ]]; then
    for dir in "$REPO_ROOT/.cache"/sentinel-*/; do
        [[ -d "$dir" ]] && remove_target "$dir" "Sentinel cache"
    done
fi

# Roadmap caches
if [[ -d "$REPO_ROOT/.cache" ]]; then
    for dir in "$REPO_ROOT/.cache"/roadmap-*/; do
        [[ -d "$dir" ]] && remove_target "$dir" "Roadmap cache"
    done
fi

# WAL caches
if [[ -d "$REPO_ROOT/.cache" ]]; then
    for dir in "$REPO_ROOT/.cache"/wal-*/; do
        [[ -d "$dir" ]] && remove_target "$dir" "WAL cache"
    done
fi

# Downloads cache
remove_target "$REPO_ROOT/.cache/downloads" \
    "Downloads cache"

# Dev compile temp
remove_target "$REPO_ROOT/.cache/dev-compile-tmp" \
    "Dev compile temp"

echo ""

# ── Level 2: Artifacts + binaries ────────────────────────────────────────────

if [[ $LEVEL -ge 2 ]]; then
    echo "── Level 2: Artifacts & binaries ──"

    # Verification artifacts (14k+ test output files)
    remove_target "$REPO_ROOT/artifacts/verification" \
        "Verification test outputs (14k+ files)"

    # Dashboard audit artifacts
    remove_target "$REPO_ROOT/artifacts/dashboard-audit" \
        "Dashboard audit artifacts"

    # Compiled Go binaries (rebuild with 'make build')
    remove_target "$REPO_ROOT/bin" \
        "Compiled Go binaries"

    # Node modules (restore with 'npm --prefix frontend install')
    remove_target "$REPO_ROOT/frontend/node_modules" \
        "NPM dependencies"

    # Frontend dist (restore with 'npm --prefix frontend run build')
    remove_target "$REPO_ROOT/frontend/dist" \
        "Frontend build output"

    echo ""
fi

# ── Level 3: Dev service data ────────────────────────────────────────────────

if [[ $LEVEL -ge 3 ]]; then
    echo "── Level 3: Dev service data ──"
    echo "  ⚠  These contain dev database/log state. Services recreate on start."
    echo ""

    # VictoriaLogs dev data
    remove_target "$REPO_ROOT/.local/logs-dev" \
        "VictoriaLogs dev data"

    # PostgreSQL dev data
    remove_target "$REPO_ROOT/.local/postgres" \
        "PostgreSQL dev database"

    # Sentinel dev data
    remove_target "$REPO_ROOT/.local/sentinel-dev" \
        "Sentinel dev data"

    echo ""
fi

# ── Summary ──────────────────────────────────────────────────────────────────

if ! $DRY_RUN; then
    AFTER_SIZE="$(human_size "$REPO_ROOT")"
    echo "=============================================="
    echo " Workspace size before: $BEFORE_SIZE"
    echo " Workspace size after:  $AFTER_SIZE"
    echo "=============================================="
    echo ""
    echo "To restore:"
    echo "  npm --prefix frontend install    # node_modules"
    echo "  make build                       # bin/ and Go caches"
    echo "  (start dev services to recreate logs/postgres data)"
else
    echo "=============================================="
    echo " No files deleted (dry-run mode)."
    echo " Re-run with --execute to delete."
    echo " Current workspace size: $BEFORE_SIZE"
    echo "=============================================="
fi
