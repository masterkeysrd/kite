package dom

import (
	"errors"
	"fmt"
	"testing"
)

func TestError(t *testing.T) {
	for kind, name := range map[Error]string{
		IndexSizeError:             "IndexSizeError",
		HierarchyRequestError:      "HierarchyRequestError",
		WrongDocumentError:         "WrongDocumentError",
		InvalidCharacterError:      "InvalidCharacterError",
		NoModificationAllowedError: "NoModificationAllowedError",
		NotFoundError:              "NotFoundError",
		NotSupportedError:          "NotSupportedError",
		InUseAttributeError:        "InUseAttributeError",
		InvalidStateError:          "InvalidStateError",
		SyntaxError:                "SyntaxError",
		InvalidModificationError:   "InvalidModificationError",
		NamespaceError:             "NamespaceError",
		InvalidAccessError:         "InvalidAccessError",
		TypeMismatchError:          "TypeMismatchError",
		SecurityError:              "SecurityError",
		NetworkError:               "NetworkError",
		AbortError:                 "AbortError",
		URLMismatchError:           "URLMismatchError",
		QuotaExceededError:         "QuotaExceededError",
		TimeoutError:               "TimeoutError",
		InvalidNodeTypeError:       "InvalidNodeTypeError",
		DataCloneError:             "DataCloneError",
		EncodingError:              "EncodingError",
		NotReadableError:           "NotReadableError",
		UnknownError:               "UnknownError",
		ConstraintError:            "ConstraintError",
		DataError:                  "DataError",
		TransactionInactiveError:   "TransactionInactiveError",
		ReadOnlyError:              "ReadOnlyError",
		VersionError:               "VersionError",
		OperationError:             "OperationError",
		NotAllowedError:            "NotAllowedError",
		TypeError:                  "TypeError",
		RangeError:                 "RangeError",
	} {
		t.Run(name, func(t *testing.T) {
			wrapped := fmt.Errorf("%w: detail", kind)
			var got Error
			if !errors.As(wrapped, &got) || got != kind || !errors.Is(wrapped, kind) {
				t.Fatalf("could not unwrap %v as %v", wrapped, kind)
			}
			if errors.Is(wrapped, Error("Other")) || errors.Is(wrapped, errors.New(name)) {
				t.Error("matched an unrelated error")
			}
			if kind.Error() != name || wrapped.Error() != name+": detail" {
				t.Errorf("unexpected formatting: %q, %q", kind, wrapped)
			}
		})
	}
}
