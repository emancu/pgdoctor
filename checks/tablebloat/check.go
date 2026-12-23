// Package tablebloat implements checks for PostgreSQL heap bloat estimation.
package tablebloat

import (
	"context"
	_ "embed"
	"fmt"
	"sort"

	"github.com/emancu/pgdoctor/check"
	"github.com/emancu/pgdoctor/db"
)

//go:embed query.sql
var querySQL string

//go:embed README.md
var readme string

const (
	warnPctThreshold = 50.0
	warnBloatBytes   = 10 * check.GiB
)

type TableBloatQueries interface {
	TableBloat(context.Context) ([]db.TableBloatRow, error)
}

type checker struct {
	queries TableBloatQueries
}

func Metadata() check.Metadata {
	return check.Metadata{
		Category:    check.CategoryVacuum,
		CheckID:     "table-bloat",
		Name:        "Table Bloat",
		Description: "Estimates heap bloat that only a table rewrite gives back",
		Readme:      readme,
		SQL:         querySQL,
	}
}

func New(queries TableBloatQueries) check.Checker {
	return &checker{
		queries: queries,
	}
}

func (c *checker) Metadata() check.Metadata {
	return Metadata()
}

func (c *checker) Check(ctx context.Context) (*check.Report, error) {
	report := check.NewReport(Metadata())

	rows, err := c.queries.TableBloat(ctx)
	if err != nil {
		return nil, fmt.Errorf("running %s/%s: %w", check.CategoryVacuum, report.CheckID, err)
	}

	if len(rows) == 0 {
		report.AddFinding(check.Finding{
			ID:       report.CheckID,
			Name:     report.Name,
			Severity: check.SeverityPass,
			Details:  "No table has an estimated bloat of 1GiB and 30% or more",
		})
		return report, nil
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].BloatBytes.Valid != rows[j].BloatBytes.Valid {
			return rows[i].BloatBytes.Valid
		}
		si, sj := rowSeverity(rows[i]), rowSeverity(rows[j])
		if si != sj {
			return si > sj
		}
		if rows[i].BloatBytes.Int64 != rows[j].BloatBytes.Int64 {
			return rows[i].BloatBytes.Int64 > rows[j].BloatBytes.Int64
		}
		return rows[i].TableName.String < rows[j].TableName.String
	})

	severity := check.SeverityInfo
	warnCount, unestimatedCount := 0, 0
	tableRows := make([]check.TableRow, 0, len(rows))
	for _, row := range rows {
		bloat, bloatPct := "-", "-"
		if row.BloatBytes.Valid {
			bloat = check.FormatBytes(row.BloatBytes.Int64)
			bloatPct = fmt.Sprintf("%.1f%%", check.NumericToFloat64(row.BloatPercent))
		} else {
			unestimatedCount++
		}
		rowSev := rowSeverity(row)
		if rowSev == check.SeverityWarn {
			warnCount++
			severity = check.SeverityWarn
		}
		tableRows = append(tableRows, check.TableRow{
			Cells:    []string{row.TableName.String, check.FormatBytes(row.HeapBytes.Int64), bloat, bloatPct},
			Severity: rowSev,
		})
	}

	details := fmt.Sprintf("%d table(s) listed, %d with >=10GiB or >=50%% bloat", len(rows), warnCount)
	if unestimatedCount > 0 {
		details += fmt.Sprintf(", %d without readable statistics", unestimatedCount)
	}
	if !rows[0].AnyEstimated.Bool {
		severity = check.SeveritySkip
	}

	report.AddFinding(check.Finding{
		ID:       report.CheckID,
		Name:     report.Name,
		Severity: severity,
		Details:  details,
		Table: &check.Table{
			Headers: []string{"Table", "Size", "Bloat", "Bloat %"},
			Rows:    tableRows,
		},
	})

	if severity == check.SeveritySkip {
		report.Severity = check.SeveritySkip
	}

	return report, nil
}

func rowSeverity(row db.TableBloatRow) check.Severity {
	if row.BloatBytes.Int64 >= warnBloatBytes || check.NumericToFloat64(row.BloatPercent) >= warnPctThreshold {
		return check.SeverityWarn
	}
	return check.SeverityInfo
}
