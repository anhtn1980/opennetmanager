package httpx

// Code is a problem code of the contract (x-onm-problem-types, SPEC-005 §3.5).
type Code string

// The problem codes of the contract. A test keeps this list equal to the
// catalogue embedded in the OpenAPI document.
const (
	CodeInvalidRequest         Code = "invalid-request"
	CodeValidationFailed       Code = "validation-failed"
	CodeUnauthenticated        Code = "unauthenticated"
	CodePermissionDenied       Code = "permission-denied"
	CodeStepUpRequired         Code = "step-up-required"
	CodeStepUpNotAvailable     Code = "step-up-not-available"
	CodeCSRFCheckFailed        Code = "csrf-check-failed"
	CodeNotFound               Code = "not-found"
	CodeDeviceMerged           Code = "device-merged"
	CodeConflict               Code = "conflict"
	CodeUndoBlocked            Code = "undo-blocked"
	CodeDemoteBlocked          Code = "demote-blocked"
	CodeCandidateNotOpen       Code = "candidate-not-open"
	CodeIdempotencyKeyInUse    Code = "idempotency-key-in-use"
	CodeIdempotencyKeyMismatch Code = "idempotency-key-mismatch"
	CodePreconditionFailed     Code = "precondition-failed"
	CodePreconditionRequired   Code = "precondition-required"
	CodePayloadTooLarge        Code = "payload-too-large"
	CodeUnsupportedMediaType   Code = "unsupported-media-type"
	CodeScopeLimitExceeded     Code = "scope-limit-exceeded"
	CodeScopeRangeDenied       Code = "scope-range-denied"
	CodeAttestationRequired    Code = "attestation-required"
	CodeTargetOutOfScope       Code = "target-out-of-scope"
	CodeScopeDisabled          Code = "scope-disabled"
	CodeSetupCompleted         Code = "setup-completed"
	CodeSetupTokenInvalid      Code = "setup-token-invalid"
	CodeLoginFailed            Code = "login-failed"
	CodePasswordPolicy         Code = "password-policy"
	CodeLastAdmin              Code = "last-admin"
	CodeRateLimited            Code = "rate-limited"
	CodeJobNotCancellable      Code = "job-not-cancellable"
	CodeServiceUnavailable     Code = "service-unavailable"
	CodeInternalError          Code = "internal-error"
)

var allCodes = []Code{
	CodeInvalidRequest, CodeValidationFailed, CodeUnauthenticated, CodePermissionDenied,
	CodeStepUpRequired, CodeStepUpNotAvailable, CodeCSRFCheckFailed, CodeNotFound,
	CodeDeviceMerged, CodeConflict, CodeUndoBlocked, CodeDemoteBlocked, CodeCandidateNotOpen,
	CodeIdempotencyKeyInUse, CodeIdempotencyKeyMismatch, CodePreconditionFailed,
	CodePreconditionRequired, CodePayloadTooLarge, CodeUnsupportedMediaType,
	CodeScopeLimitExceeded, CodeScopeRangeDenied, CodeAttestationRequired,
	CodeTargetOutOfScope, CodeScopeDisabled, CodeSetupCompleted, CodeSetupTokenInvalid,
	CodeLoginFailed, CodePasswordPolicy, CodeLastAdmin, CodeRateLimited,
	CodeJobNotCancellable, CodeServiceUnavailable, CodeInternalError,
}
