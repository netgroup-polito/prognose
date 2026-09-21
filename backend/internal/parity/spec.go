package parity

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

var describedMethods = []string{"get", "post", "put", "patch", "delete"}

// Operation is one endpoint of the API, as the OpenAPI document describes it.
type Operation struct {
	Method       string
	PathTemplate string
}

// String renders the operation the way a scenario file names it.
func (operation Operation) String() string {
	return operation.Method + " " + operation.PathTemplate
}

// FetchOperations reads the OpenAPI document the Java service publishes and returns every
// operation in it. The document is the reference for coverage: a case has to exist for
// each of these, so an endpoint that exists in Java and is not compared cannot go
// unnoticed.
func FetchOperations(specificationURL string) ([]Operation, error) {
	client := &http.Client{Timeout: 30 * time.Second}

	response, err := client.Get(specificationURL)
	if err != nil {
		return nil, fmt.Errorf("fetching the API description from %s: %w", specificationURL, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching the API description from %s: status %d",
			specificationURL, response.StatusCode)
	}

	document, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("reading the API description: %w", err)
	}

	return ParseOperations(document)
}

// ParseOperations lists the operations described by an OpenAPI document.
func ParseOperations(document []byte) ([]Operation, error) {
	var specification struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(document, &specification); err != nil {
		return nil, fmt.Errorf("reading the API description: %w", err)
	}

	var operations []Operation
	for pathTemplate, methods := range specification.Paths {
		for _, method := range describedMethods {
			if _, described := methods[method]; described {
				operations = append(operations, Operation{
					Method:       strings.ToUpper(method),
					PathTemplate: pathTemplate,
				})
			}
		}
	}

	sort.Slice(operations, func(first int, second int) bool {
		if operations[first].PathTemplate != operations[second].PathTemplate {
			return operations[first].PathTemplate < operations[second].PathTemplate
		}
		return operations[first].Method < operations[second].Method
	})

	return operations, nil
}

// UncoveredOperations lists the operations no case exercises.
func UncoveredOperations(operations []Operation, cases []Case) []Operation {
	covered := map[string]bool{}
	for _, testCase := range cases {
		covered[testCase.Method()+" "+testCase.PathTemplate()] = true
	}

	var uncovered []Operation
	for _, operation := range operations {
		if !covered[operation.String()] {
			uncovered = append(uncovered, operation)
		}
	}

	return uncovered
}
