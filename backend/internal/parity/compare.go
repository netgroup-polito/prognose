package parity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Verdict says how closely two answers to the same request agree.
type Verdict string

const (
	// Identical means the two answers are the same byte for byte.
	Identical Verdict = "identical"

	// SameExceptMemberOrder means the bodies carry the same data but write the members of
	// a JSON object in a different order. The order of members inside an object has no
	// meaning, so this counts as agreement.
	SameExceptMemberOrder Verdict = "same except member order"

	// SameExceptWrittenMoments means the bodies agree everywhere except in instants the two
	// services wrote from their own clocks. Two services cannot record the same millisecond,
	// so an instant is compared for being an instant rather than for its value.
	SameExceptWrittenMoments Verdict = "same except written moments"

	// Different means the answers disagree.
	Different Verdict = "different"
)

// ComparedHeaders are the response headers that are part of the contract. Others, such as
// Date or Content-Length, are left out because they differ for uninteresting reasons.
var ComparedHeaders = []string{"Content-Type", "WWW-Authenticate", "Allow"}

// Answer is one service's response to one request.
type Answer struct {
	StatusCode int
	Headers    map[string]string
	Body       []byte
}

// Difference describes one way two answers disagree.
type Difference struct {
	What      string
	Reference string
	Candidate string
}

// Compare reports how the candidate service's answer relates to the reference service's.
func Compare(reference Answer, candidate Answer) (Verdict, []Difference) {
	var differences []Difference

	if reference.StatusCode != candidate.StatusCode {
		differences = append(differences, Difference{
			What:      "status",
			Reference: fmt.Sprint(reference.StatusCode),
			Candidate: fmt.Sprint(candidate.StatusCode),
		})
	}

	for _, header := range ComparedHeaders {
		if reference.Headers[header] != candidate.Headers[header] {
			differences = append(differences, Difference{
				What:      "header " + header,
				Reference: quoteOrAbsent(reference.Headers[header]),
				Candidate: quoteOrAbsent(candidate.Headers[header]),
			})
		}
	}

	bodyVerdict, bodyDifference := compareBodies(reference.Body, candidate.Body)
	if bodyDifference != nil {
		differences = append(differences, *bodyDifference)
	}

	if len(differences) > 0 {
		return Different, differences
	}
	return bodyVerdict, nil
}

func compareBodies(reference []byte, candidate []byte) (Verdict, *Difference) {
	if bytes.Equal(reference, candidate) {
		return Identical, nil
	}

	referenceCanonical, referenceIsJSON := canonicalJSON(reference)
	candidateCanonical, candidateIsJSON := canonicalJSON(candidate)

	if referenceIsJSON && candidateIsJSON && referenceCanonical == candidateCanonical {
		return SameExceptMemberOrder, nil
	}

	referenceWithoutMoments, _ := canonicalJSONWithoutMoments(reference)
	candidateWithoutMoments, _ := canonicalJSONWithoutMoments(candidate)

	if referenceIsJSON && candidateIsJSON && referenceWithoutMoments == candidateWithoutMoments {
		return SameExceptWrittenMoments, nil
	}

	return Different, &Difference{
		What:      "body",
		Reference: string(reference),
		Candidate: string(candidate),
	}
}

// canonicalJSON rewrites a JSON document with the members of every object in alphabetical
// order, so that two documents differing only in member order come out the same. Numbers
// keep the text they were written with, so 1 and 1.0 stay different, and arrays keep
// their order, because in an array the order is data.
func canonicalJSON(document []byte) (string, bool) {
	return canonicalise(document, false)
}

// canonicalJSONWithoutMoments does the same, with every instant replaced by one marker, so
// that two answers differing only in when each service wrote a row come out the same. It
// is used only after an exact comparison has already failed, and the marker keeps the
// shape: an instant on one side and something else on the other is still a difference.
func canonicalJSONWithoutMoments(document []byte) (string, bool) {
	return canonicalise(document, true)
}

func canonicalise(document []byte, replaceMoments bool) (string, bool) {
	if len(bytes.TrimSpace(document)) == 0 {
		return "", false
	}

	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", false
	}

	var rendered strings.Builder
	if replaceMoments {
		writeCanonicalWithoutMoments(&rendered, value)
	} else {
		writeCanonical(&rendered, value)
	}
	return rendered.String(), true
}

