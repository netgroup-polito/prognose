package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/netgroup-polito/prognose/backend/internal/parity"
)

const usage = `parity compares the Go service against the Java service it replaces.

  parity compare   send every case to both services and report the differences
  parity coverage  report the operations of the API description no case exercises

Settings:
  -java        base URL of the Java service, including /api
  -go          base URL of the Go service, including /api
  -spec        URL of the Java service's OpenAPI document
  -scenarios   directory holding the scenario files
  -keycloak    base URL of the Java service's Keycloak
  -go-keycloak base URL of the Go service's Keycloak, if it has its own
  -realm       Keycloak realm
  -client      Keycloak client used to log in
  -logins      comma separated login:password pairs the cases may use
  -quiet       report only the cases that disagree
  -lookup-as   the login used to turn names in scenarios into identifiers
  -java-db     connection string of the Java database, to diff what the run wrote
  -go-db       connection string of the Go database
`

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "parity: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		return fmt.Errorf("no command given")
	}

	command := os.Args[1]
	settings := flag.NewFlagSet(command, flag.ExitOnError)

	javaBaseURL := settings.String("java", "https://demo.prognose.ng.crownlabs.polito.it/api", "")
	goBaseURL := settings.String("go", "http://localhost:8099/api", "")
	specificationURL := settings.String("spec", "", "")
	scenarioDirectory := settings.String("scenarios", "parity/scenarios", "")
	keycloakBaseURL := settings.String("keycloak", "https://demo.prognose.ng.crownlabs.polito.it/auth", "")
	goKeycloakBaseURL := settings.String("go-keycloak", "", "")
	realm := settings.String("realm", "resource-management", "")
	client := settings.String("client", "resource-management-app", "")
	logins := settings.String("logins", "admin:demo1234,gverdi:demo1234,jsmith:demo1234", "")
	quiet := settings.Bool("quiet", false, "")
	lookupLogin := settings.String("lookup-as", "admin", "")
	javaDatabaseURL := settings.String("java-db", "", "")
	goDatabaseURL := settings.String("go-db", "", "")

	if err := settings.Parse(os.Args[2:]); err != nil {
		return err
	}

	if *goKeycloakBaseURL == "" {
		*goKeycloakBaseURL = *keycloakBaseURL
	}

	if *specificationURL == "" {
		*specificationURL = strings.TrimSuffix(*javaBaseURL, "/") + "/api-docs"
	}

	cases, err := parity.LoadCases(*scenarioDirectory)
	if err != nil {
		return err
	}

	switch command {
	case "coverage":
		return reportCoverage(*specificationURL, cases)
	case "compare":
		return compare(
			parity.Service{Name: "java", BaseURL: *javaBaseURL, KeycloakURL: *keycloakBaseURL},
			parity.Service{Name: "go", BaseURL: *goBaseURL, KeycloakURL: *goKeycloakBaseURL},
			*specificationURL, cases, parity.Keycloak{
				Realm:            *realm,
				ClientID:         *client,
				PasswordsByLogin: parseLogins(*logins),
				LookupLogin:      *lookupLogin,
			}, *quiet, *javaDatabaseURL, *goDatabaseURL)
	default:
		fmt.Print(usage)
		return fmt.Errorf("unknown command %q", command)
	}
}

func reportCoverage(specificationURL string, cases []parity.Case) error {
	operations, err := parity.FetchOperations(specificationURL)
	if err != nil {
		return err
	}

	uncovered := parity.UncoveredOperations(operations, cases)
	covered := len(operations) - len(uncovered)

	fmt.Printf("%d of %d operations have at least one case\n\n", covered, len(operations))

	if len(uncovered) > 0 {
		fmt.Println("not compared yet:")
		for _, operation := range uncovered {
			fmt.Printf("  %s\n", operation)
		}
		return fmt.Errorf("%d operation(s) are not compared", len(uncovered))
	}

	return nil
}

