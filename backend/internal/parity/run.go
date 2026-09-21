package parity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const requestTimeLimit = 60 * time.Second

// Service is one of the two services being compared, with the Keycloak that issues its
// tokens. Each service has its own, because the API changes people and sites: one shared
// realm would let the first service's writes decide what the second one sees.
type Service struct {
	// Name appears in the report, for example "java" or "go".
	Name string

	// BaseURL is where the API is served, including the context path.
	BaseURL string

	// KeycloakURL is where this service's Keycloak answers.
	KeycloakURL string
}

// Keycloak says how to sign in and who may be impersonated. The realm, the client and the
// passwords are the same on both sides; only the address differs, and that lives on the
// service.
type Keycloak struct {
	Realm            string
	ClientID         string
	PasswordsByLogin map[string]string

	// LookupLogin is the person the runner signs in as when it has to turn a name in a
	// scenario into an identifier. It has to be somebody who can see everything.
	LookupLogin string
}

// Outcome is the result of running one case against both services.
type Outcome struct {
	Case        Case
	Verdict     Verdict
	Differences []Difference
	Failure     error
}

// Agreed reports whether the case turned out as it should have: the two services said the
// same thing, or they differed exactly where the case said they would.
func (outcome Outcome) Agreed() bool {
	if outcome.Failure != nil {
		return false
	}

	if outcome.Case.ExpectDifference != "" {
		return outcome.Verdict == Different
	}

	return outcome.Verdict != Different
}

// Runner sends the cases to both services and compares the answers.
type Runner struct {
	Reference Service
	Candidate Service
	Keycloak  Keycloak

	client        *http.Client
	runStart      time.Time
	tokensByUser  map[string]string
	lookupsByHost map[string]*Lookup

	// sameThing pairs a value the candidate assigned with the one the reference assigned
	// for the same thing, under the member it was read from. Some identifiers cannot be
	// made to agree by construction — Keycloak invents one for every group and person it
	// creates, and Hibernate hands out SSH key identifiers from a pool kept in the Java
	// process's memory — so a remembered pair is recorded here and the candidate's
	// answers are read through it. Naming the member keeps the substitution honest: a
	// value is only read through a pair where it was learnt, never wherever it happens
	// to appear.
	sameThing map[memberValue]string
}

// tokenKey names one person's token at one service, because the two Keycloaks issue
// different tokens for the same login.
func tokenKey(service Service, login string) string {
	return service.Name + ":" + login
}

// NewRunner builds a runner for two services that share one Keycloak realm.
func NewRunner(reference Service, candidate Service, keycloak Keycloak) *Runner {
	return &Runner{
		Reference:     reference,
		Candidate:     candidate,
		Keycloak:      keycloak,
		client:        &http.Client{Timeout: requestTimeLimit},
		runStart:      time.Now(),
		tokensByUser:  map[string]string{},
		lookupsByHost: map[string]*Lookup{},
		sameThing:     map[memberValue]string{},
	}
}

// Run sends every case to both services, in order, and reports how the answers compare.
func (runner *Runner) Run(runContext context.Context, cases []Case) []Outcome {
	outcomes := make([]Outcome, 0, len(cases))

	for _, testCase := range cases {
		outcome := Outcome{Case: testCase}

		referenceAnswer, err := runner.send(runContext, runner.Reference, testCase)
		if err != nil {
			outcome.Failure = fmt.Errorf("asking %s: %w", runner.Reference.Name, err)
			outcomes = append(outcomes, outcome)
			continue
		}

		candidateAnswer, err := runner.send(runContext, runner.Candidate, testCase)
		if err != nil {
			outcome.Failure = fmt.Errorf("asking %s: %w", runner.Candidate.Name, err)
			outcomes = append(outcomes, outcome)
			continue
		}

		if err := runner.remember(runContext, testCase, referenceAnswer, candidateAnswer); err != nil {
			outcome.Failure = err
			outcomes = append(outcomes, outcome)
			continue
		}

		candidateAnswer.Body = runner.readThroughPairs(candidateAnswer.Body)
		outcome.Verdict, outcome.Differences = Compare(referenceAnswer, candidateAnswer)

		outcomes = append(outcomes, outcome)
	}

	return outcomes
}

