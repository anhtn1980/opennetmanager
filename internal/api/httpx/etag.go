package httpx

import (
	"net/http"
	"strconv"
	"strings"
)

const (
	headerETag    = "ETag"
	headerIfMatch = "If-Match"
)

// VersionETag is the strong entity tag of a row version (SPEC-005 D12).
func VersionETag(version int64) string { return `"v` + strconv.FormatInt(version, 10) + `"` }

// SetETag puts the entity tag on a response.
func SetETag(h http.Header, etag string) { h.Set(headerETag, etag) }

// CheckIfMatch compares the If-Match header of a request with the current
// strong entity tag. The error is a *Problem: precondition-required without the
// header, precondition-failed when no listed tag equals current. Weak tags and
// "*" never match, so an update always names the version it read.
func CheckIfMatch(h http.Header, current string) error {
	values := h.Values(headerIfMatch)
	if strings.TrimSpace(strings.Join(values, "")) == "" {
		return &Problem{Code: CodePreconditionRequired}
	}
	for _, line := range values {
		for tag := range strings.SplitSeq(line, ",") {
			if tag = strings.TrimSpace(tag); tag == current && strings.HasPrefix(tag, `"`) {
				return nil
			}
		}
	}
	return &Problem{Code: CodePreconditionFailed}
}
