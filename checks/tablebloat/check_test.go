package tablebloat_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/emancu/pgdoctor/check"
	"github.com/emancu/pgdoctor/checks/tablebloat"
	"github.com/emancu/pgdoctor/db"
	"github.com/emancu/pgdoctor/internal/checktest"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockQueryer struct {
	rows []db.TableBloatRow
	err  error
}

func (m *mockQueryer) TableBloat(_ context.Context) ([]db.TableBloatRow, error) {
	return m.rows, m.err
}

func bloatedTable(name string, bloatPct float64, bloatBytes, heapBytes int64) db.TableBloatRow {
	var pct pgtype.Numeric
	_ = pct.Scan(fmt.Sprintf("%.1f", bloatPct))

	return db.TableBloatRow{
		TableName:    pgtype.Text{String: name, Valid: true},
		HeapBytes:    pgtype.Int8{Int64: heapBytes, Valid: true},
		BloatBytes:   pgtype.Int8{Int64: bloatBytes, Valid: true},
		BloatPercent: pct,
		AnyEstimated: pgtype.Bool{Bool: true, Valid: true},
	}
}

func unestimatedTable(name string, heapBytes int64) db.TableBloatRow {
	return db.TableBloatRow{
		TableName: pgtype.Text{String: name, Valid: true},
		HeapBytes: pgtype.Int8{Int64: heapBytes, Valid: true},
	}
}

func runCheck(t *testing.T, rows []db.TableBloatRow) *check.Report {
	t.Helper()

	checker := tablebloat.New(&mockQueryer{rows: rows})
	report, err := checker.Check(context.Background())

	require.NoError(t, err)
	checktest.AssertSeverityInvariant(t, report)

	return report
}

func TestTableBloat_EmptyResult(t *testing.T) {
	t.Parallel()

	report := runCheck(t, []db.TableBloatRow{})

	assert.Equal(t, check.SeverityPass, report.Severity)
	require.Len(t, report.Results, 1)
	assert.Equal(t, "table-bloat", report.Results[0].ID)
	assert.Equal(t, "Table Bloat", report.Results[0].Name)
	assert.Equal(t, check.SeverityPass, report.Results[0].Severity)
	assert.Equal(t, "No table has an estimated bloat of 1GiB and 30% or more", report.Results[0].Details)
	assert.Nil(t, report.Results[0].Table)
}

func TestTableBloat_SingleRow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		row      db.TableBloatRow
		severity check.Severity
		cells    []string
	}{
		{
			name:     "below both warn thresholds",
			row:      bloatedTable("public.bookings", 35.0, 2*check.GiB, 5*check.GiB+800*check.MiB),
			severity: check.SeverityInfo,
			cells:    []string{"public.bookings", "5.8GiB", "2.0GiB", "35.0%"},
		},
		{
			name:     "warn by percent",
			row:      bloatedTable("public.events", 55.0, 3*check.GiB/2, 2*check.GiB+800*check.MiB),
			severity: check.SeverityWarn,
			cells:    []string{"public.events", "2.8GiB", "1.5GiB", "55.0%"},
		},
		{
			name:     "warn by bytes",
			row:      bloatedTable("public.audits", 35.0, 12*check.GiB, 34*check.GiB),
			severity: check.SeverityWarn,
			cells:    []string{"public.audits", "34.0GiB", "12.0GiB", "35.0%"},
		},
		{
			name:     "exactly 50% is warn",
			row:      bloatedTable("public.t1", 50.0, 2*check.GiB, 4*check.GiB),
			severity: check.SeverityWarn,
			cells:    []string{"public.t1", "4.0GiB", "2.0GiB", "50.0%"},
		},
		{
			name:     "exactly 10GiB is warn",
			row:      bloatedTable("public.t2", 30.0, 10*check.GiB, 34*check.GiB),
			severity: check.SeverityWarn,
			cells:    []string{"public.t2", "34.0GiB", "10.0GiB", "30.0%"},
		},
		{
			name:     "just below both warn thresholds",
			row:      bloatedTable("public.t3", 49.9, 10*check.GiB-1, 21*check.GiB),
			severity: check.SeverityInfo,
			cells:    []string{"public.t3", "21.0GiB", "10.0GiB", "49.9%"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			report := runCheck(t, []db.TableBloatRow{tt.row})

			require.Len(t, report.Results, 1)
			finding := report.Results[0]
			assert.Equal(t, "table-bloat", finding.ID)
			assert.Equal(t, "Table Bloat", finding.Name)
			assert.Equal(t, tt.severity, finding.Severity)
			require.NotNil(t, finding.Table)
			assert.Equal(t, []string{"Table", "Size", "Bloat", "Bloat %"}, finding.Table.Headers)
			require.Len(t, finding.Table.Rows, 1)
			assert.Equal(t, tt.cells, finding.Table.Rows[0].Cells)
			assert.Equal(t, tt.severity, finding.Table.Rows[0].Severity)
		})
	}
}

