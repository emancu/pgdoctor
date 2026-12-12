package pgversion_test

import (
	"context"
	"testing"

	"github.com/emancu/pgdoctor/check"
	"github.com/emancu/pgdoctor/checks/pgversion"
	"github.com/emancu/pgdoctor/db"
	"github.com/stretchr/testify/require"
)

func newStaticVersioner(row db.PGVersionRow) pgversion.VersionQueries {
	return pgVersioner(func() db.PGVersionRow {
		return row
	})
}

type pgVersioner func() db.PGVersionRow

func (f pgVersioner) PGVersion(context.Context) (db.PGVersionRow, error) {
	return f(), nil
}

func Test_Version(t *testing.T) {
	t.Parallel()

	floor := pgversion.Config{WarnBelow: "18.6", FailBelow: "18.6"}
	band := pgversion.Config{WarnBelow: "18.6", FailBelow: "17"}
	perMajor := pgversion.Config{WarnBelow: "18", FailBelow: "17", FailBelowMinor: []string{"18.7", "17.12"}}

	type testCase struct {
		Name             string
		Config           pgversion.Config
		Row              db.PGVersionRow
		ExpectedSeverity check.Severity
		ExpectedDetails  string
	}

	testCases := []testCase{
		{
			Name:             "PG 14 - below the default fail version",
			Config:           pgversion.DefaultConfig(),
			Row:              db.PGVersionRow{Major: 14, Minor: 25},
			ExpectedSeverity: check.SeverityFail,
			ExpectedDetails:  "Running PostgreSQL 14.25, which is below fail_below 15. Upgrade to PostgreSQL 16 or later.",
		},
		{
			Name:             "PG 15 - below the default warn version",
			Config:           pgversion.DefaultConfig(),
			Row:              db.PGVersionRow{Major: 15, Minor: 20},
			ExpectedSeverity: check.SeverityWarn,
			ExpectedDetails:  "Running PostgreSQL 15.20, which is below warn_below 16. Upgrade to PostgreSQL 16 or later.",
		},
		{
			Name:             "PG 16 - supported",
			Config:           pgversion.DefaultConfig(),
			Row:              db.PGVersionRow{Major: 16, Minor: 0},
			ExpectedSeverity: check.SeverityPass,
		},
		{
			Name:             "PG 17 - current",
			Config:           pgversion.DefaultConfig(),
			Row:              db.PGVersionRow{Major: 17, Minor: 0},
			ExpectedSeverity: check.SeverityPass,
		},
		{
			Name:             "PG 18.5 - below a minor floor",
			Config:           floor,
			Row:              db.PGVersionRow{Major: 18, Minor: 5},
			ExpectedSeverity: check.SeverityFail,
			ExpectedDetails:  "Running PostgreSQL 18.5, which is below fail_below 18.6. Upgrade to PostgreSQL 18.6 or later.",
		},
		{
			Name:             "PG 18.6 - at a minor floor",
			Config:           floor,
			Row:              db.PGVersionRow{Major: 18, Minor: 6},
			ExpectedSeverity: check.SeverityPass,
		},
		{
			Name:             "PG 17.9 - below a minor floor on an older major",
			Config:           floor,
			Row:              db.PGVersionRow{Major: 17, Minor: 9},
			ExpectedSeverity: check.SeverityFail,
			ExpectedDetails:  "Running PostgreSQL 17.9, which is below fail_below 18.6.",
		},
		{
			Name:             "PG 19.0 - above a minor floor",
			Config:           floor,
			Row:              db.PGVersionRow{Major: 19, Minor: 0},
			ExpectedSeverity: check.SeverityPass,
		},
		{
			Name:             "PG 17.9 - between the fail and warn versions",
			Config:           band,
			Row:              db.PGVersionRow{Major: 17, Minor: 9},
			ExpectedSeverity: check.SeverityWarn,
			ExpectedDetails:  "Running PostgreSQL 17.9, which is below warn_below 18.6.",
		},
		{
			Name:             "PG 16.12 - below the fail version",
			Config:           band,
			Row:              db.PGVersionRow{Major: 16, Minor: 12},
			ExpectedSeverity: check.SeverityFail,
			ExpectedDetails:  "Running PostgreSQL 16.12, which is below fail_below 17. Upgrade to PostgreSQL 18.6 or later.",
		},
		{
			Name:             "PG 18.6 - below the minor floor of its major",
			Config:           perMajor,
			Row:              db.PGVersionRow{Major: 18, Minor: 6},
			ExpectedSeverity: check.SeverityFail,
			ExpectedDetails:  "Running PostgreSQL 18.6, which is below fail_below_minor 18.7. Upgrade to PostgreSQL 18.7 or later.",
		},
		{
			Name:             "PG 18.7 - at the minor floor of its major",
			Config:           perMajor,
			Row:              db.PGVersionRow{Major: 18, Minor: 7},
			ExpectedSeverity: check.SeverityPass,
		},
		{
			Name:             "PG 17.11 - minor floor wins over the warn version",
			Config:           perMajor,
			Row:              db.PGVersionRow{Major: 17, Minor: 11},
			ExpectedSeverity: check.SeverityFail,
			ExpectedDetails:  "Running PostgreSQL 17.11, which is below fail_below_minor 17.12. Upgrade to PostgreSQL 17.12 or later.",
		},
		{
			Name:             "PG 17.12 - at the minor floor, below the warn version",
			Config:           perMajor,
			Row:              db.PGVersionRow{Major: 17, Minor: 12},
			ExpectedSeverity: check.SeverityWarn,
			ExpectedDetails:  "Running PostgreSQL 17.12, which is below warn_below 18. Upgrade to PostgreSQL 18 or later.",
		},
		{
			Name:             "PG 19.0 - no minor floor for its major",
			Config:           perMajor,
			Row:              db.PGVersionRow{Major: 19, Minor: 0},
			ExpectedSeverity: check.SeverityPass,
		},
		{
			Name:             "PG 16.16 - fail version wins over the minor floors",
			Config:           perMajor,
			Row:              db.PGVersionRow{Major: 16, Minor: 16},
			ExpectedSeverity: check.SeverityFail,
			ExpectedDetails:  "Running PostgreSQL 16.16, which is below fail_below 17. Upgrade to PostgreSQL 18 or later.",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()

			versioner := newStaticVersioner(tc.Row)
			checker := pgversion.New(versioner, tc.Config)

			report, err := checker.Check(context.Background())
			require.NoError(t, err)

			results := report.Results
			require.Equal(t, 1, len(results))
			require.Equal(t, tc.ExpectedSeverity, results[0].Severity)
			require.Contains(t, results[0].Details, tc.ExpectedDetails)
		})
	}
}

