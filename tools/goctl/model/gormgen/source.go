package gormgen

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// The supported databases.
const (
	DriverPostgres = "postgres"
	DriverMysql    = "mysql"
)

// The defaults of a connection built from its parts.
const (
	defaultHost         = "127.0.0.1"
	defaultPostgresPort = "5432"
	defaultMysqlPort    = "3306"
	defaultSSLMode      = "disable"
)

// Source describes a database.
type Source struct {
	// Driver is the kind of the database, postgres (the default) or mysql.
	Driver string
	// URL is a full connection string. When it is set the other fields are ignored.
	URL string
	// Host defaults to 127.0.0.1, Port to 5432 for postgres and to 3306 for mysql.
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	// SSLMode tells whether the connection is encrypted. It defaults to disable,
	// see Source.dsn how the values are told to each database.
	SSLMode string
	// Schema is the PostgreSQL schema the tables are read from, public by default.
	// MySQL has no schema, its database is DBName, so Schema must be empty for it.
	Schema string
}

// Validate checks that the database can be identified.
func (s Source) Validate() error {
	switch s.Driver {
	case DriverPostgres:
	case DriverMysql:
		if s.Schema != "" {
			return errors.New("schema is only used by postgres, the database of mysql is dbname")
		}
	default:
		return fmt.Errorf("unsupported database %q, expected %s or %s",
			s.Driver, DriverPostgres, DriverMysql)
	}

	if s.URL != "" {
		return nil
	}
	if s.User == "" {
		return errors.New("the database user is required when the connection string is not set")
	}
	if s.DBName == "" {
		return errors.New("the database name is required when the connection string is not set")
	}
	if s.Driver == DriverMysql {
		// an unknown sslmode is rejected, so that a PostgreSQL value passed by
		// mistake does not end up in the connection string of mysql
		if _, ok := mysqlTLS(s.SSLMode); !ok {
			return fmt.Errorf("unsupported sslmode %q for mysql, expected one of disable, require, verify-ca, verify-full",
				s.SSLMode)
		}
	}

	return nil
}

// DSN returns the connection string of the database.
func (s Source) DSN() string {
	if s.URL != "" {
		return s.URL
	}

	host, port, sslMode := s.Host, s.Port, s.SSLMode
	if host == "" {
		host = defaultHost
	}
	if port == "" {
		if s.Driver == DriverMysql {
			port = defaultMysqlPort
		} else {
			port = defaultPostgresPort
		}
	}
	if sslMode == "" {
		sslMode = defaultSSLMode
	}

	if s.Driver == DriverMysql {
		return s.mysqlDSN(host, port, sslMode)
	}
	return s.postgresDSN(host, port, sslMode)
}

// postgresDSN is the keyword=value connection string of PostgreSQL.
func (s Source) postgresDSN(host, port, sslMode string) string {
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		quoteDSN(host), quoteDSN(port), quoteDSN(s.User), quoteDSN(s.Password),
		quoteDSN(s.DBName), quoteDSN(sslMode))
	// The driver reads the tables and the columns of CURRENT_SCHEMA(), so the
	// connection has to end up in the schema when it is not the public one.
	if s.Schema != "" && s.Schema != DefaultSchema {
		dsn += " search_path=" + quoteDSN(s.Schema)
	}
	return dsn
}

// mysqlDSN is the connection string of go-sql-driver/mysql. The password may
// contain any character, it needs no quoting.
func (s Source) mysqlDSN(host, port, sslMode string) string {
	// parseTime makes the driver read the dates and the times as time.Time,
	// which is what the generated code expects.
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		s.User, s.Password, host, port, s.DBName)
	if tls, ok := mysqlTLS(sslMode); ok {
		dsn += "&tls=" + url.QueryEscape(tls)
	}
	return dsn
}

// mysqlTLS translates an sslmode into the tls parameter of go-sql-driver/mysql.
// It returns false for disable, and for anything which is not an sslmode of mysql.
func mysqlTLS(sslMode string) (string, bool) {
	switch sslMode {
	case "", defaultSSLMode:
		return "", false
	case "require":
		// encrypted, the certificate of the server is not verified
		return "skip-verify", true
	case "prefer":
		return "preferred", true
	case "verify-ca":
		return "verify-ca", true
	case "verify-full":
		return "verify-identity", true
	}
	return "", false
}

// quoteDSN quotes the value of a keyword=value connection string when needed.
func quoteDSN(value string) string {
	if !strings.ContainsAny(value, `' \`) {
		return value
	}

	return `'` + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value) + `'`
}
