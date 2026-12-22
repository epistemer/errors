package errors_test

import (
	"context"
	"database/sql"
	stderrors "errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/epistemer/errors"
	"github.com/epistemer/i18n"
)

// M1.1: the standard library's API behaves as the standard library's.
func TestStandardAPI(t *testing.T) {
	if errors.ErrUnsupported != stderrors.ErrUnsupported {
		t.Error("ErrUnsupported isn't the standard library's")
	}
	e := errors.New("boom")
	if e.Error() != "boom" || e == errors.New("boom") {
		t.Error("New must return a distinct error with its text")
	}
	w := fmt.Errorf("ctx: %w", fs.ErrNotExist)
	if !errors.Is(w, fs.ErrNotExist) || errors.Is(w, fs.ErrExist) {
		t.Error("Is")
	}
	if errors.Unwrap(w) != fs.ErrNotExist || errors.Unwrap(e) != nil {
		t.Error("Unwrap")
	}
	pe := &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist}
	var target *fs.PathError
	if !errors.As(fmt.Errorf("a: %w", pe), &target) || target != pe {
		t.Error("As")
	}
	if got, ok := errors.AsType[*fs.PathError](fmt.Errorf("a: %w", pe)); !ok || got != pe {
		t.Error("AsType")
	}
	if _, ok := errors.AsType[*fs.PathError](e); ok {
		t.Error("AsType found what isn't there")
	}
	j := errors.Join(e, nil, fs.ErrNotExist)
	if j.Error() != stderrors.Join(e, fs.ErrNotExist).Error() || !errors.Is(j, fs.ErrNotExist) {
		t.Error("Join")
	}
	if errors.Join() != nil || errors.Join(nil) != nil {
		t.Error("Join of nothing must be nil")
	}
}

// M1.2: every kind's name and status, and the zero Kind.
func TestKinds(t *testing.T) {
	tests := []struct {
		k      errors.Kind
		name   string
		status int
	}{
		{0, "unspecified", 500},
		{errors.Internal, "internal", 500},
		{errors.Invalid, "invalid", 400},
		{errors.Unauthenticated, "unauthenticated", 401},
		{errors.Forbidden, "forbidden", 403},
		{errors.NotFound, "not_found", 404},
		{errors.Conflict, "conflict", 409},
		{errors.RateLimited, "rate_limited", 429},
		{errors.Unavailable, "unavailable", 503},
	}
	for _, tt := range tests {
		if tt.k.String() != tt.name || tt.k.Status() != tt.status {
			t.Errorf("Kind %d = %q %d, want %q %d", tt.k, tt.k.String(), tt.k.Status(), tt.name, tt.status)
		}
	}
	if k := errors.Kind(99); k.String() != "Kind(99)" || k.Status() != 500 {
		t.Errorf("Kind(99) = %q %d", k.String(), k.Status())
	}
	var _ errors.Option = errors.NotFound
}

// M1.4: Error() stays the code's text with an Arabic edit and an English
// edit in the store.
func TestErrorIgnoresEdits(t *testing.T) {
	ar, en := contexts(t)
	tests := []struct {
		err  error
		want string
	}{
		{ErrOrderNotFound, "order not found"},
		{ErrOrderNotSaved.Wrap(ErrOrderNotFound), "the order couldn't be saved: order not found"},
		{ErrRequired.With(L10nName), "Name is required"},
		{ErrCheckoutFailed.With(ErrPaymentDeclined.With(ErrLowBalance)), "checkout failed: payment declined: insufficient balance"},
	}
	for _, tt := range tests {
		if got := tt.err.Error(); got != tt.want {
			t.Errorf("Error() = %q, want %q", got, tt.want)
		}
	}
	// The edits are there: people see them.
	if errors.T(en, ErrOrderNotFound) != edited || errors.T(ar, ErrOrderNotFound) != arabic(ErrOrderNotFound) {
		t.Error("the edits aren't in the store")
	}
}

var (
	ErrThree            = errors.Key3[int, i18n.Ter, error]("errors.test.three", "row %d, %s: %s")
	ErrDup              = errors.Key("errors.test.dup", "duplicate", errors.Conflict)
	ErrInheritKindFrame = errors.Key1[error]("errors.test.inherit_kind_frame", "x: %s")
	ErrOwnKindFrame     = errors.Key1[error]("errors.test.own_kind_frame", "x: %s", errors.NotFound)
)

