package recovery

import (
	"strings"
	"testing"
)

func TestPostgresToolsResolveURIWithoutSecretsInArgumentsOrAmbientRouting(t *testing.T) {
	t.Setenv("PGHOSTADDR", "192.0.2.99")
	t.Setenv("PGDATABASE", "wrong_database")
	t.Setenv("PGPASSWORD", "ambient_password")
	environment, err := PostgresToolEnv("postgres://capture:p%40ss%27word@127.0.0.1:55432/isolated_backup?sslmode=disable&connect_timeout=5")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, item := range environment {
		key, value, _ := strings.Cut(item, "=")
		values[key] = value
	}
	for key, expected := range map[string]string{"PGHOST": "127.0.0.1", "PGPORT": "55432", "PGDATABASE": "isolated_backup", "PGUSER": "capture", "PGPASSWORD": "p@ss'word", "PGSSLMODE": "disable", "PGCONNECT_TIMEOUT": "5"} {
		if values[key] != expected {
			t.Fatalf("tool connection field %s was not bound correctly", key)
		}
	}
	if _, exists := values["PGHOSTADDR"]; exists {
		t.Fatal("ambient address may reroute snapshot capture")
	}
}

func TestPostgresToolKeywordConnectionPreservesTLSAndEscapedOptions(t *testing.T) {
	parameters, err := connectionParameters(`host=localhost user=backup dbname=isolated password='p\'ass' sslmode=verify-full sslrootcert='/protected/local ca.pem' options='-c application_name=capture'`)
	if err != nil {
		t.Fatal(err)
	}
	if parameters["sslmode"] != "verify-full" || parameters["sslrootcert"] != "/protected/local ca.pem" || parameters["password"] != "p'ass" || parameters["options"] != "-c application_name=capture" {
		t.Fatal("quoted connection or TLS values were reinterpreted")
	}
	for _, dsn := range []string{"postgres://localhost/db?sslmode=disable&sslmode=verify-full", "host=localhost password='unterminated", "host=localhost password=trailing\\"} {
		if _, err := connectionParameters(dsn); err == nil {
			t.Fatal("ambiguous or incomplete connection accepted")
		}
	}
}
