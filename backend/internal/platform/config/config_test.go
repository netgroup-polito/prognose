package config

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func setRequired(t *testing.T) {
	t.Helper()
	for name, value := range map[string]string{
		"DB_URL":                   "jdbc:postgresql://database:5432/prognose",
		"DB_USER":                  "prognose",
		"DB_PASSWORD":              "secret",
		"KEYCLOAK_AUTH_SERVER_URL": "http://keycloak:8080",
		"KEYCLOAK_REALM":           "realm",
		"KEYCLOAK_CLIENT_ID":       "client",
		"KEYCLOAK_CLIENT_SECRET":   "client-secret",
	} {
		t.Setenv(name, value)
	}
}

func TestMigrationsAreOnUnlessSwitchedOff(t *testing.T) {
	for configured, wanted := range map[string]bool{
		"":      true,
		"true":  true,
		"1":     true,
		"false": false,
		"False": false,
		"FALSE": false,
		"0":     false,
	} {
		t.Run(configured, func(t *testing.T) {
			setRequired(t)
			t.Setenv("RUN_MIGRATIONS", configured)

			settings, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if settings.RunMigrations != wanted {
				t.Errorf("RUN_MIGRATIONS=%q gave %v, want %v", configured, settings.RunMigrations, wanted)
			}
		})
	}
}

func TestAnUnreadableSettingRefusesToStart(t *testing.T) {
	// Each of these used to be read as the default. "no" and "off" ran the migrations.
	for name, configured := range map[string]string{
		"RUN_MIGRATIONS":       "no",
		"EVENT_PROCESSOR_MODE": "observed",
		"EVENT_PROCESSOR_RATE": "a minute",
	} {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("PROVISIONERS_FILE", "/provisioners.yaml")
			t.Setenv(name, configured)

			if _, err := Load(); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("%s=%q was accepted or not named in the error: %v", name, configured, err)
			}
		})
	}
}

func TestTheAnnouncerModes(t *testing.T) {
	for configured, wanted := range map[string]AnnouncerMode{
		"":        AnnounceNormally,
		"normal":  AnnounceNormally,
		"observe": AnnounceWithoutWriting,
		"off":     AnnounceNothing,
	} {
		t.Run(configured, func(t *testing.T) {
			setRequired(t)
			t.Setenv("PROVISIONERS_FILE", "/provisioners.yaml")
			t.Setenv("EVENT_PROCESSOR_MODE", configured)

			settings, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if settings.AnnouncerMode != wanted {
				t.Errorf("EVENT_PROCESSOR_MODE=%q gave %q, want %q", configured, settings.AnnouncerMode, wanted)
			}
		})
	}
}

func TestObserveModeNeedsItsOwnProvisioners(t *testing.T) {
	setRequired(t)
	t.Setenv("EVENT_PROCESSOR_MODE", "observe")
	t.Setenv("PROVISIONERS_FILE", "")

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "PROVISIONERS_FILE") {
		t.Errorf("observe mode started without PROVISIONERS_FILE: %v", err)
	}
}

func TestAPasswordWithSpecialCharactersSurvivesTheConnectionString(t *testing.T) {
	for _, password := range []string{
		"plain",
		"with&password=other",
		"at@sign/and#hash",
		"spaces and ?question",
		"percent%20encoded",
		"colon:inside",
	} {
		t.Run(password, func(t *testing.T) {
			settings := Settings{
				DatabaseURL:      "jdbc:postgresql://database:5432/prognose?sslmode=disable",
				DatabaseUser:     "prognose",
				DatabasePassword: password,
			}

			connection, err := settings.DatabaseConnectionString()
			if err != nil {
				t.Fatal(err)
			}

			parsed, err := url.Parse(connection)
			if err != nil {
				t.Fatalf("%q is not a URL: %v", connection, err)
			}
			if got, _ := parsed.User.Password(); got != password {
				t.Errorf("the password came back as %q, want %q", got, password)
			}
			if parsed.User.Username() != "prognose" {
				t.Errorf("the user came back as %q", parsed.User.Username())
			}
			if parsed.Host != "database:5432" || parsed.Path != "/prognose" {
				t.Errorf("the address came back as %s%s", parsed.Host, parsed.Path)
			}
			if parsed.Query().Get("sslmode") != "disable" {
				t.Errorf("sslmode from DB_URL was lost: %q", parsed.RawQuery)
			}
			if parsed.Query().Has("password") {
				t.Error("part of the password became a query parameter")
			}

			// And as the driver reads it, which is what decides whether it connects.
			driver, err := pgxpool.ParseConfig(connection)
			if err != nil {
				t.Fatalf("the driver could not read the connection string: %v", err)
			}
			if driver.ConnConfig.Password != password || driver.ConnConfig.User != "prognose" ||
				driver.ConnConfig.Database != "prognose" {
				t.Errorf("the driver read user %q, password %q, database %q",
					driver.ConnConfig.User, driver.ConnConfig.Password, driver.ConnConfig.Database)
			}
		})
	}
}

func TestTheApplicationNameIsAddedToTheConnection(t *testing.T) {
	settings := Settings{
		DatabaseURL:             "postgresql://database/prognose?pool_max_conns=4",
		DatabaseUser:            "prognose_preprod",
		DatabasePassword:        "secret",
		DatabaseApplicationName: "prognose-preprod",
	}

	connection, err := settings.DatabaseConnectionString()
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(connection)

	if parsed.Query().Get("application_name") != "prognose-preprod" {
		t.Errorf("application_name missing from %q", parsed.RawQuery)
	}
	if parsed.Query().Get("pool_max_conns") != "4" {
		t.Errorf("pool_max_conns from DB_URL was lost: %q", parsed.RawQuery)
	}
}

func TestADatabaseAddressThatIsNotPostgresIsRefused(t *testing.T) {
	settings := Settings{DatabaseURL: "jdbc:oracle:thin:@database:1521/prognose"}
	if _, err := settings.DatabaseConnectionString(); err == nil {
		t.Error("an Oracle address was accepted")
	}
}

func TestTheFrontendAddressIsReadAsAnOriginEvenWithATrailingSlash(t *testing.T) {
	setRequired(t)
	t.Setenv("FRONTEND_APP_URL", "https://prognose.example.org/, https://demo.example.org")

	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"https://prognose.example.org", "https://demo.example.org", "http://localhost:3000"} {
		if !slices.Contains(settings.AllowedCrossOriginHosts, origin) {
			t.Errorf("%s is not an allowed origin; allowed: %v", origin, settings.AllowedCrossOriginHosts)
		}
	}
	if slices.Contains(settings.AllowedCrossOriginHosts, "https://prognose.example.org/") {
		t.Errorf("the trailing slash was kept, so no browser's Origin can match it: %v", settings.AllowedCrossOriginHosts)
	}
}
