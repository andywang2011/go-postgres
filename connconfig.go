package postgres

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// neutralDSN names every setting the driver would otherwise take from a PG*
// environment variable. The values that matter are set on the parsed result.
const neutralDSN = "host=localhost port=5432 user=x password=x dbname=x sslmode=disable sslcertmode=disable " +
	"sslrootcert='' sslcert='' sslkey='' " +
	"sslnegotiation=postgres target_session_attrs=any min_protocol_version=3.0 max_protocol_version=3.0 " +
	"channel_binding=prefer require_auth='' connect_timeout=0"

// connConfig translates a validated Config for the driver. Building it from
// fields, not from a string, keeps the password out of any DSN.
func (c Config) connConfig() (*pgx.ConnConfig, error) {
	loc, err := c.location()
	if err != nil {
		return nil, err
	}
	var cc *pgx.ConnConfig
	if c.DSN != "" {
		if cc, err = parseDSN(c.DSN); err != nil {
			return nil, err
		}
	} else {
		if cc, err = pgx.ParseConfig(neutralDSN); err != nil {
			return nil, err
		}
		host, port, err := splitAddress(c.Address)
		if err != nil {
			return nil, err
		}
		cc.Host, cc.Port, cc.Database, cc.User, cc.Password = host, port, c.Database, c.Username, c.Password
		if cc.TLSConfig, err = c.tlsConfig(host); err != nil {
			return nil, err
		}
		cc.Fallbacks = nil
		cc.RuntimeParams = map[string]string{}
	}
	if cc.ConnectTimeout == 0 {
		cc.ConnectTimeout = time.Duration(c.TimeoutSec) * time.Second
	}
	setDefault := func(name, value string) {
		if _, set := cc.RuntimeParams[name]; !set && value != "" {
			cc.RuntimeParams[name] = value
		}
	}
	setDefault("timezone", loc.String())
	setDefault("search_path", c.Schema)
	setDefault("application_name", c.ApplicationName)
	if c.StatementTimeout > 0 {
		// At least one millisecond: 0 would switch the timeout off.
		setDefault("statement_timeout", strconv.FormatInt(max(c.StatementTimeout.Milliseconds(), 1), 10))
	}
	if c.TransactionPooling {
		cc.DefaultQueryExecMode = pgx.QueryExecModeExec
		cc.StatementCacheCapacity = 0
		cc.DescriptionCacheCapacity = 0
	}
	return cc, nil
}

// scanTimesIn makes conn return timestamptz values in loc. The driver would
// use the time zone of the machine.
func scanTimesIn(loc *time.Location) func(context.Context, *pgx.Conn) error {
	return func(_ context.Context, conn *pgx.Conn) error {
		conn.TypeMap().RegisterType(&pgtype.Type{
			Name:  "timestamptz",
			OID:   pgtype.TimestamptzOID,
			Codec: &pgtype.TimestamptzCodec{ScanLocation: loc},
		})
		return nil
	}
}
