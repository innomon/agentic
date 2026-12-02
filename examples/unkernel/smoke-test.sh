#!/usr/bin/env bash
set -euo pipefail

# End-to-end smoke test for Pure-Go ADK persistent filesystem sandbox
# Validates:
#   1. Multi-tool execution loop within a single session (session-alpha)
#   2. Cross-session persistence across separate process invocations (session-alpha)
#   3. Session isolation between distinct sessions (session-beta)

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

cd "${REPO_ROOT}"

echo "=== Unkernel Persistent Filesystem Smoke Test ==="

if [[ -z "${GOOGLE_API_KEY:-}" ]]; then
  echo "Error: GOOGLE_API_KEY environment variable is required to run the smoke test." >&2
  exit 1
fi

echo "Building agentic binary..."
go build -o agentic .

CONFIG="examples/unkernel/config.yaml"
WS_ALPHA="data/workspaces/session-alpha"
WS_BETA="data/workspaces/session-beta"

echo "Cleaning up prior test artifacts in ${WS_ALPHA} and ${WS_BETA}..."
rm -rf "${WS_ALPHA}" "${WS_BETA}"

# Scenario 1: Multi-Tool Loop Within One Session
echo ""
echo "--- Scenario 1: Multi-tool loop within session-alpha ---"
./agentic "${CONFIG}" \
  -session session-alpha \
  -verbose \
  -run "Write a shell script named calc.sh that outputs 42, execute calc.sh using run_shell to save the output to result.txt, and read result.txt to verify."

if [[ ! -f "${WS_ALPHA}/calc.sh" ]]; then
  echo "FAILED: calc.sh not found in ${WS_ALPHA}" >&2
  exit 1
fi

if [[ ! -f "${WS_ALPHA}/result.txt" ]]; then
  echo "FAILED: result.txt not found in ${WS_ALPHA}" >&2
  exit 1
fi

RESULT_VAL=$(tr -d '[:space:]' < "${WS_ALPHA}/result.txt")
if [[ "${RESULT_VAL}" != "42" ]]; then
  echo "FAILED: result.txt does not contain '42', got '${RESULT_VAL}'" >&2
  exit 1
fi
echo "Scenario 1 PASSED: Files created and verified in session-alpha workspace."

# Scenario 2: Cross-Session Persistence
echo ""
echo "--- Scenario 2: Cross-session persistence in session-alpha ---"
./agentic "${CONFIG}" \
  -session session-alpha \
  -verbose \
  -run "Read result.txt from the workspace, add 1 to the number to get 43, write 43 to result-v2.txt, and verify."

if [[ ! -f "${WS_ALPHA}/result-v2.txt" ]]; then
  echo "FAILED: result-v2.txt not found in ${WS_ALPHA}" >&2
  exit 1
fi

RESULT_V2_VAL=$(tr -d '[:space:]' < "${WS_ALPHA}/result-v2.txt")
if [[ "${RESULT_V2_VAL}" != "43" ]]; then
  echo "FAILED: result-v2.txt does not contain '43', got '${RESULT_V2_VAL}'" >&2
  exit 1
fi
echo "Scenario 2 PASSED: Resumed session-alpha preserved prior workspace and wrote result-v2.txt."

# Scenario 3: Session Isolation
echo ""
echo "--- Scenario 3: Session isolation in session-beta ---"
./agentic "${CONFIG}" \
  -session session-beta \
  -verbose \
  -run "List the files in your workspace and report whether result.txt exists."

if [[ -f "${WS_BETA}/result.txt" ]]; then
  echo "FAILED: result.txt unexpectedly leaked into ${WS_BETA}" >&2
  exit 1
fi
echo "Scenario 3 PASSED: session-beta workspace is isolated from session-alpha."

echo ""
echo "=== All Unkernel Smoke Test Scenarios PASSED successfully! ==="
