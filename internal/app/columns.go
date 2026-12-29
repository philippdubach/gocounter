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
// rows takes far longer than the query. Text from outside goes into args, never
// into the query.
func eachChunk(ctx context.Context, conn *sql.Conn, query string, fn func(chunk) error, args ...string) error {
	return conn.Raw(func(c any) error {
		return duckdb.WithNativeConnection(c.(driver.Conn), func(native mapping.Connection) error {
			var ask mapping.PreparedStatement
			defer mapping.DestroyPrepare(&ask)
			if mapping.Prepare(native, query, &ask) == mapping.StateError {
				return errors.New(mapping.PrepareError(ask))
			}
			for i, arg := range args {
				if mapping.BindVarchar(ask, mapping.IdxT(i+1), arg) == mapping.StateError {
					return errors.New(mapping.PrepareError(ask))
				}
			}
			var res mapping.Result
			defer mapping.DestroyResult(&res)
			if mapping.ExecutePrepared(ask, &res) == mapping.StateError {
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
				err := fn(chunk{data, int(mapping.DataChunkGetSize(data))})
				mapping.DestroyDataChunk(&data)
				if err != nil {
					return err
				}
			}
		})
	})
}

// column returns a column of numbers without copying it, so it is gone when
// eachChunk goes on. T must be the size of the column's type, and the column
// must have no nulls: the query casts and coalesces to be sure.
func column[T int32 | int64 | uint64 | text](c chunk, i int) []T {
	return unsafe.Slice((*T)(mapping.VectorGetData(mapping.DataChunkGetVector(c.data, mapping.IdxT(i)))), c.rows)
}

// text is a varchar as DuckDB holds it, duckdb_string_t in its duckdb.h: up to
// 12 bytes stand in it from head on, longer ones where ptr says.
type text struct {
	size uint32
	head [4]byte
	ptr  *byte
}

const inlined = 12

// view returns the text without copying it, so it is gone when eachChunk goes on.
func (t *text) view() string {
	if t.size > inlined {
		return unsafe.String(t.ptr, t.size)
	}
	return unsafe.String((*byte)(unsafe.Add(unsafe.Pointer(t), unsafe.Offsetof(t.head))), t.size)
}