func TestTableBloat_UnestimatedOnly(t *testing.T) {
	t.Parallel()

	report := runCheck(t, []db.TableBloatRow{
		unestimatedTable("public.a", 2*check.GiB),
		unestimatedTable("public.b", 5*check.GiB),
	})

	assert.Equal(t, check.SeveritySkip, report.Severity)
	finding := report.Results[0]
	assert.Equal(t, check.SeveritySkip, finding.Severity)
	assert.Equal(t, "2 table(s) listed, 0 with >=10GiB or >=50% bloat, 2 without readable statistics", finding.Details)
	for _, row := range finding.Table.Rows {
		assert.Equal(t, []string{"-", "-"}, row.Cells[2:])
		assert.Equal(t, check.SeverityInfo, row.Severity)
	}
}

func TestTableBloat_UnestimatedNextToHealthy(t *testing.T) {
	t.Parallel()

	row := unestimatedTable("public.a", 2*check.GiB)
	row.AnyEstimated = pgtype.Bool{Bool: true, Valid: true}

	report := runCheck(t, []db.TableBloatRow{row})

	assert.Equal(t, check.SeverityPass, report.Severity)
	assert.Equal(t, check.SeverityInfo, report.Results[0].Severity)
	assert.Equal(t, "1 table(s) listed, 0 with >=10GiB or >=50% bloat, 1 without readable statistics", report.Results[0].Details)
}

func TestTableBloat_MixedSortAndDetails(t *testing.T) {
	t.Parallel()

	report := runCheck(t, []db.TableBloatRow{
		unestimatedTable("public.z_unread", 50*check.GiB),
		bloatedTable("public.info_big", 40.0, 8*check.GiB, 20*check.GiB),
		unestimatedTable("public.a_unread", 2*check.GiB),
		bloatedTable("public.warn_pct", 60.0, 2*check.GiB, 3*check.GiB+400*check.MiB),
		bloatedTable("public.warn_bytes", 35.0, 15*check.GiB, 43*check.GiB),
		bloatedTable("public.info_small", 31.0, 1*check.GiB, 3*check.GiB+300*check.MiB),
		bloatedTable("public.b_warn_tie", 70.0, 2*check.GiB, 3*check.GiB),
	})

	finding := report.Results[0]
	assert.Equal(t, check.SeverityWarn, finding.Severity)
	assert.Equal(t, check.SeverityWarn, report.Severity)
	assert.Equal(t, "7 table(s) listed, 3 with >=10GiB or >=50% bloat, 2 without readable statistics", finding.Details)

	var names []string
	var severities []check.Severity
	for _, row := range finding.Table.Rows {
		names = append(names, row.Cells[0])
		severities = append(severities, row.Severity)
	}
	assert.Equal(t, []string{
		"public.warn_bytes",
		"public.b_warn_tie",
		"public.warn_pct",
		"public.info_big",
		"public.info_small",
		"public.a_unread",
		"public.z_unread",
	}, names)
	assert.Equal(t, []check.Severity{
		check.SeverityWarn,
		check.SeverityWarn,
		check.SeverityWarn,
		check.SeverityInfo,
		check.SeverityInfo,
		check.SeverityInfo,
		check.SeverityInfo,
	}, severities)
}

func TestTableBloat_NeverFails(t *testing.T) {
	t.Parallel()

	report := runCheck(t, []db.TableBloatRow{
		bloatedTable("public.huge", 95.0, 900*check.GiB, 950*check.GiB),
		unestimatedTable("public.unread", 2000*check.GiB),
	})

	assert.Equal(t, check.SeverityWarn, report.Severity)
	assert.Equal(t, check.SeverityWarn, report.Results[0].Severity)
	for _, row := range report.Results[0].Table.Rows {
		assert.NotEqual(t, check.SeverityFail, row.Severity)
	}
}

func TestTableBloat_QueryError(t *testing.T) {
	t.Parallel()

	checker := tablebloat.New(&mockQueryer{err: fmt.Errorf("connection refused")})
	report, err := checker.Check(context.Background())

	require.Error(t, err)
	assert.Nil(t, report)
	assert.ErrorContains(t, err, "vacuum/table-bloat")
	assert.ErrorContains(t, err, "connection refused")
}

func TestTableBloat_Metadata(t *testing.T) {
	t.Parallel()

	metadata := tablebloat.New(&mockQueryer{}).Metadata()

	assert.Equal(t, "table-bloat", metadata.CheckID)
	assert.Equal(t, "Table Bloat", metadata.Name)
	assert.Equal(t, check.CategoryVacuum, metadata.Category)
	assert.NotEmpty(t, metadata.SQL)
	assert.NotEmpty(t, metadata.Readme)
	assert.NotEmpty(t, metadata.Description)
}