func (runner *Runner) send(runContext context.Context, service Service, testCase Case) (Answer, error) {
	resolved, err := runner.resolveFor(runContext, service, testCase)
	if err != nil {
		return Answer{}, err
	}
	testCase = resolved

	body, contentType, err := requestBodyOf(testCase)
	if err != nil {
		return Answer{}, err
	}

	request, err := http.NewRequestWithContext(runContext, testCase.Method(),
		strings.TrimSuffix(service.BaseURL, "/")+testCase.RequestPath(), body)
	if err != nil {
		return Answer{}, err
	}

	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	for name, value := range testCase.Headers {
		request.Header.Set(name, value)
	}

	if testCase.Identity != "" {
		token, err := runner.tokenFor(runContext, service, testCase.Identity)
		if err != nil {
			return Answer{}, err
		}
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := runner.client.Do(request)
	if err != nil {
		return Answer{}, err
	}
	defer response.Body.Close()

	answered, err := io.ReadAll(response.Body)
	if err != nil {
		return Answer{}, err
	}

	headers := map[string]string{}
	for _, header := range ComparedHeaders {
		headers[header] = response.Header.Get(header)
	}

	return Answer{StatusCode: response.StatusCode, Headers: headers, Body: answered}, nil
}

func requestBodyOf(testCase Case) (io.Reader, string, error) {
	if testCase.RawBody != "" {
		return strings.NewReader(testCase.RawBody), "application/json", nil
	}
	if testCase.Body == nil {
		return nil, "", nil
	}

	encoded, err := json.Marshal(testCase.Body)
	if err != nil {
		return nil, "", fmt.Errorf("encoding the body of %q: %w", testCase.Name, err)
	}

	return bytes.NewReader(encoded), "application/json", nil
}

func (runner *Runner) tokenFor(runContext context.Context, service Service, login string) (string, error) {
	if token, alreadyFetched := runner.tokensByUser[tokenKey(service, login)]; alreadyFetched {
		return token, nil
	}

	password, known := runner.Keycloak.PasswordsByLogin[login]
	if !known {
		return "", fmt.Errorf("no password configured for %q", login)
	}

	form := url.Values{
		"grant_type": {"password"},
		"client_id":  {runner.Keycloak.ClientID},
		"username":   {login},
		"password":   {password},
	}

	tokenURL := fmt.Sprintf("%s/realms/%s/protocol/openid-connect/token",
		strings.TrimSuffix(service.KeycloakURL, "/"), runner.Keycloak.Realm)

	request, err := http.NewRequestWithContext(runContext, http.MethodPost, tokenURL,
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := runner.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("logging in as %q at %s: %w", login, service.Name, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("logging in as %q at %s: status %d", login, service.Name, response.StatusCode)
	}

	var issued struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&issued); err != nil {
		return "", fmt.Errorf("reading the token for %q: %w", login, err)
	}

	runner.tokensByUser[tokenKey(service, login)] = issued.AccessToken
	return issued.AccessToken, nil
}

// resolveFor replaces the placeholders of a case with the identifiers the given service
// uses, so that the same scenario reads the right rows on either side.
func (runner *Runner) resolveFor(runContext context.Context, service Service, testCase Case) (Case, error) {
	if !mentionsPlaceholder(testCase) {
		return testCase, nil
	}

	lookup, err := runner.lookupFor(runContext, service)
	if err != nil {
		return Case{}, err
	}

	resolvedPath, err := lookup.ResolveValues(runContext, testCase.Path)
	if err != nil {
		return Case{}, err
	}
	resolvedQuery, err := lookup.ResolveValues(runContext, testCase.Query)
	if err != nil {
		return Case{}, err
	}

	testCase.Path = resolvedPath
	testCase.Query = resolvedQuery

	if testCase.RawBody != "" {
		testCase.RawBody, err = lookup.Resolve(runContext, testCase.RawBody)
		if err != nil {
			return Case{}, err
		}
	}

	if testCase.Body != nil {
		testCase.Body, err = lookup.ResolveInBody(runContext, testCase.Body)
		if err != nil {
			return Case{}, err
		}
	}

	return testCase, nil
}

func (runner *Runner) remember(runContext context.Context, testCase Case,
	referenceAnswer Answer, candidateAnswer Answer) error {

	if err := runner.bindRemembered(runContext, runner.Reference, testCase, referenceAnswer); err != nil {
		return err
	}
	if err := runner.bindRemembered(runContext, runner.Candidate, testCase, candidateAnswer); err != nil {
		return err
	}

	referenceLookup, err := runner.lookupFor(runContext, runner.Reference)
	if err != nil {
		return err
	}
	candidateLookup, err := runner.lookupFor(runContext, runner.Candidate)
	if err != nil {
		return err
	}

	for name, path := range testCase.Remember {
		runner.pairUp(lastSegmentOf(path),
			referenceLookup.Remembered(name), candidateLookup.Remembered(name))
	}

	return nil
}

func (runner *Runner) lookupFor(runContext context.Context, service Service) (*Lookup, error) {
	if lookup, ready := runner.lookupsByHost[service.BaseURL]; ready {
		return lookup, nil
	}

	token, err := runner.tokenFor(runContext, service, runner.Keycloak.LookupLogin)
	if err != nil {
		return nil, err
	}

	lookup := NewLookup(service, token, runner.client, runner.runStart)
	runner.lookupsByHost[service.BaseURL] = lookup
	return lookup, nil
}

// bindRemembered stores the members of an answer that the case asked to remember, under
// the service that answered, so that a later case sends each service its own identifier.
func (runner *Runner) bindRemembered(runContext context.Context, service Service,
	testCase Case, answer Answer) error {

	if len(testCase.Remember) == 0 {
		return nil
	}

	lookup, err := runner.lookupFor(runContext, service)
	if err != nil {
		return err
	}

	var answered any
	if err := json.Unmarshal(answer.Body, &answered); err != nil {
		return fmt.Errorf("the case %q wanted to remember something, but %s answered %d with a body that is not JSON",
			testCase.Name, service.Name, answer.StatusCode)
	}

	for name, path := range testCase.Remember {
		value, found := valueAtPath(answered, path)
		if !found {
			return fmt.Errorf("the case %q wanted to remember %q from %q, which %s did not answer with",
				testCase.Name, name, path, service.Name)
		}
		lookup.Remember(name, plainText(value))
	}

	return nil
}

// PairedIdentifiers returns the values the two services assigned for the same things,
// as candidate value to reference value, for the ones that are unmistakable on sight.
// The database diff uses them: a row records a site by its Keycloak identifier, and the
// two realms cannot be made to agree on one, so those have to be read through the pairing
// as the responses are. Only identifiers of Keycloak's shape are returned, because a row
// is plain text with no member to key on and a short value could match by accident.
func (runner *Runner) PairedIdentifiers() map[string]string {
	paired := map[string]string{}

	for pair, referenceValue := range runner.sameThing {
		if unmistakable(pair.value) && unmistakable(referenceValue) {
			paired[pair.value] = referenceValue
		}
	}

	return paired
}

var keycloakIdentifier = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// memberValue is one value as it appeared under one member name.
type memberValue struct {
	member string
	value  string
}

// pairUp records that two values name the same thing, one on each side. A value long and
// distinctive enough that it could not appear anywhere else by accident — an identifier
// Keycloak invented, a signing secret — is also recorded without a member, because the
// same value turns up under other names: a secret is answered as clientSecret when a
// webhook is created and read back as secret in its logs.
func (runner *Runner) pairUp(member string, referenceValue string, candidateValue string) {
	if referenceValue == "" || candidateValue == "" || referenceValue == candidateValue {
		return
	}

	runner.sameThing[memberValue{member: member, value: candidateValue}] = referenceValue

	if unmistakable(referenceValue) && unmistakable(candidateValue) {
		runner.sameThing[memberValue{value: candidateValue}] = referenceValue
	}
}

// unmistakable reports whether a value is long and varied enough that finding it anywhere
// else in an answer means it is the same thing rather than a coincidence: an identifier
// Keycloak invented, or a generated secret of at least twenty characters that is plainly
// not a word.
func unmistakable(value string) bool {
	if keycloakIdentifier.MatchString(value) {
		return true
	}

	return len(value) >= 20 && strings.ContainsAny(value, "+/=")
}

// readThroughPairs rewrites the candidate's answer so that a value it assigned reads as
// the one the reference assigned for the same thing, under the member it was learnt from.
func (runner *Runner) readThroughPairs(body []byte) []byte {
	if len(runner.sameThing) == 0 {
		return body
	}

	var answered any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&answered); err != nil {
		return body
	}

	substituted, changed := runner.substitute("", answered)
	if !changed {
		return body
	}

	rewritten, err := json.Marshal(substituted)
	if err != nil {
		return body
	}

	return rewritten
}

