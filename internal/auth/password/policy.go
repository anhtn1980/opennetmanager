package password

import (
	_ "embed"
	"strings"
	"sync"
	"unicode/utf8"
)

// MinLength is the minimum password length in runes (SEC-002).
const MinLength = 12

// ProblemCode is the SPEC-005 problem code of a *PolicyError. Domain packages
// do not import the API layer, so handlers build the problem from the error:
// code ProblemCode and one errors[] entry per reason.
const ProblemCode = "password-policy"

// Reason is a machine-readable cause of a policy rejection.
type Reason string

// The rejection reasons.
const (
	ReasonInvalidEncoding  Reason = "invalid_encoding"  // not valid UTF-8
	ReasonTooShort         Reason = "too_short"         // fewer than MinLength runes
	ReasonCommonPassword   Reason = "common_password"   // on the bundled list
	ReasonContainsUsername Reason = "contains_username" // overlaps the username
	ReasonContainsEmail    Reason = "contains_email"    // overlaps the email address
)

var messages = map[Reason]string{
	ReasonInvalidEncoding:  "The password is not valid UTF-8 text.",
	ReasonTooShort:         "The password must have at least 12 characters.",
	ReasonCommonPassword:   "The password is on the list of common passwords.",
	ReasonContainsUsername: "The password must not overlap with the username.",
	ReasonContainsEmail:    "The password must not overlap with the email address.",
}

// Message is the fixed English text of a reason; it never quotes input.
func (r Reason) Message() string { return messages[r] }

// PolicyError lists every rule a password breaks. It holds no part of the
// password, username or email.
type PolicyError struct{ Reasons []Reason }

func (e *PolicyError) Error() string {
	s := make([]string, len(e.Reasons))
	for i, r := range e.Reasons {
		s[i] = string(r)
	}
	return "password: rejected by policy: " + strings.Join(s, ", ")
}

// Account is the identity a new password belongs to. Empty fields are skipped.
type Account struct {
	Username string
	Email    string
}

// minTerm is the shortest username or email local part that is looked for
// inside a password (the shortest username of the contract); shorter local
// parts would reject almost anything.
const minTerm = 3

// Check applies the password policy to a password being set. It returns nil or
// a *PolicyError. All comparisons ignore case. A password is rejected for
// overlapping an identity if it contains the username, the email address or its
// local part, or is itself a part of the username or email address.
func Check(password string, a Account) error {
	var reasons []Reason
	if !utf8.ValidString(password) {
		reasons = append(reasons, ReasonInvalidEncoding)
	}
	long := utf8.RuneCountInString(password) >= MinLength
	if !long {
		reasons = append(reasons, ReasonTooShort)
	}
	p := strings.ToLower(password)
	// Space around a listed password does not make it any harder to guess.
	if isCommon(strings.TrimSpace(p)) {
		reasons = append(reasons, ReasonCommonPassword)
	}
	overlaps := func(identity string, terms ...string) bool {
		if long && strings.Contains(identity, p) {
			return true
		}
		for _, t := range terms {
			if utf8.RuneCountInString(t) >= minTerm && strings.Contains(p, t) {
				return true
			}
		}
		return false
	}
	if u := strings.ToLower(a.Username); u != "" && overlaps(u, u) {
		reasons = append(reasons, ReasonContainsUsername)
	}
	if e := strings.ToLower(a.Email); e != "" {
		local := e
		if i := strings.LastIndexByte(e, '@'); i >= 0 {
			local = e[:i]
		}
		if overlaps(e, e, local) {
			reasons = append(reasons, ReasonContainsEmail)
		}
	}
	if reasons != nil {
		return &PolicyError{Reasons: reasons}
	}
	return nil
}

// commonList is described in COMMON_PASSWORDS.md.
//
//go:embed common_passwords.txt
var commonList string

var commonSet = sync.OnceValue(func() map[string]struct{} {
	set := map[string]struct{}{}
	for line := range strings.Lines(commonList) {
		set[strings.TrimRight(line, "\r\n")] = struct{}{}
	}
	return set
})

// isCommon expects a lower-case password.
func isCommon(p string) bool {
	_, ok := commonSet()[p]
	return ok
}
