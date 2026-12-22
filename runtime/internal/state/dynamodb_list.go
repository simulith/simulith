package state

import (
	"context"
)

const (
	// ListTablesDefaultLimit is the AWS default page size when Limit is omitted.
	ListTablesDefaultLimit = 100
	// ListTablesMaxLimit is the maximum allowed Limit per request.
	ListTablesMaxLimit = 100
)

// ListTablesFilter selects table names for ListTables.
type ListTablesFilter struct {
	ExclusiveStartTableName string
	Limit                   int
}

// ListTablesPage is a page of table names and an optional continuation cursor.
type ListTablesPage struct {
	TableNames             []string
	LastEvaluatedTableName string
}

// ListTables returns table names ordered ascending, with AWS-style exclusive-start pagination.
func (s *SQLiteStore) ListTables(ctx context.Context, filter ListTablesFilter) (*ListTablesPage, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = ListTablesDefaultLimit
	}
	if limit > ListTablesMaxLimit {
		limit = ListTablesMaxLimit
	}

	start := filter.ExclusiveStartTableName
	rows, err := s.db.QueryContext(ctx,
		`SELECT name FROM dynamodb_tables WHERE name > ? ORDER BY name ASC LIMIT ?`,
		start, limit+1,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	page := &ListTablesPage{TableNames: names}
	if len(names) > limit {
		page.TableNames = names[:limit]
		page.LastEvaluatedTableName = page.TableNames[len(page.TableNames)-1]
	}
	if page.TableNames == nil {
		page.TableNames = []string{}
	}
	return page, nil
}
