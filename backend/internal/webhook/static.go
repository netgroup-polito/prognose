package webhook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"
)

// StaticProvisioner is a provisioner named in PROVISIONERS_FILE rather than stored in
// webhook_configs. It is sent the same deliveries a stored webhook would be, signed the same
// way, and it may call back the same two endpoints.
type StaticProvisioner struct {
	// The number deliveries carry as webhookId, and the one a provisioner names when it calls
	// back. Chosen by whoever writes the file, and unrelated to the identifiers in the database.
	Identifier int64  `yaml:"id"`
	Name       string `yaml:"name"`
	URL        string `yaml:"url"`

	// The environment variable holding the signing secret, so the file itself can live in a
	// ConfigMap and the secret in a Secret.
	SecretVariable string `yaml:"secretVariable"`

	// Which events it is sent. Empty means every event, as ALL does for a stored webhook.
	EventTypes []string `yaml:"eventTypes"`

	// Which bookings it hears about, by the name of the resource's type and by site
	// identifier. Empty means no restriction.
	ResourceTypes []string `yaml:"resourceTypes"`
	Sites         []string `yaml:"sites"`

	secret string
}

// StaticProvisioners is the whole list, read once at startup.
type StaticProvisioners struct {
	listed []StaticProvisioner
}

type provisionersFile struct {
	Provisioners []StaticProvisioner `yaml:"provisioners"`
}

// LoadStaticProvisioners reads PROVISIONERS_FILE. Every mistake in it stops the service from
// starting, because the alternative is announcing bookings to the wrong place or to nobody.
func LoadStaticProvisioners(path string, secretOf func(string) string) (*StaticProvisioners, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("could not read PROVISIONERS_FILE: %w", err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(contents))
	decoder.KnownFields(true)

	var file provisionersFile
	if err := decoder.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("PROVISIONERS_FILE %s is not valid: %w", path, err)
	}

	var problems []error
	seen := map[int64]bool{}

	for index := range file.Provisioners {
		provisioner := &file.Provisioners[index]
		named := fmt.Sprintf("provisioner %d (%q)", index+1, provisioner.Name)

		if provisioner.Identifier <= 0 {
			problems = append(problems, fmt.Errorf("%s needs an id greater than zero", named))
		} else if seen[provisioner.Identifier] {
			problems = append(problems, fmt.Errorf("%s repeats id %d", named, provisioner.Identifier))
		}
		seen[provisioner.Identifier] = true

		if provisioner.Name == "" {
			problems = append(problems, fmt.Errorf("%s needs a name", named))
		}

		if address, err := url.Parse(provisioner.URL); err != nil ||
			(address.Scheme != "http" && address.Scheme != "https") || address.Host == "" {
			problems = append(problems, fmt.Errorf("%s needs an http or https url, not %q",
				named, provisioner.URL))
		}

		// Required, because a provisioner cannot tell a delivery from this service from anyone
		// else's without it, and a callback could not be checked at all.
		if provisioner.SecretVariable == "" {
			problems = append(problems, fmt.Errorf("%s needs secretVariable", named))
		} else if provisioner.secret = secretOf(provisioner.SecretVariable); provisioner.secret == "" {
			problems = append(problems, fmt.Errorf("%s: the environment variable %s is empty or unset",
				named, provisioner.SecretVariable))
		}

		for _, eventType := range provisioner.EventTypes {
			if !isKnownEventType(eventType) {
				problems = append(problems, fmt.Errorf("%s: %q is not an event type", named, eventType))
			}
		}
	}

	if len(problems) > 0 {
		return nil, fmt.Errorf("PROVISIONERS_FILE %s: %w", path, errors.Join(problems...))
	}

	return &StaticProvisioners{listed: file.Provisioners}, nil
}

// All returns every provisioner, in the order the file lists them.
func (static *StaticProvisioners) All() []StaticProvisioner {
	return slices.Clone(static.listed)
}

// Find returns the provisioner with this identifier.
func (static *StaticProvisioners) Find(identifier int64) (StaticProvisioner, bool) {
	for _, provisioner := range static.listed {
		if provisioner.Identifier == identifier {
			return provisioner, true
		}
	}
	return StaticProvisioner{}, false
}

// Serving returns the provisioners that should hear about this event on a resource of this
// type in this site.
func (static *StaticProvisioners) Serving(eventType string, resourceTypeName *string,
	siteID *string) []StaticProvisioner {

	var serving []StaticProvisioner
	for _, provisioner := range static.listed {
		if provisioner.wants(eventType) &&
			matchesOrUnrestricted(provisioner.ResourceTypes, resourceTypeName) &&
			matchesOrUnrestricted(provisioner.Sites, siteID) {
			serving = append(serving, provisioner)
		}
	}
	return serving
}

// SignatureHolds reports whether a callback was signed with the secret of the provisioner it
// names. It answers the same question Signatures does for stored webhooks.
func (static *StaticProvisioners) SignatureHolds(_ context.Context, webhookID string,
	signature string, payload string) bool {

	identifier, err := strconv.ParseInt(webhookID, 10, 64)
	if err != nil {
		return false
	}

	provisioner, found := static.Find(identifier)
	if !found {
		return false
	}

	return SignatureMatches(payload, provisioner.secret, signature)
}

// Secret is the key deliveries to this provisioner are signed with.
func (provisioner StaticProvisioner) Secret() string {
	return provisioner.secret
}

// Sees reports whether the provisioner hears about bookings in any of these sites. One with
// no site restriction hears about all of them.
func (provisioner StaticProvisioner) Sees(siteIDs []string) bool {
	if len(provisioner.Sites) == 0 {
		return true
	}
	for _, siteID := range siteIDs {
		if slices.Contains(provisioner.Sites, siteID) {
			return true
		}
	}
	return false
}

func (provisioner StaticProvisioner) wants(eventType string) bool {
	return len(provisioner.EventTypes) == 0 ||
		slices.Contains(provisioner.EventTypes, "ALL") ||
		slices.Contains(provisioner.EventTypes, eventType)
}

func matchesOrUnrestricted(allowed []string, value *string) bool {
	if len(allowed) == 0 {
		return true
	}
	return value != nil && slices.Contains(allowed, *value)
}
