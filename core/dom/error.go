package dom

// Error is a DOM exception name. Wrap it with fmt.Errorf and %w for details.
type Error string

var _ error = Error("")

// Error returns the exception name as defined by WebIDL.
func (e Error) Error() string { return string(e) }

const (
	// IndexSizeError indicates an index or size outside the allowed range.
	IndexSizeError Error = "IndexSizeError"
	// HierarchyRequestError indicates an invalid tree relationship.
	HierarchyRequestError Error = "HierarchyRequestError"
	// WrongDocumentError indicates an object from another document.
	WrongDocumentError Error = "WrongDocumentError"
	// InvalidCharacterError indicates a forbidden character in a name or value.
	InvalidCharacterError Error = "InvalidCharacterError"
	// NoModificationAllowedError indicates an attempt to modify a read-only object.
	NoModificationAllowedError Error = "NoModificationAllowedError"
	// NotFoundError indicates that the requested object cannot be found.
	NotFoundError Error = "NotFoundError"
	// NotSupportedError indicates an unsupported operation.
	NotSupportedError Error = "NotSupportedError"
	// InUseAttributeError indicates an attribute already owned by another element.
	InUseAttributeError Error = "InUseAttributeError"
	// InvalidStateError indicates that the object is in the wrong state.
	InvalidStateError Error = "InvalidStateError"
	// SyntaxError indicates input that does not match the required syntax.
	SyntaxError Error = "SyntaxError"
	// InvalidModificationError indicates a disallowed change to an object.
	InvalidModificationError Error = "InvalidModificationError"
	// NamespaceError indicates an invalid namespace or prefix.
	NamespaceError Error = "NamespaceError"
	// InvalidAccessError indicates an operation or argument the object rejects.
	InvalidAccessError Error = "InvalidAccessError"
	// TypeMismatchError indicates an object of an unexpected type.
	TypeMismatchError Error = "TypeMismatchError"
	// SecurityError indicates a security policy violation.
	SecurityError Error = "SecurityError"
	// NetworkError indicates a failed network operation.
	NetworkError Error = "NetworkError"
	// AbortError is the default reason for an aborted operation.
	AbortError Error = "AbortError"
	// URLMismatchError indicates that a supplied URL does not match another URL.
	URLMismatchError Error = "URLMismatchError"
	// QuotaExceededError indicates that a resource limit was exceeded.
	QuotaExceededError Error = "QuotaExceededError"
	// TimeoutError indicates that the allotted time expired.
	TimeoutError Error = "TimeoutError"
	// InvalidNodeTypeError indicates an unsuitable node type.
	InvalidNodeTypeError Error = "InvalidNodeTypeError"
	// DataCloneError indicates that an object cannot be cloned.
	DataCloneError Error = "DataCloneError"
	// EncodingError indicates a failure to encode or decode data.
	EncodingError Error = "EncodingError"
	// NotReadableError indicates that a resource could not be read.
	NotReadableError Error = "NotReadableError"
	// UnknownError indicates an operation failed for an unspecified reason.
	UnknownError Error = "UnknownError"
	// ConstraintError indicates a constraint violation.
	ConstraintError Error = "ConstraintError"
	// DataError indicates data unsuitable for the operation.
	DataError Error = "DataError"
	// TransactionInactiveError indicates a request on an inactive transaction.
	TransactionInactiveError Error = "TransactionInactiveError"
	// ReadOnlyError indicates a write attempted in a read-only transaction.
	ReadOnlyError Error = "ReadOnlyError"
	// VersionError indicates an incompatible database version.
	VersionError Error = "VersionError"
	// OperationError indicates a failure specific to the requested operation.
	OperationError Error = "OperationError"
	// NotAllowedError indicates a denied request, such as missing permission.
	NotAllowedError Error = "NotAllowedError"
	// TypeError models WebIDL TypeError, not a DOMException.
	TypeError Error = "TypeError"
	// RangeError models WebIDL RangeError, not a DOMException. It reports a
	// numeric argument outside its allowed range.
	RangeError Error = "RangeError"
)