func (runner *Runner) substitute(member string, value any) (any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		replaced := make(map[string]any, len(typed))
		changed := false
		for name, held := range typed {
			member, memberChanged := runner.substitute(name, held)
			replaced[name] = member
			changed = changed || memberChanged
		}
		return replaced, changed

	case []any:
		replaced := make([]any, 0, len(typed))
		changed := false
		for _, held := range typed {
			element, elementChanged := runner.substitute(member, held)
			replaced = append(replaced, element)
			changed = changed || elementChanged
		}
		return replaced, changed

	case string:
		if paired, found := runner.sameThing[memberValue{member: member, value: typed}]; found {
			return paired, true
		}
		if paired, found := runner.sameThing[memberValue{value: typed}]; found {
			return paired, true
		}
		return typed, false

	case json.Number:
		if paired, found := runner.sameThing[memberValue{member: member, value: typed.String()}]; found {
			return json.Number(paired), true
		}
		return typed, false

	default:
		return value, false
	}
}

// lastSegmentOf is the member a remembered path ends at, which is where its value may be
// read through a pair.
func lastSegmentOf(path string) string {
	segments := strings.Split(path, ".")
	return segments[len(segments)-1]
}

// valueAtPath walks a decoded answer along a dotted path. A segment is the name of a
// member, or the position of an element when the value is an array, so "0.id" is the
// identifier of the first element of a list.
func valueAtPath(value any, path string) (any, bool) {
	for _, segment := range strings.Split(path, ".") {
		switch holder := value.(type) {
		case map[string]any:
			member, present := holder[segment]
			if !present {
				return nil, false
			}
			value = member

		case []any:
			position, err := strconv.Atoi(segment)
			if err != nil || position < 0 || position >= len(holder) {
				return nil, false
			}
			value = holder[position]

		default:
			return nil, false
		}
	}

	return value, true
}

func plainText(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return fmt.Sprintf("%v", typed)
	}
}

func mentionsPlaceholder(testCase Case) bool {
	for _, value := range testCase.Path {
		if placeholderPattern.MatchString(value) {
			return true
		}
	}
	for _, value := range testCase.Query {
		if placeholderPattern.MatchString(value) {
			return true
		}
	}
	if placeholderPattern.MatchString(testCase.RawBody) {
		return true
	}
	if testCase.Body != nil {
		if encoded, err := json.Marshal(testCase.Body); err == nil {
			return placeholderPattern.Match(encoded)
		}
	}
	return false
}