type stringKindErr struct {
	msg  string
	kind string
}

func (e stringKindErr) Error() string                    { return e.msg }
func (e stringKindErr) T(context.Context, ...any) string { return e.msg }
func (e stringKindErr) Kind() string                     { return e.kind }

type ptrErr struct{}

func (*ptrErr) Error() string { return "ptr" }

type ptrTer struct{}

func (*ptrTer) Error() string                    { return "ptr" }
func (*ptrTer) T(context.Context, ...any) string { return "never" }

// Review 0001's changes to the interface (§10).
func TestReviewChanges(t *testing.T) {
	ar, _ := contexts(t)
	unknown := arabic(errors.Unknown)

	t.Run("a bare Def1-Def3 isn't public", func(t *testing.T) {
		if _, ok := any(ErrTooHigh).(i18n.Ter); ok {
			t.Fatal("Def2 is an i18n.Ter")
		}
		for _, err := range []error{ErrTooHigh, ErrRequired, ErrThree, fmt.Errorf("x: %w", ErrCheckoutFailed)} {
			if got := errors.T(ar, err); got != unknown {
				t.Errorf("T(%v) = %q, want Unknown", err, got)
			}
			if got := errors.KindOf(err); got != errors.Internal {
				t.Errorf("KindOf(%v) = %v", err, got)
			}
		}
		if got := ErrTooHigh.Error(); got != "%s must be at most %d" {
			t.Errorf("logs see %q, want the verbs", got)
		}
	})

	t.Run("typed T", func(t *testing.T) {
		if got := ErrTooHigh.T(ar, L10nAmount, 3); got != arabic(ErrTooHigh, arabic(L10nAmount), 3) {
			t.Errorf("Def2.T = %q", got)
		}
		if got := ErrPaymentDeclined.T(ar, ErrLowBalance); got != arabic(ErrPaymentDeclined, arabic(ErrLowBalance)) {
			t.Errorf("Def1.T = %q", got)
		}
	})

	t.Run("Key3", func(t *testing.T) {
		err := ErrThree.Wrap(sql.ErrConnDone, 4, L10nAmount, ErrDup)
		if got, want := err.Error(), "row 4, Amount: duplicate: sql: connection is already closed"; got != want {
			t.Errorf("Error() = %q, want %q", got, want)
		}
		if got, want := errors.T(ar, err), fmt.Sprintf(ErrThree.Error(), 4, arabic(L10nAmount), ErrDup.Error()); got != want {
			t.Errorf("T = %q, want %q", got, want)
		}
		if errors.KindOf(err) != errors.Conflict || !errors.Is(err, ErrThree) || !errors.Is(err, ErrDup) || !errors.Is(err, sql.ErrConnDone) {
			t.Error("kind or identity")
		}
	})

	t.Run("nil and nil pointers", func(t *testing.T) {
		var p *ptrErr
		var pt *ptrTer
		for _, e := range []error{nil, p, pt} {
			err := ErrPaymentDeclined.With(e)
			if got := errors.T(ar, err); got != arabic(ErrPaymentDeclined, unknown) {
				t.Errorf("With(%#v): T = %q", e, got)
			}
			_ = err.Error()
			if errors.KindOf(err) != errors.Internal || errors.Is(err, ErrLowBalance) {
				t.Errorf("With(%#v): kind or identity", e)
			}
			if got := ErrOrderNotSaved.Wrap(e); got != error(ErrOrderNotSaved) {
				t.Errorf("Wrap(%#v) = %v, want the declaration", e, got)
			}
			if errors.Public(e) != nil || errors.T(ar, e) != "" {
				t.Errorf("Public(%#v) must be nil", e)
			}
		}
		if got := ErrRequired.With(nil); errors.T(ar, got) != arabic(ErrRequired, "") {
			t.Errorf("a nil label: T = %q", errors.T(ar, got))
		}
	})

	t.Run("Unwrap of an occurrence", func(t *testing.T) {
		if errors.Unwrap(ErrOrderNotSaved.Wrap(sql.ErrConnDone)) != nil {
			t.Error("an occurrence has several causes; Unwrap must be nil")
		}
	})
}

