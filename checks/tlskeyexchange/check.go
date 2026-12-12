// Package tlskeyexchange implements a check for post-quantum (ML-KEM) TLS key exchange.
package tlskeyexchange

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/emancu/pgdoctor/check"
	"github.com/emancu/pgdoctor/db"
)

//go:embed query.sql
var querySQL string

//go:embed README.md
var readme string

type TLSKeyExchangeQueries interface {
	TLSKeyExchange(context.Context) (db.TLSKeyExchangeRow, error)
}

type Config struct {
	Required bool `yaml:"required"`
}

func DefaultConfig() Config {
	return Config{}
}

func (c Config) Validate() error {
	return nil
}

type checker struct {
	queryer TLSKeyExchangeQueries
	cfg     Config
}

func Metadata() check.Metadata {
	return check.Metadata{
		Category:    check.CategoryConfigs,
		CheckID:     "tls-key-exchange",
		Name:        "TLS Key Exchange",
		Description: "Checks that the server offers post-quantum (ML-KEM) TLS key exchange",
		Readme:      readme,
		SQL:         querySQL,
	}
}

func New(queryer TLSKeyExchangeQueries, cfg Config) check.Checker {
	return &checker{queryer: queryer, cfg: cfg}
}

func (c *checker) Metadata() check.Metadata {
	return Metadata()
}

func (c *checker) Check(ctx context.Context) (*check.Report, error) {
	report := check.NewReport(Metadata())

	row, err := c.queryer.TLSKeyExchange(ctx)
	if err != nil {
		return nil, fmt.Errorf("running %s/%s: %w", report.Category, report.CheckID, err)
	}

	missing := check.SeverityInfo
	if c.cfg.Required {
		missing = check.SeverityFail
	}

	if row.Ssl != "on" {
		report.AddFinding(check.Finding{
			ID:       report.CheckID,
			Name:     report.Name,
			Severity: missing,
			Details:  "TLS is off (ssl = off), so no connection uses ML-KEM key exchange.",
		})
		return report, nil
	}

	groups := check.Finding{
		ID:       "ssl_groups",
		Name:     "ML-KEM groups: " + row.Groups,
		Severity: check.SeverityPass,
		Details:  "The server offers an ML-KEM group. A client with ML-KEM support (OpenSSL 3.5 or later, Go 1.24 or later) uses it.",
	}
	if !strings.Contains(strings.ToUpper(row.Groups), "MLKEM") {
		groups.Severity = missing
		groups.Details = "The server offers no ML-KEM group, so every connection uses a classical key exchange. " +
			"Add X25519MLKEM768 at the start of ssl_groups and keep a classical group for old clients, for example 'X25519MLKEM768:X25519:prime256v1'."
		if meta := check.InstanceMetadataFromContext(ctx); meta != nil && meta.EngineVersionMajor > 0 && meta.EngineVersionMajor < 18 {
			groups.Details = fmt.Sprintf("PostgreSQL %d cannot offer ML-KEM groups: ssl_groups needs PostgreSQL 18. "+
				"Upgrade to PostgreSQL 18, then set ssl_groups.", meta.EngineVersionMajor)
		}
	}
	report.AddFinding(groups)

	protocol := check.Finding{
		ID:       "ssl_min_protocol_version",
		Name:     "Minimum TLS version: " + row.MinProtocol,
		Severity: check.SeverityPass,
		Details:  "Every connection uses TLS 1.3, which ML-KEM requires.",
	}
	if row.MinProtocol != "TLSv1.3" {
		protocol.Severity = missing
		protocol.Details = "ML-KEM requires TLS 1.3. A client that connects with TLS 1.2 gets a classical key exchange. " +
			"Set ssl_min_protocol_version to TLSv1.3 after you confirm that every client supports TLS 1.3."
	}
	report.AddFinding(protocol)

	return report, nil
}