// writtenMoment matches the instants these services write: an ISO-8601 date and time, with
// or without a fraction of a second, and with or without a zone.
// javaObjectAddress matches the identity hash Java writes when a class has no toString of
// its own. It is a memory address: it differs between two runs of the same service, so it
// is read past rather than compared.
var javaObjectAddress = regexp.MustCompile(`@[0-9a-f]{1,16}\b`)

var writtenMoment = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})?$`)

func writeCanonical(rendered *strings.Builder, value any) {
	writeCanonicalMember(rendered, "", value, false)
}

// unorderedMembers name the arrays whose order carries no meaning because the thing they
// describe is a set. Keycloak's realm roles are the only one: Java writes them in the
// order a java.util.HashSet happens to iterate, which is neither the order they were
// granted in nor any order a client could rely on.
var unorderedMembers = map[string]bool{"roles": true}

func writeCanonicalWithoutMoments(rendered *strings.Builder, value any) {
	writeCanonicalMember(rendered, "", value, true)
}

func writeCanonicalMember(rendered *strings.Builder, member string, value any, replaceMoments bool) {
	if text, isText := value.(string); isText && replaceMoments {
		if writtenMoment.MatchString(text) {
			rendered.WriteString(`"<an instant>"`)
			return
		}
		if javaObjectAddress.MatchString(text) {
			value = javaObjectAddress.ReplaceAllString(text, "@<an address>")
		}
		if held, isJSON := heldDocument(text); isJSON {
			// A member that holds a whole JSON document as text — a webhook log keeps the
			// body that was sent that way — is read as a document, so that an instant
			// inside it is treated like any other.
			rendered.WriteByte('"')
			var inner strings.Builder
			writeCanonicalMember(&inner, member, held, true)
			rendered.WriteString(strings.Trim(mustEncode(inner.String()), `"`))
			rendered.WriteByte('"')
			return
		}
	}

	switch typed := value.(type) {
	case map[string]any:
		names := make([]string, 0, len(typed))
		for name := range typed {
			names = append(names, name)
		}
		sort.Strings(names)

		rendered.WriteByte('{')
		for position, name := range names {
			if position > 0 {
				rendered.WriteByte(',')
			}
			writeCanonicalMember(rendered, "", name, false)
			rendered.WriteByte(':')
			writeCanonicalMember(rendered, name, typed[name], replaceMoments)
		}
		rendered.WriteByte('}')

	case []any:
		elements := typed
		if unorderedMembers[member] {
			elements = sortedElements(typed)
		}

		rendered.WriteByte('[')
		for position, element := range elements {
			if position > 0 {
				rendered.WriteByte(',')
			}
			writeCanonicalMember(rendered, member, element, replaceMoments)
		}
		rendered.WriteByte(']')

	case json.Number:
		rendered.WriteString(typed.String())

	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			rendered.WriteString("<unencodable>")
			return
		}
		rendered.Write(encoded)
	}
}

// heldDocument reads a text that is itself a JSON object or array.
func heldDocument(text string) (any, bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
		return nil, false
	}

	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()

	var held any
	if err := decoder.Decode(&held); err != nil {
		return nil, false
	}

	return held, true
}

func mustEncode(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(encoded)
}

// sortedElements puts the elements of an unordered array in a fixed order, so that two
// answers holding the same set come out the same.
func sortedElements(elements []any) []any {
	written := make([]string, 0, len(elements))
	for _, element := range elements {
		var one strings.Builder
		writeCanonicalMember(&one, "", element, false)
		written = append(written, one.String())
	}
	sort.Strings(written)

	sorted := make([]any, 0, len(elements))
	for _, one := range written {
		var decoded any
		if err := json.Unmarshal([]byte(one), &decoded); err != nil {
			return elements
		}
		sorted = append(sorted, decoded)
	}

	return sorted
}

func quoteOrAbsent(value string) string {
	if value == "" {
		return "absent"
	}
	return `"` + value + `"`
}
