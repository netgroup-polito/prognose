package parity

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Case is one request sent to both services and compared.
type Case struct {
	// Name says what the case checks, and appears in the report.
	Name string `yaml:"name"`

	// Operation is the method and the path template of the endpoint, for example
	// "GET /resource-types/{id}". The path template is what ties a case to the OpenAPI
	// document, so that coverage can be counted.
	Operation string `yaml:"operation"`

	// Identity names the person the request is sent as. An empty identity sends no token.
	Identity string `yaml:"identity"`

	// Path fills the placeholders of the operation's path template.
	Path map[string]string `yaml:"path"`

	// Query is added to the request as query parameters.
	Query map[string]string `yaml:"query"`

	// Body is sent as JSON for the methods that carry one.
	Body any `yaml:"body"`

	// RawBody is sent as it is, for checking how malformed input is answered.
	RawBody string `yaml:"rawBody"`

	// Headers are sent with the request, for the endpoints a receiver calls with a
	// signature rather than a token.
	Headers map[string]string `yaml:"headers"`

	// ExpectDifference says that the two services are meant to disagree here, and why.
	// A case that declares one and then agrees is reported too, so that a divergence
	// which has since been closed cannot sit here unnoticed.
	ExpectDifference string `yaml:"expectDifference"`

	// Remember binds members of the answer to names that later cases can use, for example
	// {createdBooking: id}. The binding is kept separately for each service, because two
	// databases hand out different identifiers for the same sequence of writes.
	Remember map[string]string `yaml:"remember"`
}

// Method returns the HTTP method of the case.
func (testCase Case) Method() string {
	method, _, _ := strings.Cut(testCase.Operation, " ")
	return strings.ToUpper(method)
}

// PathTemplate returns the path template of the case, placeholders included.
func (testCase Case) PathTemplate() string {
	_, template, found := strings.Cut(testCase.Operation, " ")
	if !found {
		return ""
	}
	return strings.TrimSpace(template)
}

// RequestPath returns the path to send, with the placeholders filled in and the query
// appended.
func (testCase Case) RequestPath() string {
	path := testCase.PathTemplate()
	for name, value := range testCase.Path {
		path = strings.ReplaceAll(path, "{"+name+"}", value)
	}

	if len(testCase.Query) == 0 {
		return path
	}

	names := make([]string, 0, len(testCase.Query))
	for name := range testCase.Query {
		names = append(names, name)
	}
	sort.Strings(names)

	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+url.QueryEscape(testCase.Query[name]))
	}

	return path + "?" + strings.Join(parts, "&")
}

// LoadCases reads every scenario file in a directory, in file name order, so that the
// cases run in the same sequence on both services.
func LoadCases(directory string) ([]Case, error) {
	fileNames, err := filepath.Glob(filepath.Join(directory, "*.yaml"))
	if err != nil {
		return nil, fmt.Errorf("looking for scenario files: %w", err)
	}
	sort.Strings(fileNames)

	var cases []Case
	for _, fileName := range fileNames {
		content, err := os.ReadFile(fileName)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", fileName, err)
		}

		var casesInFile []Case
		if err := yaml.Unmarshal(content, &casesInFile); err != nil {
			return nil, fmt.Errorf("reading %s: %w", fileName, err)
		}

		for _, testCase := range casesInFile {
			if testCase.Operation == "" {
				return nil, fmt.Errorf("%s: the case %q names no operation", fileName, testCase.Name)
			}
		}

		cases = append(cases, casesInFile...)
	}

	return cases, nil
}
