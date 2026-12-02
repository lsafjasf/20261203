// Package mock provides locally sourced mock tables: rows, primary-key
// candidates and schema versions. Nothing here is fetched remotely.
package mock

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"tablemerge/internal/model"
)

const baseVersion = "v1.0.0"

// LoadTables returns the two demo tables fresh (deep copied by callers
// via Store reload; here they are constructed per call).
func LoadTables() (left, right *model.Table) {
	customers := &model.Table{
		Name:      "customers",
		SchemaVer: baseVersion,
		Columns: []model.Column{
			{Name: "id", DataType: "int", IsPK: true, Unique: true},
			{Name: "name", DataType: "string"},
			{Name: "email", DataType: "string", Unique: true},
			{Name: "region", DataType: "string", Nullable: true},
			{Name: "created_at", DataType: "string"},
		},
		PKCandidates: [][]string{{"id"}, {"email"}},
		Rows: []model.Row{
			{"id": 1, "name": "Ada", "email": "ada@example.com", "region": "CN", "created_at": "2026-01-02"},
			{"id": 2, "name": "Bo", "email": "bo@example.com", "region": "EU", "created_at": "2026-01-10"},
			{"id": 3, "name": "Cy", "email": "cy@example.com", "region": nil, "created_at": "2026-02-01"},
			{"id": 4, "name": "Di", "email": "di@example.com", "region": "US", "created_at": "2026-02-15"},
		},
	}

	orders := &model.Table{
		Name:      "orders",
		SchemaVer: baseVersion,
		Columns: []model.Column{
			{Name: "id", DataType: "int", IsPK: true, Unique: true},
			{Name: "customer_id", DataType: "int"},
			{Name: "amount", DataType: "float"},
			{Name: "status", DataType: "string"},
			{Name: "created_at", DataType: "string"},
		},
		PKCandidates: [][]string{{"id"}},
		Rows: []model.Row{
			{"id": 101, "customer_id": 1, "amount": 99.5, "status": "paid", "created_at": "2026-03-01"},
			{"id": 102, "customer_id": 1, "amount": 12.0, "status": "paid", "created_at": "2026-03-02"},
			{"id": 103, "customer_id": 2, "amount": 240.0, "status": "pending", "created_at": "2026-03-04"},
			{"id": 104, "customer_id": 3, "amount": 7.8, "status": "refunded", "created_at": "2026-03-09"},
			{"id": 105, "customer_id": nil, "amount": 50.0, "status": "paid", "created_at": "2026-03-11"},
			{"id": 106, "customer_id": 9, "amount": 33.3, "status": "pending", "created_at": "2026-03-12"},
		},
	}
	return customers, orders
}

// RowID derives a stable row identifier: single-column PK value when a
// one-column primary key candidate exists, otherwise a content hash.
func RowID(t *model.Table, row model.Row) string {
	if len(t.PKCandidates) >= 1 && len(t.PKCandidates[0]) == 1 {
		return fmt.Sprintf("%v", row[t.PKCandidates[0][0]])
	}
	raw, _ := json.Marshal(row)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16])
}

// AllRowIDs returns the ordered row identifiers of a table.
func AllRowIDs(t *model.Table) []string {
	ids := make([]string, 0, len(t.Rows))
	for _, r := range t.Rows {
		ids = append(ids, RowID(t, r))
	}
	return ids
}

// RowSetHash fingerprints the full row-identity set for lock checks.
func RowSetHash(ids []string) string {
	raw, _ := json.Marshal(ids)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
