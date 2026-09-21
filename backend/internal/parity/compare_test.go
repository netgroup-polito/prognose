package parity_test

import (
	"testing"

	"github.com/netgroup-polito/prognose/backend/internal/parity"
)

func answerWith(statusCode int, contentType string, body string) parity.Answer {
	return parity.Answer{
		StatusCode: statusCode,
		Headers:    map[string]string{"Content-Type": contentType},
		Body:       []byte(body),
	}
}

func TestTheSameBytesAreIdentical(t *testing.T) {
	answer := answerWith(200, "application/json", `{"id":1,"name":"Server"}`)

	verdict, differences := parity.Compare(answer, answer)

	if verdict != parity.Identical || differences != nil {
		t.Fatalf("got %s with %v", verdict, differences)
	}
}

func TestMemberOrderInsideAnObjectIsAccepted(t *testing.T) {
	java := answerWith(200, "application/json", `{"resourceId":"required","start":"required"}`)
	golang := answerWith(200, "application/json", `{"start":"required","resourceId":"required"}`)

	verdict, differences := parity.Compare(java, golang)

	if verdict != parity.SameExceptMemberOrder || differences != nil {
		t.Fatalf("got %s with %v", verdict, differences)
	}
}

func TestArrayOrderIsData(t *testing.T) {
	java := answerWith(200, "application/json", `[{"id":1},{"id":2}]`)
	golang := answerWith(200, "application/json", `[{"id":2},{"id":1}]`)

	verdict, _ := parity.Compare(java, golang)

	if verdict != parity.Different {
		t.Fatalf("got %s, want the order of an array to count as a difference", verdict)
	}
}

func TestAMissingMemberIsADifference(t *testing.T) {
	java := answerWith(200, "application/json", `{"id":1,"siteName":"polito"}`)
	golang := answerWith(200, "application/json", `{"id":1}`)

	verdict, differences := parity.Compare(java, golang)

	if verdict != parity.Different || len(differences) != 1 || differences[0].What != "body" {
		t.Fatalf("got %s with %v", verdict, differences)
	}
}

func TestANullMemberIsNotTheSameAsAnAbsentOne(t *testing.T) {
	java := answerWith(200, "application/json", `{"id":1,"parentId":null}`)
	golang := answerWith(200, "application/json", `{"id":1}`)

	verdict, _ := parity.Compare(java, golang)

	if verdict != parity.Different {
		t.Fatalf("got %s, want a null member to differ from an absent one", verdict)
	}
}

func TestHowANumberIsWrittenMatters(t *testing.T) {
	java := answerWith(200, "application/json", `{"total":1}`)
	golang := answerWith(200, "application/json", `{"total":1.0}`)

	verdict, _ := parity.Compare(java, golang)

	if verdict != parity.Different {
		t.Fatalf("got %s, want 1 and 1.0 to differ", verdict)
	}
}

func TestAStatusDifferenceIsReported(t *testing.T) {
	java := answerWith(403, "", "")
	golang := answerWith(404, "", "")

	verdict, differences := parity.Compare(java, golang)

	if verdict != parity.Different || len(differences) != 1 {
		t.Fatalf("got %s with %v", verdict, differences)
	}
	if differences[0].What != "status" || differences[0].Reference != "403" || differences[0].Candidate != "404" {
		t.Fatalf("got %+v", differences[0])
	}
}

func TestAContentTypeThatShouldBeAbsentIsReported(t *testing.T) {
	java := answerWith(404, "", "")
	golang := answerWith(404, "application/json", "")

	verdict, differences := parity.Compare(java, golang)

	if verdict != parity.Different || len(differences) != 1 {
		t.Fatalf("got %s with %v", verdict, differences)
	}
	if differences[0].Reference != "absent" {
		t.Fatalf("got %+v", differences[0])
	}
}

func TestEmptyBodiesAgree(t *testing.T) {
	verdict, differences := parity.Compare(answerWith(401, "", ""), answerWith(401, "", ""))

	if verdict != parity.Identical || differences != nil {
		t.Fatalf("got %s with %v", verdict, differences)
	}
}

func TestCoverageCountsOperationsFromTheDescription(t *testing.T) {
	document := []byte(`{"paths":{
		"/resource-types":{"get":{},"post":{}},
		"/resource-types/{id}":{"get":{},"delete":{}}
	}}`)

	operations, err := parity.ParseOperations(document)
	if err != nil {
		t.Fatalf("reading the description failed: %v", err)
	}
	if len(operations) != 4 {
		t.Fatalf("got %d operations, want 4", len(operations))
	}

	cases := []parity.Case{{Operation: "GET /resource-types"}, {Operation: "DELETE /resource-types/{id}"}}

	uncovered := parity.UncoveredOperations(operations, cases)
	if len(uncovered) != 2 {
		t.Fatalf("got %d uncovered, want 2: %v", len(uncovered), uncovered)
	}
	if uncovered[0].String() != "POST /resource-types" || uncovered[1].String() != "GET /resource-types/{id}" {
		t.Fatalf("got %v", uncovered)
	}
}

func TestACaseBuildsThePathItSends(t *testing.T) {
	testCase := parity.Case{
		Operation: "GET /resource-types/{id}",
		Path:      map[string]string{"id": "7"},
		Query:     map[string]string{"siteId": "polito", "page": "0"},
	}

	if testCase.Method() != "GET" {
		t.Fatalf("got method %q", testCase.Method())
	}
	if path := testCase.RequestPath(); path != "/resource-types/7?page=0&siteId=polito" {
		t.Fatalf("got path %q", path)
	}
}

