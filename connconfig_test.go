package postgres

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestStructuredConfigIgnoresTheEnvironment(t *testing.T) {
	for k, v := range map[string]string{
		"PGHOST": "evil", "PGPORT": "1", "PGUSER": "evil", "PGPASSWORD": "evil", "PGDATABASE": "evil", "PGSSLMODE": "nonsense",
		"PGSSLROOTCERT": "/missing", "PGSSLCERT": "/missing", "PGAPPNAME": "evil", "PGOPTIONS": "-c evil=1", "PGTZ": "evil",
		"PGTARGETSESSIONATTRS": "standby", "PGCHANNELBINDING": "require", "PGREQUIREAUTH": "none", "PGCONNECT_TIMEOUT": "nonsense",
		"PGMINPROTOCOLVERSION": "nonsense", "PGMAXPROTOCOLVERSION": "nonsense", "PGSSLNEGOTIATION": "direct", "PGSSLCERTMODE": "require",
	} {
		t.Setenv(k, v)
	}
	cfg := valid()
	cfg.Schema, cfg.ApplicationName, cfg.StatementTimeout = "app", "svc", 1500*time.Millisecond
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	cc, err := cfg.connConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cc.Host != "db.example.com" || cc.Port != 5432 || cc.User != "app" || cc.Password != "s3cret-pw" || cc.Database != "orders" {
		t.Fatalf("%s:%d %s %s", cc.Host, cc.Port, cc.User, cc.Database)
	}
	if cc.TLSConfig == nil || cc.TLSConfig.InsecureSkipVerify || cc.TLSConfig.ServerName != "db.example.com" || len(cc.Fallbacks) != 0 {
		t.Fatalf("tls %+v, %d fallbacks", cc.TLSConfig, len(cc.Fallbacks))
	}
	if cc.ValidateConnect != nil || cc.RequireAuth != "" || cc.ChannelBinding != "prefer" || cc.ConnectTimeout != 20*time.Second {
		t.Fatalf("%q %q %v", cc.RequireAuth, cc.ChannelBinding, cc.ConnectTimeout)
	}
	want := map[string]string{"timezone": "UTC", "search_path": "app", "application_name": "svc", "statement_timeout": "1500"}
	if len(cc.RuntimeParams) != len(want) {
		t.Fatalf("%v", cc.RuntimeParams)
	}
	for k, v := range want {
		if cc.RuntimeParams[k] != v {
			t.Errorf("%s = %q, want %q", k, cc.RuntimeParams[k], v)
		}
	}
}

func TestDSNSettingsWin(t *testing.T) {
	cfg := Config{
		DSN:    "postgres://u:p@localhost/d?sslmode=disable&search_path=theirs&connect_timeout=3",
		Schema: "ours", ApplicationName: "svc",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	cc, err := cfg.connConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cc.RuntimeParams["search_path"] != "theirs" || cc.RuntimeParams["application_name"] != "svc" || cc.ConnectTimeout != 3*time.Second {
		t.Fatalf("%v %v", cc.RuntimeParams, cc.ConnectTimeout)
	}
}

func TestTransactionPoolingKeepsNoStatements(t *testing.T) {
	cfg := valid()
	cfg.TransactionPooling = true
	cc, err := cfg.connConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cc.DefaultQueryExecMode != pgx.QueryExecModeExec || cc.StatementCacheCapacity != 0 {
		t.Fatalf("%v %d", cc.DefaultQueryExecMode, cc.StatementCacheCapacity)
	}
}

func FuzzSplitAddress(f *testing.F) {
	for _, s := range []string{"db", "db:5432", "[::1]:1", "::1", ":", "a:b:c", "/run/postgresql"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if _, port, err := splitAddress(s); err == nil && port == 0 {
			t.Fatalf("%q: port 0", s)
		}
	})
}