func Test_InvalidConfig(t *testing.T) {
	t.Parallel()

	checker := pgversion.New(newStaticVersioner(db.PGVersionRow{Major: 18, Minor: 6}), pgversion.Config{})

	_, err := checker.Check(context.Background())

	require.ErrorContains(t, err, "configs/pg-version: warn_below")
}

func Test_InvalidMinorFloor(t *testing.T) {
	t.Parallel()

	cfg := pgversion.DefaultConfig()
	cfg.FailBelowMinor = []string{"18"}
	checker := pgversion.New(newStaticVersioner(db.PGVersionRow{Major: 18, Minor: 6}), cfg)

	_, err := checker.Check(context.Background())

	require.ErrorContains(t, err, "configs/pg-version: fail_below_minor")
}

func TestConfigValidateMinorFloors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		floors  []string
		wantErr string
	}{
		{"none", nil, ""},
		{"one per major", []string{"18.7", "17.12", "16.16"}, ""},
		{"two-digit minor", []string{"18.10"}, ""},
		{"major only", []string{"18"}, `fail_below_minor: "18" is not a version such as 18.6`},
		{"patch version", []string{"18.7.1"}, `fail_below_minor: "18.7.1" is not a version such as 18.6`},
		{"v prefix", []string{"v18.7"}, `fail_below_minor: "v18.7" is not a version such as 18.6`},
		{"same major twice", []string{"18.6", "18.7"}, "fail_below_minor: 18.6 and 18.7 have the same major version"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := pgversion.DefaultConfig()
			cfg.FailBelowMinor = tt.floors
			err := cfg.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tt.wantErr)
			}
		})
	}
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		warn, fail string
		wantErr    bool
	}{
		{"defaults", "16", "15", false},
		{"minor versions", "18.6", "18.6", false},
		{"warn above fail", "18.6", "17", false},
		{"two-digit minor", "18.10", "18.9", false},
		{"warn below fail", "17", "18.6", true},
		{"empty warn", "", "14", true},
		{"empty fail", "15", "", true},
		{"patch version", "18.6.1", "14", true},
		{"patch version on the fail version", "18.6", "17.2.1", true},
		{"trailing dot", "18.", "14", true},
		{"negative minor", "18.-1", "14", true},
		{"not a number", "latest", "14", true},
		{"zero patch version", "18.6.0", "14", true},
		{"v prefix", "v18", "14", true},
		{"prerelease", "18.6-beta", "14", true},
		{"build metadata", "18.6+rds", "14", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := pgversion.Config{WarnBelow: tt.warn, FailBelow: tt.fail}.Validate()
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
