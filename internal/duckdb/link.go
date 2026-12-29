//go:build duckdb_use_static_lib && (linux || darwin)

// Package duckdb links the parts of DuckDB that GoCounter needs, and leaves out
// the others, such as Parquet, JSON, HTTP and loading extensions. Without the tag
// duckdb_use_static_lib, DuckDB's own package links everything.
//
// The linker looks for the libraries where CGO_LDFLAGS says; see the Dockerfile.
// After a new version of DuckDB, compare the names with those in prebuilt.go of
// go.duckdb.org/libduckdb.
package duckdb

/*
#cgo LDFLAGS: -lcore_functions_extension -licu_extension -lduckdb_static
#cgo linux LDFLAGS: -Wl,-Bstatic -lstdc++ -Wl,-Bdynamic -lm -ldl -static-libgcc
#cgo darwin LDFLAGS: -lc++
*/
import "C"
