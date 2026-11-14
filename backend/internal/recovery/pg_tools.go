package recovery

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// PostgresToolEnv resolves a pgx connection for the PostgreSQL client tools.
// PostgreSQL tools treat PGDATABASE as a database name, not a connection URI.
// Resolve the same connection pgx uses into environment fields. Passwords never
// appear in argv, and ambient service/host routing cannot select another DB.
func PostgresToolEnv(dsn string) ([]string, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid protected PostgreSQL tool connection")
	}
	parameters, err := connectionParameters(dsn)
	if err != nil {
		return nil, err
	}
	if parameters["service"] != "" || os.Getenv("PGSERVICE") != "" {
		return nil, fmt.Errorf("backup tools require explicit connection and TLS settings, not ambient service routing")
	}
	for _, fallback := range cfg.Fallbacks {
		if fallback.Host != cfg.Host || fallback.Port != cfg.Port {
			return nil, fmt.Errorf("backup tools require one explicitly bound PostgreSQL host")
		}
	}
	values := map[string]string{"PGHOST": cfg.Host, "PGPORT": strconv.Itoa(int(cfg.Port)),
		"PGUSER": cfg.User, "PGPASSWORD": cfg.Password, "PGDATABASE": cfg.Database}
	for parameter, environment := range map[string]string{
		"sslmode": "PGSSLMODE", "sslrootcert": "PGSSLROOTCERT", "sslcert": "PGSSLCERT", "sslkey": "PGSSLKEY",
		"sslpassword": "PGSSLPASSWORD", "sslsni": "PGSSLSNI", "connect_timeout": "PGCONNECT_TIMEOUT",
		"options": "PGOPTIONS", "application_name": "PGAPPNAME", "target_session_attrs": "PGTARGETSESSIONATTRS",
	} {
		if value, ok := parameters[parameter]; ok {
			values[environment] = value
		}
	}
	if _, ok := values["PGSSLMODE"]; !ok && os.Getenv("PGSSLMODE") == "" {
		if cfg.TLSConfig == nil {
			values["PGSSLMODE"] = "disable"
		} else {
			values["PGSSLMODE"] = "prefer"
		}
	}
	environment := []string{}
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if _, replaced := values[key]; replaced || key == "PGSERVICE" || key == "PGSERVICEFILE" || key == "PGHOSTADDR" {
			continue
		}
		environment = append(environment, item)
	}
	for key, value := range values {
		environment = append(environment, key+"="+value)
	}
	return environment, nil
}

func connectionParameters(dsn string) (map[string]string, error) {
	parameters := map[string]string{}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		parsed, err := url.Parse(dsn)
		if err != nil {
			return nil, fmt.Errorf("invalid PostgreSQL connection URI")
		}
		for key, values := range parsed.Query() {
			if len(values) != 1 {
				return nil, fmt.Errorf("duplicate PostgreSQL connection parameter")
			}
			parameters[key] = values[0]
		}
		return parameters, nil
	}
	// libpq keyword values may be quoted and use backslash escapes. pgx already
	// validates the DSN; keep the original TLS/tool options without reinterpreting
	// escaped spaces, quotes or equals signs as another parameter.
	for remaining := strings.TrimSpace(dsn); remaining != ""; {
		equals := strings.IndexByte(remaining, '=')
		if equals < 1 {
			return nil, fmt.Errorf("invalid PostgreSQL keyword connection")
		}
		key := strings.TrimSpace(remaining[:equals])
		remaining = strings.TrimLeftFunc(remaining[equals+1:], unicode.IsSpace)
		quoted := strings.HasPrefix(remaining, "'")
		if quoted {
			remaining = remaining[1:]
		}
		var value strings.Builder
		closed := !quoted
		for len(remaining) > 0 {
			character := remaining[0]
			remaining = remaining[1:]
			if character == '\\' {
				if len(remaining) == 0 {
					return nil, fmt.Errorf("invalid PostgreSQL value escape")
				}
				value.WriteByte(remaining[0])
				remaining = remaining[1:]
			} else if quoted && character == '\'' {
				closed = true
				break
			} else if !quoted && unicode.IsSpace(rune(character)) {
				break
			} else {
				value.WriteByte(character)
			}
		}
		if !closed {
			return nil, fmt.Errorf("unterminated PostgreSQL connection value")
		}
		parameters[key] = value.String()
		remaining = strings.TrimSpace(remaining)
	}
	return parameters, nil
}
