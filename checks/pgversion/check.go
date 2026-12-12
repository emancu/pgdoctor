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
	WarnBelow      string   `yaml:"warn_below"`
	FailBelow      string   `yaml:"fail_below"`
	FailBelowMinor []string `yaml:"fail_below_minor"`
}

func DefaultConfig() Config {
	return Config{WarnBelow: "16", FailBelow: "15"}
}

func (c Config) Validate() error {
	if _, _, err := c.versions(); err != nil {
		return err
	}
	_, err := c.minorFloors()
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

func (c Config) minorFloors() (map[int]*goversion.Version, error) {
	floors := map[int]*goversion.Version{}
	for _, s := range c.FailBelowMinor {
		if !minorOnly.MatchString(s) {
			return nil, fmt.Errorf("fail_below_minor: %q is not a version such as 18.6", s)
		}
		v := goversion.Must(goversion.NewVersion(s))
		major := v.Segments()[0]
		if prev, ok := floors[major]; ok {
			return nil, fmt.Errorf("fail_below_minor: %s and %s have the same major version", prev.Original(), s)
		}
		floors[major] = v
	}
	return floors, nil
}

var (
	majorMinor = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	minorOnly  = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
)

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
	floors, err := c.cfg.minorFloors()
	if err != nil {
		return nil, fmt.Errorf("running %s/%s: %w", check.CategoryConfigs, report.CheckID, err)
	}

	row, err := c.versioner.PGVersion(ctx)
	if err != nil {
		return nil, fmt.Errorf("running %s/%s: %w", check.CategoryConfigs, report.CheckID, err)
	}

	running := goversion.Must(goversion.NewVersion(fmt.Sprintf("%d.%d", row.Major, row.Minor)))
	floor := floors[int(row.Major)]

	var severity check.Severity
	var key, threshold, target string
	switch {
	case running.LessThan(fail):
		severity, key, threshold, target = check.SeverityFail, "fail_below", c.cfg.FailBelow, c.cfg.WarnBelow
	case floor != nil && running.LessThan(floor):
		severity, key, threshold, target = check.SeverityFail, "fail_below_minor", floor.Original(), floor.Original()
	case running.LessThan(warn):
		severity, key, threshold, target = check.SeverityWarn, "warn_below", c.cfg.WarnBelow, c.cfg.WarnBelow
	default:
		report.AddFinding(check.Finding{
			Name:     report.Name,
			ID:       report.CheckID,
			Severity: check.SeverityPass,
		})

		return report, nil
	}

	report.AddFinding(check.Finding{
		ID:       report.CheckID,
		Name:     report.Name,
		Severity: severity,
		Details: fmt.Sprintf("Running PostgreSQL %d.%d, which is below %s %s. Upgrade to PostgreSQL %s or later.",
			row.Major, row.Minor, key, threshold, target),
	})

	return report, nil
}
