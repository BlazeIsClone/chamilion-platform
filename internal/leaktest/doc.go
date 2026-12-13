// Package leaktest holds the cross-tenant leak suite and identity integration tests.
// They run against real Postgres (testcontainers, or APP_TEST_DATABASE_URL) and connect
// as app_rw, exactly like the API.
//
// Layers:
//   - schema guard: every table app_rw can touch has FORCE RLS + policies; role attributes;
//     SECURITY DEFINER functions are allowlisted, owned by app_definer, search_path pinned
//   - DB probe: with tenant A set, no row of tenant B is visible or mutable
//   - API registry: every REST route is attacked as a user of A targeting B
//   - coverage: a route without a leak case or explicit exemption fails the build
//
// From M1 on, every new route must add a Case in api_test.go; from M4, every MCP tool too.
package leaktest