type user struct{}

var (
	ErrUserMissing = errors.Key1[*user]("errors.test.user", "missing user %v")
	ErrAnyArg      = errors.Key1[any]("errors.test.any", "value %v")
	ErrTwoErrs     = errors.Key2[error, error]("errors.test.two", "%s, %s")
	ErrPercent     = errors.Key("errors.test.percent", "100% done")
)

// Review 0002's findings: nils by declared type, and rules §7 doesn't reach.
func TestRules(t *testing.T) {
	ar, _ := contexts(t)

	t.Run("nil pointers by declared type", func(t *testing.T) {
		if got := errors.T(ar, ErrUserMissing.With(nil)); got != "missing user " {
			t.Errorf("nil *user: T = %q", got)
		}
		if got := errors.T(ar, ErrAnyArg.With((*fs.PathError)(nil))); got != "value " {
			t.Errorf("nil error in an any slot: T = %q", got)
		}
		if got := ErrUserMissing.With(nil).Error(); got != "missing user <nil>" {
			t.Errorf("nil *user: Error() = %q", got)
		}
	})

	t.Run("Public", func(t *testing.T) {
		if errors.Public(errors.New("x")) != errors.Unknown || errors.Public(errors.New("x")).K() != "errors.unknown" {
			t.Error("a private error's Public must be Unknown")
		}
		err := errors.Join(errors.New("x"), fmt.Errorf("a: %w", ErrDup), ErrOrderNotFound)
		if errors.Public(err) != ErrDup {
			t.Error("Public must be the first public error in pre-order")
		}
	})

	t.Run("All stops when asked", func(t *testing.T) {
		n := 0
		for range errors.All(errors.Join(ErrDup, ErrOrderNotFound, ErrLowBalance)) {
			n++
			break
		}
		if n != 1 {
			t.Errorf("All yielded %d after break", n)
		}
		for range errors.All(nil) {
			t.Error("All(nil) yielded")
		}
	})

	t.Run("KindOf", func(t *testing.T) {
		tests := []struct {
			err  error
			want errors.Kind
		}{
			{nil, errors.Internal},
			{ErrDup, errors.Conflict},
			{ErrTwoErrs.With(ErrOrderNotFound, ErrDup), errors.NotFound},
			{ErrTwoErrs.With(nil, ErrDup), errors.Conflict},
			{ErrPaymentDeclined.Wrap(ErrDup, ErrOrderNotFound), errors.NotFound},
			{ErrPaymentDeclined.Wrap(ErrDup, errors.New("x")), errors.Internal},
		}
		for _, tt := range tests {
			if got := errors.KindOf(tt.err); got != tt.want {
				t.Errorf("KindOf(%v) = %v, want %v", tt.err, got, tt.want)
			}
		}
	})

	t.Run("identity", func(t *testing.T) {
		a, b := ErrRequired.With(L10nName), ErrRequired.With(L10nName)
		if errors.Is(a, b) {
			t.Error("two occurrences must not be Is each other")
		}
		if !errors.Is(a, ErrRequired) {
			t.Error("an occurrence must be Is its declaration")
		}
	})

	t.Run("accessors", func(t *testing.T) {
		occ := ErrTooHigh.With(L10nAmount, 1)
		tk, ok := occ.(i18n.TKer)
		if !ok || tk.K() != "errors.form.too_high" || ErrTooHigh.K() != "errors.form.too_high" {
			t.Error("K")
		}
		if k, ok := occ.(interface{ Kind() errors.Kind }); !ok || k.Kind() != errors.Invalid || ErrTooHigh.Kind() != errors.Invalid || ErrPaymentDeclined.Kind() != 0 {
			t.Error("Kind")
		}
		if tk.T(ar, "ignored", 99) != tk.T(ar) || ErrDup.T(ar, "ignored") != ErrDup.T(ar) {
			t.Error("T must ignore its arguments")
		}
	})

	t.Run("Key's text is never formatted", func(t *testing.T) {
		err := ErrPercent.Wrap(errors.New("x"))
		if got := err.Error(); got != "100% done: x" {
			t.Errorf("Error() = %q", got)
		}
		if got := errors.T(ar, err); got != "100% done" {
			t.Errorf("T = %q", got)
		}
	})

	t.Run("Wrap without a cause", func(t *testing.T) {
		w, o := ErrPaymentDeclined.Wrap(nil, ErrDup), ErrPaymentDeclined.With(ErrDup)
		if w.Error() != o.Error() || errors.T(ar, w) != errors.T(ar, o) || errors.KindOf(w) != errors.KindOf(o) || !errors.Is(w, ErrDup) {
			t.Error("Def1.Wrap(nil, a) must behave as With(a)")
		}
	})

	t.Run("Unwrap", func(t *testing.T) {
		u, ok := ErrTwoErrs.Wrap(sql.ErrConnDone, ErrDup, nil).(interface{ Unwrap() []error })
		if !ok {
			t.Fatal("an occurrence must have Unwrap() []error")
		}
		got := u.Unwrap()
		if len(got) != 2 || got[0] != error(ErrDup) || got[1] != sql.ErrConnDone {
			t.Errorf("Unwrap = %v, want the error arguments, then the cause", got)
		}
	})
}

