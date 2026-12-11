// Package pgversion implements a check for PostgreSQL version compliance and support status.
package pgversion

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"

	goversion "github.com/hashicorp/go-version"

	"github.com/emancu/pgdoctor/check"
	"github.com/emancu/pgdoctor/db"
)

//go:embed query.sql
var querySQL string

//go:embed README.md
var readme string

type VersionQueries interface {
	PGVersion(context.Context) (db.PGVersionRow, error)
}

type Config struct {
	WarnBelow string `yaml:"warn_below"`
	FailBelow string `yaml:"fail_below"`
}

func DefaultConfig() Config {
	return Config{WarnBelow: "15", FailBelow: "14"}
}

func (c Config) Validate() error {
	_, _, err := c.versions()
	return err
}

func (c Config) versions() (warn, fail *goversion.Version, err error) {
	if warn, err = minorVersion("warn_below", c.WarnBelow); err != nil {
		return nil, nil, err
	}
	if fail, err = minorVersion("fail_below", c.FailBelow); err != nil {
		return nil, nil, err
	}
	if warn.LessThan(fail) {
		return nil, nil, fmt.Errorf("warn_below %s must not be lower than fail_below %s", c.WarnBelow, c.FailBelow)
	}
	return warn, fail, nil
}

var majorMinor = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

func minorVersion(key, s string) (*goversion.Version, error) {
	if !majorMinor.MatchString(s) {
		return nil, fmt.Errorf("%s: %q is not a version such as 15 or 18.6", key, s)
	}
	return goversion.NewVersion(s)
}

type checker struct {
	versioner VersionQueries
	cfg       Config
}

func Metadata() check.Metadata {
	return check.Metadata{
		Category:    check.CategoryConfigs,
		CheckID:     "pg-version",
		Name:        "PostgreSQL Version",
		Description: "Checks the PostgreSQL version against the configured minimum versions",
		Readme:      readme,
		SQL:         querySQL,
	}
}

func New(versioner VersionQueries, cfg Config) check.Checker {
	return &checker{
		versioner: versioner,
		cfg:       cfg,
	}
}

func (c *checker) Metadata() check.Metadata {
	return Metadata()
}

func (c *checker) Check(ctx context.Context) (*check.Report, error) {
	report := check.NewReport(Metadata())

	warn, fail, err := c.cfg.versions()
	if err != nil {
		return nil, fmt.Errorf("running %s/%s: %w", check.CategoryConfigs, report.CheckID, err)
	}

	row, err := c.versioner.PGVersion(ctx)
	if err != nil {
		return nil, fmt.Errorf("running %s/%s: %w", check.CategoryConfigs, report.CheckID, err)
	}

	running := goversion.Must(goversion.NewVersion(fmt.Sprintf("%d.%d", row.Major, row.Minor)))
	if !running.LessThan(warn) {
		report.AddFinding(check.Finding{
			Name:     report.Name,
			ID:       report.CheckID,
			Severity: check.SeverityPass,
		})

		return report, nil
	}

	severity, key, threshold := check.SeverityWarn, "warn_below", c.cfg.WarnBelow
	if running.LessThan(fail) {
		severity, key, threshold = check.SeverityFail, "fail_below", c.cfg.FailBelow
	}

	report.AddFinding(check.Finding{
		ID:       report.CheckID,
		Name:     report.Name,
		Severity: severity,
		Details: fmt.Sprintf("Running PostgreSQL %d.%d, which is below %s %s. Upgrade to PostgreSQL %s or later.",
			row.Major, row.Minor, key, threshold, c.cfg.WarnBelow),
	})

	return report, nil
}
