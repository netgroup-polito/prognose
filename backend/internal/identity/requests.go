package identity

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const (
	usernameLimit = 50
	nameLimit     = 50
)

// acceptableEmail is what Java's @Email accepts, which is looser than the addresses that
// actually exist: something, an at sign, and something with no spaces.
var acceptableEmail = regexp.MustCompile(`^[^\s@]+@[^\s@]+$`)

// acceptableKey is the pattern SshKeyValidator applies, copied exactly. It accepts far
// more than a key: the body may be empty and the trailing group swallows anything.
// Reproducing it keeps the two services in step.
var acceptableKey = regexp.MustCompile(
	`^(ssh-rsa|ssh-ed25519|ecdsa-sha2-nistp256|ecdsa-sha2-nistp384|ecdsa-sha2-nistp521)\s+([A-Za-z0-9+/]{4})*([A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?\s*(.*)?$`)

// NewPersonRequest is somebody to create.
type NewPersonRequest struct {
	Username  *string  `json:"username"`
	FirstName *string  `json:"firstName"`
	LastName  *string  `json:"lastName"`
	Email     *string  `json:"email"`
	Password  *string  `json:"password"`
	Avatar    *string  `json:"avatar"`
	Roles     []string `json:"roles"`

	// The sites the new person joins: at least one, because a person in no site sees no
	// resources at all. Each must be a site the caller administers, or any site for a
	// global administrator.
	SiteIDs []string `json:"siteIds"`
}

// Validate returns the messages the Java bean validation produces for a new person.
func (wanted NewPersonRequest) Validate() wire.ValidationFailures {
	failures := wire.ValidationFailures{}

	requireText(failures, "username", wanted.Username, usernameLimit,
		"Username is required", "Username cannot exceed 50 characters")
	requireText(failures, "firstName", wanted.FirstName, nameLimit,
		"First name is required", "First name cannot exceed 50 characters")
	requireText(failures, "lastName", wanted.LastName, nameLimit,
		"Last name is required", "Last name cannot exceed 50 characters")

	switch {
	case wire.IsBlank(wanted.Email):
		failures["email"] = "Email is required"
	case !acceptableEmail.MatchString(*wanted.Email):
		failures["email"] = "Invalid email format"
	}

	if wire.IsBlank(wanted.Password) {
		failures["password"] = "Password is required"
	}
	if wanted.Roles == nil {
		failures["roles"] = "Roles are required"
	}
	if len(wanted.SiteIDs) == 0 {
		failures["siteIds"] = "At least one site is required"
	}

	return failures
}

// PersonChangesRequest is the parts of somebody an administrator asked to change. Every
// member is optional, and only the ones sent are written.
type PersonChangesRequest struct {
	Username  *string  `json:"username"`
	FirstName *string  `json:"firstName"`
	LastName  *string  `json:"lastName"`
	Email     *string  `json:"email"`
	Password  *string  `json:"password"`
	Avatar    *string  `json:"avatar"`
	Roles     []string `json:"roles"`

	// Every site the person should belong to afterwards; sites left out are left. Absent
	// means memberships are not changed. Only a global administrator may send it.
	SiteIDs []string `json:"siteIds"`
}

// Validate returns the messages the Java bean validation produces for a change. The update
// payloads carry only a format check on the address, because every member is optional.
func (wanted PersonChangesRequest) Validate() wire.ValidationFailures {
	failures := wire.ValidationFailures{}

	if wanted.Email != nil && !acceptableEmail.MatchString(*wanted.Email) {
		failures["email"] = "Invalid email format"
	}
	if wanted.SiteIDs != nil && len(wanted.SiteIDs) == 0 {
		failures["siteIds"] = "At least one site is required"
	}

	return failures
}

// KeyRequest is a public key somebody is saving.
type KeyRequest struct {
	Label     *string `json:"label"`
	PublicKey *string `json:"sshPublicKey"`
}

// Validate returns the message the Java bean validation produces for a key.
func (wanted KeyRequest) Validate() wire.ValidationFailures {
	failures := wire.ValidationFailures{}

	if wanted.PublicKey == nil {
		failures["sshPublicKey"] = "SSH public key is required"
	}

	return failures
}

// SiteRequest is a site to create.
type SiteRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

// formatKey trims a key and collapses the runs of whitespace inside it, as the Java
// validator does before checking it.
func formatKey(publicKey string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(publicKey)), " ")
}

// isAcceptableKey reports whether the Java validator would accept a key.
func isAcceptableKey(publicKey string) bool {
	trimmed := strings.TrimSpace(publicKey)
	return trimmed != "" && acceptableKey.MatchString(trimmed)
}

func requireText(failures wire.ValidationFailures, member string, value *string, limit int,
	whenMissing string, whenTooLong string) {

	switch {
	case wire.IsBlank(value):
		failures[member] = whenMissing
	case wire.TooLong(value, limit):
		failures[member] = whenTooLong
	}
}

// SiteAdministratorRoleName is the realm role that administers a site, built from its name
// the way the Java service builds it.
func SiteAdministratorRoleName(siteName string) string {
	return siteName + "_site_admin"
}

// generatedKeyLabel names a key the caller did not name, the way the Java service does:
// the word Key and the current time in milliseconds.
func (feature *Feature) generatedKeyLabel() string {
	return "Key " + strconv.FormatInt(time.Now().UnixMilli(), 10)
}
