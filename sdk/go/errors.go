package virtax

import (
	"errors"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/anypb"
)

// Class is the class of a failure: what kind of thing went wrong, in the
// API's own six classes.
type Class string

// The six failure classes.
const (
	ClassInvalid     Class = "invalid"
	ClassMissing     Class = "missing"
	ClassConflict    Class = "conflict"
	ClassExhausted   Class = "exhausted"
	ClassForbidden   Class = "forbidden"
	ClassUnavailable Class = "unavailable"
)

// Sentinels for the six classes, so errors.Is matches a failure by class.
var (
	ErrInvalid     = errors.New("virtax: invalid")
	ErrMissing     = errors.New("virtax: missing")
	ErrConflict    = errors.New("virtax: conflict")
	ErrExhausted   = errors.New("virtax: exhausted")
	ErrForbidden   = errors.New("virtax: forbidden")
	ErrUnavailable = errors.New("virtax: unavailable")
)

// Error is a failure from virtax, or one this SDK refuses before anything
// is sent. It carries the API's own code, words and fields. Code is such as
// "no-such-machine" and Op is such as "Machine.Create". Fields holds the
// failure's own fields, such as "machine". An API key never appears in it.
type Error struct {
	Class   Class
	Code    string
	Message string
	Op      string
	Fields  map[string]any
}

// Error says the failure in words: the operation, the code and virtax's own
// message.
func (e *Error) Error() string {
	parts := []string{"virtax"}
	if e.Op != "" {
		parts = append(parts, e.Op)
	}
	if e.Code != "" {
		parts = append(parts, e.Code)
	}
	text := strings.Join(parts, ": ")
	if e.Message != "" {
		text += ": " + e.Message
	}
	return text
}

// Unwrap returns the sentinel for the failure's class, so errors.Is works
// by class while errors.As gives the whole failure.
func (e *Error) Unwrap() error {
	switch e.Class {
	case ClassInvalid:
		return ErrInvalid
	case ClassMissing:
		return ErrMissing
	case ClassConflict:
		return ErrConflict
	case ClassExhausted:
		return ErrExhausted
	case ClassForbidden:
		return ErrForbidden
	default:
		return ErrUnavailable
	}
}

func invalid(op, code, format string, args ...any) *Error {
	return &Error{Class: ClassInvalid, Code: code, Op: op, Message: fmt.Sprintf(format, args...)}
}

var renamedCodes = map[string]string{
	"DiskHeld":   "disk-held-by-point",
	"Mismatch":   "devices-do-not-line-up",
	"NotDrained": "node-not-drained",
	"NoInit":     "no-init-inside",
	"NotWorker":  "not-a-worker",
	"Unneeded":   "unneeded-certificate",
}

func kebab(name string) string {
	var out []rune
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				out = append(out, '-')
			}
			r += 'a' - 'A'
		}
		out = append(out, r)
	}
	return string(out)
}

func classOf(code codes.Code) Class {
	switch code {
	case codes.InvalidArgument:
		return ClassInvalid
	case codes.NotFound:
		return ClassMissing
	case codes.FailedPrecondition:
		return ClassConflict
	case codes.ResourceExhausted:
		return ClassExhausted
	case codes.PermissionDenied:
		return ClassForbidden
	default:
		return ClassUnavailable
	}
}

// detailType is the full name of the first error detail, read from its type
// URL, so that a type this package has no code for still has its name.
func detailType(err error) string {
	detail := firstDetail(err)
	if detail == nil {
		return ""
	}
	return string(detail.MessageName())
}

func firstDetail(err error) *anypb.Any {
	st, ok := status.FromError(err)
	if !ok || len(st.Proto().GetDetails()) == 0 {
		return nil
	}
	return st.Proto().GetDetails()[0]
}

// detailFields are the fields of the first error detail. virtax passes on
// failures of its init under init's name; the control API declares the same
// messages in its inside service, which is where they are read from.
func detailFields(err error) map[string]any {
	detail := firstDetail(err)
	if detail == nil {
		return nil
	}
	name := detail.MessageName()
	if rest, ok := strings.CutPrefix(string(name), "virtax.init."); ok {
		name = protoreflect.FullName("virtax.control.inside." + rest)
	}
	kind, findErr := protoregistry.GlobalTypes.FindMessageByName(name)
	if findErr != nil {
		return nil
	}
	msg := kind.New()
	if proto.Unmarshal(detail.GetValue(), msg.Interface()) != nil {
		return nil
	}
	fields := map[string]any{}
	msg.Range(func(fd protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		fields[string(fd.Name())] = fieldValue(fd, value)
		return true
	})
	if len(fields) == 0 {
		return nil
	}
	return fields
}

func fieldValue(fd protoreflect.FieldDescriptor, value protoreflect.Value) any {
	if fd.IsMap() {
		out := map[string]any{}
		value.Map().Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
			out[k.String()] = v.Interface()
			return true
		})
		return out
	}
	if fd.IsList() {
		list := value.List()
		out := make([]any, list.Len())
		for i := range out {
			out[i] = list.Get(i).Interface()
		}
		return out
	}
	if fd.Kind() == protoreflect.EnumKind {
		if named := fd.Enum().Values().ByNumber(value.Enum()); named != nil {
			return string(named.Name())
		}
		return int32(value.Enum())
	}
	if fd.Kind() == protoreflect.MessageKind {
		out := map[string]any{}
		value.Message().Range(func(inner protoreflect.FieldDescriptor, v protoreflect.Value) bool {
			out[string(inner.Name())] = fieldValue(inner, v)
			return true
		})
		return out
	}
	return value.Interface()
}

// failure turns a gRPC error into an Error carrying the API's own code,
// words and fields. The API key is never included.
func failure(op string, err error) error {
	if err == nil {
		return nil
	}
	var own *Error
	if errors.As(err, &own) {
		return err
	}
	st, ok := status.FromError(err)
	if !ok {
		return &Error{Class: ClassUnavailable, Code: "api-unreachable", Op: op, Message: err.Error()}
	}
	out := &Error{Class: classOf(st.Code()), Op: op, Message: st.Message(), Fields: detailFields(err)}
	if full := detailType(err); full != "" {
		name := full[strings.LastIndex(full, ".")+1:]
		if renamed, ok := renamedCodes[name]; ok {
			out.Code = renamed
		} else {
			out.Code = kebab(name)
		}
	} else if st.Code() == codes.Unavailable {
		out.Code = "api-unreachable"
	} else {
		out.Code = kebab(st.Code().String())
	}
	return out
}

func codeOf(err error) string {
	var own *Error
	if errors.As(err, &own) {
		return own.Code
	}
	return ""
}
