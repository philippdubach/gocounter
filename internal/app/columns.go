package app

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"unsafe"

	"github.com/duckdb/duckdb-go/v2"
	"github.com/duckdb/duckdb-go/v2/mapping"
)

// chunk is some rows of an answer, as DuckDB holds them.
type chunk struct {
	data mapping.DataChunk
	rows int
}

// eachChunk runs a query and calls fn with its answer, a few thousand rows at a
// time. Rows.Scan makes several calls for every value, which for millions of
// rows takes far longer than the query. The query takes no arguments, so never
// put text from outside into it.
func eachChunk(ctx context.Context, conn *sql.Conn, query string, fn func(chunk)) error {
	return conn.Raw(func(c any) error {
		return duckdb.WithNativeConnection(c.(driver.Conn), func(native mapping.Connection) error {
			var res mapping.Result
			defer mapping.DestroyResult(&res)
			if mapping.Query(native, query, &res) == mapping.StateError {
				return errors.New(mapping.ResultError(&res))
			}
			for {
				if err := ctx.Err(); err != nil {
					return err
				}
				data := mapping.FetchChunk(res)
				if data.Ptr == nil {
					return nil
				}
				fn(chunk{data, int(mapping.DataChunkGetSize(data))})
				mapping.DestroyDataChunk(&data)
			}
		})
	})
}

// column returns a column of numbers without copying it, so it is gone when
// eachChunk goes on. T must be the size of the column's type, and the column
// must have no nulls: the query casts and coalesces to be sure.
func column[T int32 | int64 | uint64](c chunk, i int) []T {
	return unsafe.Slice((*T)(mapping.VectorGetData(mapping.DataChunkGetVector(c.data, mapping.IdxT(i)))), c.rows)
}
