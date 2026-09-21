package parity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var placeholderPattern = regexp.MustCompile(`\{\{\s*(\w+)\s+'([^']*)'\s*\}\}`)

// wholeValuePlaceholder matches a value that is nothing but a placeholder, which is what
// lets a resolved identifier keep its natural type in a JSON body.
var wholeValuePlaceholder = regexp.MustCompile(`^\{\{\s*\w+\s+'[^']*'\s*\}\}$`)

// Lookup turns a name into the identifier that one service uses for it. Two stacks hold
// the same data under different identifiers, so every case is resolved separately for each
// of them; writing identifiers into a scenario file instead would make the case pass
// vacuously anywhere else, by comparing one "not found" against another.
type Lookup struct {
	service      Service
	token        string
	client       *http.Client
	runStart     time.Time
	identifiers  map[string]string
	alreadyAsked map[string]bool
}

// NewLookup builds a lookup that reads from one service. The run start is shared by both
// lookups so that a moment placeholder produces the same instant on either side.
func NewLookup(service Service, token string, client *http.Client, runStart time.Time) *Lookup {
	return &Lookup{
		service:      service,
		token:        token,
		client:       client,
		runStart:     runStart,
		identifiers:  map[string]string{},
		alreadyAsked: map[string]bool{},
	}
}

// Remember binds a value under a name, so that a later case can refer to what this service
// answered with {{ remembered 'name' }}.
func (lookup *Lookup) Remember(name string, value string) {
	lookup.identifiers["remembered:"+name] = value
}

// Remembered returns what was bound under a name, or an empty text.
func (lookup *Lookup) Remembered(name string) string {
	return lookup.identifiers["remembered:"+name]
}

// Resolve replaces every placeholder in a text with the identifier this service uses.
// A placeholder names what to look for and by which name, for example
// {{ resource 'srv-gpu-01' }}, {{ site 'polito' }} or {{ user 'jsmith' }}.
func (lookup *Lookup) Resolve(runContext context.Context, text string) (string, error) {
	var failure error

	resolved := placeholderPattern.ReplaceAllStringFunc(text, func(placeholder string) string {
		parts := placeholderPattern.FindStringSubmatch(placeholder)
		kind, name := parts[1], parts[2]

		identifier, err := lookup.identifierOf(runContext, kind, name)
		if err != nil {
			failure = err
			return placeholder
		}
		return identifier
	})

	return resolved, failure
}

// ResolveInBody walks a decoded request body and resolves the placeholders in it. A value
// that is nothing but one placeholder keeps its natural type, so {{ resource 'x' }} is sent
// as the number 1 rather than the text "1"; anything else is resolved inside the text.
func (lookup *Lookup) ResolveInBody(runContext context.Context, value any) (any, error) {
	switch typed := value.(type) {
	case string:
		resolved, err := lookup.Resolve(runContext, typed)
		if err != nil {
			return nil, err
		}
		if wholeValuePlaceholder.MatchString(typed) {
			if number, err := strconv.ParseFloat(resolved, 64); err == nil {
				return number, nil
			}
		}
		return resolved, nil

	case map[string]any:
		resolved := make(map[string]any, len(typed))
		for name, member := range typed {
			replaced, err := lookup.ResolveInBody(runContext, member)
			if err != nil {
				return nil, err
			}
			resolved[name] = replaced
		}
		return resolved, nil

	case []any:
		resolved := make([]any, 0, len(typed))
		for _, member := range typed {
			replaced, err := lookup.ResolveInBody(runContext, member)
			if err != nil {
				return nil, err
			}
			resolved = append(resolved, replaced)
		}
		return resolved, nil

	default:
		return value, nil
	}
}

// ResolveValues resolves the placeholders in a map of parameters.
func (lookup *Lookup) ResolveValues(runContext context.Context, values map[string]string) (map[string]string, error) {
	if len(values) == 0 {
		return values, nil
	}

	resolved := make(map[string]string, len(values))
	for name, value := range values {
		replaced, err := lookup.Resolve(runContext, value)
		if err != nil {
			return nil, err
		}
		resolved[name] = replaced
	}

	return resolved, nil
}

func (lookup *Lookup) identifierOf(runContext context.Context, kind string, name string) (string, error) {
	if identifier, known := lookup.identifiers[kind+":"+name]; known {
		return identifier, nil
	}

	if kind == "moment" {
		return momentFrom(lookup.runStart, name)
	}

	if kind == "remembered" {
		return "", fmt.Errorf("a case refers to %q, which no earlier case remembered", name)
	}

	if !lookup.alreadyAsked[kind] {
		if err := lookup.gather(runContext, kind); err != nil {
			return "", err
		}
		lookup.alreadyAsked[kind] = true
	}

	identifier, known := lookup.identifiers[kind+":"+name]
	if !known {
		return "", fmt.Errorf("%s asked for the %s named %q, which it does not have",
			lookup.service.Name, kind, name)
	}

	return identifier, nil
}

func (lookup *Lookup) gather(runContext context.Context, kind string) error {
	path, nameMember, err := whereToLook(kind)
	if err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(runContext, http.MethodGet,
		strings.TrimSuffix(lookup.service.BaseURL, "/")+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+lookup.token)

	response, err := lookup.client.Do(request)
	if err != nil {
		return fmt.Errorf("asking %s for %s: %w", lookup.service.Name, kind, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("asking %s for %s: status %d", lookup.service.Name, kind, response.StatusCode)
	}

	var entries []map[string]any
	if err := json.NewDecoder(response.Body).Decode(&entries); err != nil {
		return fmt.Errorf("reading %s from %s: %w", kind, lookup.service.Name, err)
	}

	for _, entry := range entries {
		name, hasName := entry[nameMember].(string)
		if !hasName {
			continue
		}

		switch identifier := entry["id"].(type) {
		case string:
			lookup.identifiers[kind+":"+name] = identifier
		case float64:
			lookup.identifiers[kind+":"+name] = fmt.Sprintf("%.0f", identifier)
		}
	}

	return nil
}

// momentFrom turns an expression such as "+30d 09:00" into an instant that many days after
// the start of the run, at that time of day in UTC. Scenarios cannot name a fixed date
// because a booking has to be in the future every time the suite runs.
func momentFrom(runStart time.Time, expression string) (string, error) {
	parts := strings.Fields(expression)
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "+") || !strings.HasSuffix(parts[0], "d") {
		return "", fmt.Errorf("a case asks for the moment %q, which is not written as \"+30d 09:00\"", expression)
	}

	days, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(parts[0], "+"), "d"))
	if err != nil {
		return "", fmt.Errorf("a case asks for the moment %q, whose day count is not a number", expression)
	}

	timeOfDay, err := time.Parse("15:04", parts[1])
	if err != nil {
		return "", fmt.Errorf("a case asks for the moment %q, whose time of day is not readable", expression)
	}

	day := runStart.UTC().AddDate(0, 0, days)
	moment := time.Date(day.Year(), day.Month(), day.Day(),
		timeOfDay.Hour(), timeOfDay.Minute(), 0, 0, time.UTC)

	return moment.Format("2006-01-02T15:04:05.000Z"), nil
}

func whereToLook(kind string) (string, string, error) {
	switch kind {
	case "resource":
		return "/resources", "name", nil
	case "resourceType":
		return "/resource-types", "name", nil
	case "site":
		return "/sites", "name", nil
	case "user":
		return "/users", "username", nil
	case "webhook":
		return "/webhooks", "name", nil
	default:
		return "", "", fmt.Errorf("a scenario asks for %q, which is not something that can be looked up", kind)
	}
}
