package tlskeyexchange_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/emancu/pgdoctor/check"
	"github.com/emancu/pgdoctor/checks/tlskeyexchange"
	"github.com/emancu/pgdoctor/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type queryer struct {
	row db.TLSKeyExchangeRow
	err error
}

func (q queryer) TLSKeyExchange(context.Context) (db.TLSKeyExchangeRow, error) {
	return q.row, q.err
}

func severities(report *check.Report) map[string]check.Severity {
	out := map[string]check.Severity{}
	for _, f := range report.Results {
		out[f.ID] = f.Severity
	}
	return out
}

func Test_TLSKeyExchange(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		row      db.TLSKeyExchangeRow
		required bool
		want     map[string]check.Severity
	}{
		{
			name: "ML-KEM and TLS 1.3",
			row:  db.TLSKeyExchangeRow{Ssl: "on", Groups: "X25519MLKEM768:X25519:prime256v1", MinProtocol: "TLSv1.3"},
			want: map[string]check.Severity{"ssl_groups": check.SeverityPass, "ssl_min_protocol_version": check.SeverityPass},
		},
		{
			name:     "lowercase ML-KEM group",
			row:      db.TLSKeyExchangeRow{Ssl: "on", Groups: "x25519mlkem768", MinProtocol: "TLSv1.3"},
			required: true,
			want:     map[string]check.Severity{"ssl_groups": check.SeverityPass, "ssl_min_protocol_version": check.SeverityPass},
		},
		{
			name: "defaults, not required",
			row:  db.TLSKeyExchangeRow{Ssl: "on", Groups: "X25519:prime256v1", MinProtocol: "TLSv1.2"},
			want: map[string]check.Severity{"ssl_groups": check.SeverityInfo, "ssl_min_protocol_version": check.SeverityInfo},
		},
		{
			name:     "defaults, required",
			row:      db.TLSKeyExchangeRow{Ssl: "on", Groups: "X25519:prime256v1", MinProtocol: "TLSv1.2"},
			required: true,
			want:     map[string]check.Severity{"ssl_groups": check.SeverityFail, "ssl_min_protocol_version": check.SeverityFail},
		},
		{
			name:     "ML-KEM over TLS 1.2 minimum, required",
			row:      db.TLSKeyExchangeRow{Ssl: "on", Groups: "X25519MLKEM768:X25519", MinProtocol: "TLSv1.2"},
			required: true,
			want:     map[string]check.Severity{"ssl_groups": check.SeverityPass, "ssl_min_protocol_version": check.SeverityFail},
		},
		{
			name:     "TLS off, required",
			row:      db.TLSKeyExchangeRow{Ssl: "off", Groups: "X25519MLKEM768", MinProtocol: "TLSv1.3"},
			required: true,
			want:     map[string]check.Severity{"tls-key-exchange": check.SeverityFail},
		},
		{
			name: "TLS off, not required",
			row:  db.TLSKeyExchangeRow{Ssl: "off", Groups: "prime256v1", MinProtocol: "TLSv1.2"},
			want: map[string]check.Severity{"tls-key-exchange": check.SeverityInfo},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			checker := tlskeyexchange.New(queryer{row: tt.row}, tlskeyexchange.Config{Required: tt.required})
			report, err := checker.Check(context.Background())

			require.NoError(t, err)
			assert.Equal(t, tt.want, severities(report))
		})
	}
}

func Test_PostgreSQL17(t *testing.T) {
	t.Parallel()

	ctx := check.ContextWithInstanceMetadata(context.Background(), &check.InstanceMetadata{EngineVersionMajor: 17})
	checker := tlskeyexchange.New(queryer{row: db.TLSKeyExchangeRow{Ssl: "on", Groups: "prime256v1", MinProtocol: "TLSv1.2"}}, tlskeyexchange.Config{Required: true})

	report, err := checker.Check(ctx)

	require.NoError(t, err)
	require.Equal(t, "ssl_groups", report.Results[0].ID)
	assert.Equal(t, check.SeverityFail, report.Results[0].Severity)
	assert.Contains(t, report.Results[0].Details, "PostgreSQL 17 cannot offer ML-KEM groups")
}

func Test_QueryError(t *testing.T) {
	t.Parallel()

	checker := tlskeyexchange.New(queryer{err: fmt.Errorf("connection refused")}, tlskeyexchange.DefaultConfig())

	_, err := checker.Check(context.Background())

	require.ErrorContains(t, err, "configs/tls-key-exchange")
}

func Test_Metadata(t *testing.T) {
	t.Parallel()

	m := tlskeyexchange.Metadata()
	assert.NotEmpty(t, m.CheckID)
	assert.NotEmpty(t, m.Name)
	assert.NotEmpty(t, m.Category)
	assert.NotEmpty(t, m.SQL)
	assert.NotEmpty(t, m.Readme)
}