// TestInstantsWrittenByEachServiceAreCompletedByShape covers the one relaxation the
// comparer makes: two services cannot write the same millisecond into an audit row, so an
// instant is compared for being an instant. Everything else about the answer still has to
// match, which the later cases check.
func TestInstantsWrittenByEachServiceAreComparedByShape(t *testing.T) {
	cases := []struct {
		name      string
		reference string
		candidate string
		expected  parity.Verdict
	}{
		{
			name:      "two instants a few milliseconds apart",
			reference: `{"timestamp":"2026-09-19T22:30:08.568Z","id":1}`,
			candidate: `{"timestamp":"2026-09-19T22:30:08.574Z","id":1}`,
			expected:  parity.SameExceptWrittenMoments,
		},
		{
			name:      "an instant against something that is not one",
			reference: `{"timestamp":"2026-09-19T22:30:08.568Z"}`,
			candidate: `{"timestamp":"whenever"}`,
			expected:  parity.Different,
		},
		{
			name:      "an instant against nothing at all",
			reference: `{"timestamp":"2026-09-19T22:30:08.568Z"}`,
			candidate: `{"timestamp":null}`,
			expected:  parity.Different,
		},
		{
			name:      "instants agree but something else does not",
			reference: `{"timestamp":"2026-09-19T22:30:08.568Z","id":1}`,
			candidate: `{"timestamp":"2026-09-19T22:30:08.574Z","id":2}`,
			expected:  parity.Different,
		},
		{
			name:      "the relaxation does not reach a plain string",
			reference: `{"title":"one"}`,
			candidate: `{"title":"two"}`,
			expected:  parity.Different,
		},
		{
			name:      "identical instants stay identical",
			reference: `{"timestamp":"2026-09-19T22:30:08.568Z"}`,
			candidate: `{"timestamp":"2026-09-19T22:30:08.568Z"}`,
			expected:  parity.Identical,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			verdict, _ := parity.Compare(
				parity.Answer{StatusCode: 200, Body: []byte(testCase.reference)},
				parity.Answer{StatusCode: 200, Body: []byte(testCase.candidate)},
			)

			if verdict != testCase.expected {
				t.Errorf("want %q, got %q", testCase.expected, verdict)
			}
		})
	}
}

// TestRoleSetsAreComparedWithoutOrder covers the one array whose order is ignored. Java
// writes realm roles in java.util.HashSet order, which is neither the order they were
// granted in nor anything a client could rely on; every other array keeps its order,
// because in an array the order is usually the data.
func TestRoleSetsAreComparedWithoutOrder(t *testing.T) {
	cases := []struct {
		name      string
		reference string
		candidate string
		expected  parity.Verdict
	}{
		{
			name:      "the same roles in another order",
			reference: `{"roles":["a_site_admin","global_admin","user"]}`,
			candidate: `{"roles":["global_admin","user","a_site_admin"]}`,
			expected:  parity.SameExceptMemberOrder,
		},
		{
			name:      "a role one side does not have",
			reference: `{"roles":["global_admin","user"]}`,
			candidate: `{"roles":["global_admin","user","extra"]}`,
			expected:  parity.Different,
		},
		{
			name:      "a role spelt differently",
			reference: `{"roles":["global_admin"]}`,
			candidate: `{"roles":["GLOBAL_ADMIN"]}`,
			expected:  parity.Different,
		},
		{
			name:      "any other array keeps its order",
			reference: `{"subResourceIds":[1,2,3]}`,
			candidate: `{"subResourceIds":[3,2,1]}`,
			expected:  parity.Different,
		},
		{
			name:      "a list of bookings keeps its order",
			reference: `[{"id":1},{"id":2}]`,
			candidate: `[{"id":2},{"id":1}]`,
			expected:  parity.Different,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			verdict, _ := parity.Compare(
				parity.Answer{StatusCode: 200, Body: []byte(testCase.reference)},
				parity.Answer{StatusCode: 200, Body: []byte(testCase.candidate)},
			)

			if verdict != testCase.expected {
				t.Errorf("want %q, got %q", testCase.expected, verdict)
			}
		})
	}
}

// TestADocumentHeldAsTextIsReadAsADocument covers the webhook log, which keeps the body it
// sent as a string. The instants inside it were written by each service's own clock, so it
// has to be read as a document rather than compared letter by letter.
func TestADocumentHeldAsTextIsReadAsADocument(t *testing.T) {
	reference := `{"payload":"{\"eventType\":\"ALL\",\"timestamp\":\"2026-09-19T23:37:16.941891707Z\"}"}`
	candidate := `{"payload":"{\"eventType\":\"ALL\",\"timestamp\":\"2026-09-19T23:37:17.208Z\"}"}`

	verdict, _ := parity.Compare(
		parity.Answer{StatusCode: 200, Body: []byte(reference)},
		parity.Answer{StatusCode: 200, Body: []byte(candidate)},
	)
	if verdict != parity.SameExceptWrittenMoments {
		t.Errorf("two payloads differing only in when they were written should agree, got %q", verdict)
	}

	different := `{"payload":"{\"eventType\":\"EVENT_CREATED\",\"timestamp\":\"2026-09-19T23:37:17.208Z\"}"}`

	verdict, _ = parity.Compare(
		parity.Answer{StatusCode: 200, Body: []byte(reference)},
		parity.Answer{StatusCode: 200, Body: []byte(different)},
	)
	if verdict != parity.Different {
		t.Errorf("two payloads carrying different events should differ, got %q", verdict)
	}
}