func TestKindString(t *testing.T) {
	eight := []struct {
		name string
		want errors.Kind
	}{
		{"internal", errors.Internal},
		{"invalid", errors.Invalid},
		{"unauthenticated", errors.Unauthenticated},
		{"forbidden", errors.Forbidden},
		{"not_found", errors.NotFound},
		{"conflict", errors.Conflict},
		{"rate_limited", errors.RateLimited},
		{"unavailable", errors.Unavailable},
	}

	for _, tt := range eight {
		t.Run(tt.name, func(t *testing.T) {
			e := stringKindErr{msg: "item", kind: tt.name}
			if got := errors.KindOf(e); got != tt.want {
				t.Errorf("direct KindOf(%q) = %v, want %v", tt.name, got, tt.want)
			}
			wrapped := fmt.Errorf("wrap: %w", e)
			if got := errors.KindOf(wrapped); got != tt.want {
				t.Errorf("wrapped KindOf(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}

	t.Run("invalid names give Internal", func(t *testing.T) {
		for _, name := range []string{"unspecified", "", "NotFound", "bogus"} {
			e := stringKindErr{msg: "item", kind: name}
			if got := errors.KindOf(e); got != errors.Internal {
				t.Errorf("direct KindOf(%q) = %v, want Internal", name, got)
			}
			wrapped := fmt.Errorf("wrap: %w", e)
			if got := errors.KindOf(wrapped); got != errors.Internal {
				t.Errorf("wrapped KindOf(%q) = %v, want Internal", name, got)
			}
		}
	})

	t.Run("occurrence without own kind inherits string kind", func(t *testing.T) {
		for _, tt := range eight {
			e := stringKindErr{msg: "inner", kind: tt.name}
			occ := ErrInheritKindFrame.With(e)
			if got := errors.KindOf(occ); got != tt.want {
				t.Errorf("inherited KindOf(%q) = %v, want %v", tt.name, got, tt.want)
			}
		}
		e := stringKindErr{msg: "inner", kind: "bogus"}
		occ := ErrInheritKindFrame.With(e)
		if got := errors.KindOf(occ); got != errors.Internal {
			t.Errorf("inherited KindOf(bogus) = %v, want Internal", got)
		}
	})

	t.Run("a Wrap cause never lends its string kind", func(t *testing.T) {
		e := stringKindErr{msg: "inner", kind: "not_found"}
		if got := errors.KindOf(ErrOrderNotSaved.Wrap(e)); got != errors.Internal {
			t.Errorf("KindOf(ErrOrderNotSaved.Wrap(not_found)) = %v, want Internal", got)
		}
	})

	t.Run("occurrence with own kind wins", func(t *testing.T) {
		for _, tt := range eight {
			e := stringKindErr{msg: "inner", kind: tt.name}
			occWith := ErrOwnKindFrame.With(e)
			if got := errors.KindOf(occWith); got != errors.NotFound {
				t.Errorf("occWith KindOf(%q) = %v, want NotFound", tt.name, got)
			}
			occWrap := ErrOrderNotFound.Wrap(e)
			if got := errors.KindOf(occWrap); got != errors.NotFound {
				t.Errorf("occWrap KindOf(%q) = %v, want NotFound", tt.name, got)
			}
		}
	})
}