func compare(reference parity.Service, candidate parity.Service, specificationURL string,
	cases []parity.Case, keycloak parity.Keycloak, quiet bool,
	javaDatabaseURL string, goDatabaseURL string) error {

	runner := parity.NewRunner(reference, candidate, keycloak)

	outcomes := runner.Run(context.Background(), cases)

	agreeing := 0
	for _, outcome := range outcomes {
		expected := outcome.Case.ExpectDifference

		switch {
		case outcome.Failure != nil:
			fmt.Printf("ERROR     %s\n            %v\n", outcome.Case.Name, outcome.Failure)

		case expected != "" && outcome.Verdict != parity.Different:
			fmt.Printf("AGREED    %s\n            the case expects them to differ (%s), and they do not\n",
				outcome.Case.Name, expected)

		case expected != "":
			agreeing++
			if !quiet {
				fmt.Printf("ONPURPOSE %s\n            %s\n", outcome.Case.Name, expected)
			}

		case outcome.Verdict == parity.Different:
			fmt.Printf("DIFFERENT %s\n            %s\n", outcome.Case.Name, outcome.Case.Operation)
			for _, difference := range outcome.Differences {
				fmt.Printf("            %s\n              java: %s\n              go:   %s\n",
					difference.What, shorten(difference.Reference), shorten(difference.Candidate))
			}

		default:
			agreeing++
			if !quiet {
				fmt.Printf("%-9s %s\n", verdictLabel(outcome.Verdict), outcome.Case.Name)
			}
		}
	}

	fmt.Printf("\n%d of %d cases turned out as they should\n", agreeing, len(outcomes))

	operations, err := parity.FetchOperations(specificationURL)
	if err == nil {
		uncovered := parity.UncoveredOperations(operations, cases)
		fmt.Printf("%d of %d operations compared\n", len(operations)-len(uncovered), len(operations))
	}

	differingRows, err := reportDatabaseDifferences(javaDatabaseURL, goDatabaseURL,
		runner.PairedIdentifiers())
	if err != nil {
		return err
	}

	switch {
	case agreeing != len(outcomes) && differingRows > 0:
		return fmt.Errorf("%d case(s) disagree and %d row(s) differ",
			len(outcomes)-agreeing, differingRows)
	case agreeing != len(outcomes):
		return fmt.Errorf("%d case(s) disagree", len(outcomes)-agreeing)
	case differingRows > 0:
		return fmt.Errorf("%d row(s) differ between the two databases", differingRows)
	}

	return nil
}

// reportDatabaseDifferences compares what the run left in the two databases. Responses
// alone cannot show a missing audit row, a notification nobody sent, or a soft delete that
// did not happen, so a run that changes anything is only proved by this.
func reportDatabaseDifferences(javaDatabaseURL string, goDatabaseURL string,
	paired map[string]string) (int, error) {
	if javaDatabaseURL == "" || goDatabaseURL == "" {
		fmt.Println("databases not compared: pass -java-db and -go-db to compare what the run wrote")
		return 0, nil
	}

	differences, err := parity.CompareDatabases(context.Background(),
		javaDatabaseURL, goDatabaseURL, "java", "go", paired)
	if err != nil {
		return 0, err
	}

	if len(differences) == 0 {
		fmt.Printf("the %d compared tables are identical in both databases\n",
			len(parity.ComparedTables))
		return 0, nil
	}

	fmt.Printf("\n%d difference(s) between the two databases:\n", len(differences))
	for _, difference := range differences {
		fmt.Printf("  %-18s %s\n", difference.Table, difference.Description)
	}

	return len(differences), nil
}

func verdictLabel(verdict parity.Verdict) string {
	switch verdict {
	case parity.SameExceptMemberOrder:
		return "SAME*"
	case parity.SameExceptWrittenMoments:
		return "SAME~"
	default:
		return "SAME"
	}
}

func shorten(value string) string {
	const limit = 400
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "… (" + fmt.Sprint(len(value)) + " bytes)"
}

func parseLogins(configured string) map[string]string {
	passwords := map[string]string{}

	for _, pair := range strings.Split(configured, ",") {
		login, password, found := strings.Cut(strings.TrimSpace(pair), ":")
		if found {
			passwords[login] = password
		}
	}

	return passwords
}
