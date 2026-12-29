//go:build duckdb_use_static_lib && (linux || darwin)

#include <stdint.h>

// From duckdb_static_extension.h, which is only in the packages of each platform.
struct duckdb_extension_descriptor;
typedef int32_t (*describe)(struct duckdb_extension_descriptor *);
int32_t duckdb_register_static_extension(describe);

int32_t duckdb_extension_core_functions_describe(struct duckdb_extension_descriptor *);
int32_t duckdb_extension_icu_describe(struct duckdb_extension_descriptor *);

// DuckDB's Go package calls this before it opens a database. An extension that
// cannot register makes opening fail.
int32_t duckdb_register_static_extensions(void) {
	int32_t failed = 0;
	failed |= duckdb_register_static_extension(duckdb_extension_core_functions_describe) != 0;
	failed |= duckdb_register_static_extension(duckdb_extension_icu_describe) != 0; // For time zones.
	return failed;
}
