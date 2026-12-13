// Package leaktest connects as app_rw against real Postgres so it sees exactly what the
// API sees. Every new route (and, from M4, every MCP tool) needs a case in api_test.go;
// TestLeakCoverage fails the build otherwise.
package leaktest
