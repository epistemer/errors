---
name: errors
description: How to use errors (github.com/epistemer/errors), neozp's error package, whose errors carry two messages, Error() for logs and T(ctx) for people through i18n. Use it when declaring errors people see (errors.Key, Key1–Key3 with typed arguments and kinds), returning, wrapping or composing them (With, Wrap, fmt.Errorf, Join), showing them in templ or an API (errors.T, All, Public, KindOf and HTTP statuses), writing a public error type without declarations, testing messages with i18ntest, or moving zp's errors over.
---

# Using errors

Written for **errors v0.2.0** (2026-11-24): `KindOf` also reads a
`Kind() string` method (amendment E1), so i18n v0.4.0's errors carry their
kinds. It requires i18n `v0.2.0` and works unchanged with later versions. Look at the version in the app's
go.mod; if it's newer, read the repo's CHANGELOG.md. The source is
`https://github.com/epistemer/errors`; docs/interface.md is the full contract (locked).
Load the `i18n` skill too: every declaration is an i18n key.

Release tags this skill is written for: `v0.2.0`.

## The model

- An error has **two messages, neither derived from the other.** `Error()`
  is the code's English text for logs; it gains context with each wrap.
  `T(ctx)` is for people, in their locale, and is safe to show.
- The message people see is **picked from the tree, not built by
  wrapping**: the first error, in `errors.As` order, that implements
  `i18n.Ter` (a *public* error). The walk never looks inside it. No public
  error → `errors.Unknown` ("something went wrong", key `errors.unknown`).
- So every wrapper works unchanged: `%w`, two `%w`s, `Join`, third-party.
  People never see `Error()` text.
- The package is a superset of the standard library's `errors`: import
  `github.com/epistemer/errors` instead (`New`, `Is`, `As`, `AsType`,
  `Unwrap`, `Join`, `ErrUnsupported`). `errors.New` makes a *private* error.

## Declaring

Package-level variables only (each calls `i18n.Key`, which panics after
`Load`):

```go
var (
	ErrOrderNotFound = errors.Key("errors.shop.order_not_found", "order not found", errors.NotFound)
	ErrOrderNotSaved = errors.Key("errors.shop.order_not_saved", "the order couldn't be saved")
	ErrRequired      = errors.Key1[i18n.Ter]("errors.form.required", "%s is required", errors.Invalid)
	ErrTooHigh       = errors.Key2[i18n.Ter, int]("errors.form.too_high", "%s must be at most %d", errors.Invalid)
	ErrCheckoutFailed = errors.Key1[error]("errors.checkout.failed", "checkout failed: %s") // a frame: no kind
)
```

- Keys: `errors.<area>.<name>`, permanent (renaming orphans translations).
- Texts like Go error strings: lowercase, no final period. Capitalize in the
  UI (CSS `::first-letter`).
- `Key`'s text is never formatted (`%` is literal). `Key1`–`Key3` panic at
  init unless fmt can format the text with those types and it uses every
  argument; errors and labels take `%s`/`%v`. More than three: split it.
- At most one `Kind` per declaration; a repeated or unknown one panics.
- One key everywhere has one kind and one argument list: they're the key's
  i18n meta, and `Load` refuses a conflict.

## Returning

| You want | Write |
|---|---|
| A sentinel | `return ErrOrderNotFound` (a `Def` is its own sentinel) |
| Context for logs only | `fmt.Errorf("load order %d: %w", id, err)` |
| Our message, keeping a cause people don't see | `ErrOrderNotSaved.Wrap(err)` (replaces "log, then return ErrUnknown") |
| A message with arguments | `ErrTooHigh.With(L10nAmount, 5000)` |
| One message inside another | `ErrCheckoutFailed.With(err)`: err's public text fills the slot, translators place it |
| A form's several problems | `errors.Join(errs...)`, shown with `All` |

- **Never return a `Def1`–`Def3` itself**: it isn't public, so people see
  `Unknown` and logs show its verbs. Always `.With(...)` or `.Wrap(...)`.
- An error argument is a cause: `errors.Is(ErrCheckoutFailed.With(ErrLowBalance), ErrLowBalance)` is true.
- Test identity against the declaration: `errors.Is(err, ErrTooHigh)`. Two
  occurrences aren't `Is` each other.
- `errors.Unwrap` of an occurrence is nil (it has `Unwrap() []error`); use
  `Is`/`As`/`AsType`.
- `fmt.Errorf("%w: %w", d, cause)` works but makes siblings; if `cause` is
  public, `All` lists both. Prefer `d.Wrap(cause)`.
- A nil (or nil pointer) in an `error` argument shows `Unknown`'s text.
- Render errors only through this package. Passed as an argument to a
  plain `i18n.Key`, an error reaches fmt, which prints `Error()`. Since
  i18n `v0.3.0` a *public* error passed there renders its `T`, but a
  wrapped one (`fmt.Errorf("…: %w", ErrX)`) still isn't an `i18n.Ter` and
  leaks `Error()`. Use `errors.T(ctx, err)` or a `Key1[error]` slot, which
  pick the public message from the tree.

## Showing

```go
{ errors.T(ctx, err) }                      // templ: one message
for p := range errors.All(err) { p.T(ctx) } // one per branch; nothing when none is public
```

At the end of an API request:

```go
p, kind := errors.Public(err), errors.KindOf(err) // err != nil: Public(nil) is nil
if kind.Status() >= 500 { log it, with err (Error()) and p.K() }
w.WriteHeader(kind.Status()); json: {"code": p.K(), "message": p.T(ctx)}
```

- `KindOf` = the public error's own kind; else, for a frame with error
  arguments, its first error argument's; else `Internal`. A `Wrap` cause
  never lends its kind. `KindOf(nil)` is `Internal`.
- Kinds → status: Internal 500, Invalid 400, Unauthenticated 401,
  Forbidden 403, NotFound 404, Conflict 409, RateLimited 429,
  Unavailable 503; none declared → 500.
- The status follows what people see: `Join(privateDBErr, ErrOrderNotFound)`
  is a 404. Log a private error where you join it.
- Log once, where the request ends, not at every return.

## A public error without declarations

Any type that implements `i18n.Ter` is public. `Kind() errors.Kind` is
optional. A package that can't import errors (i18n can't) implements
`Kind() string` returning a kind's name, such as `"not_found"`; any other
string counts as no kind (v0.2.0). Without `K()` its code is `""`:

```go
type quotaError struct{ limit int }
func (e quotaError) Error() string { return fmt.Sprintf("quota of %d exceeded", e.limit) }
func (e quotaError) T(ctx context.Context, _ ...any) string { return ErrTooHigh.T(ctx, L10nAmount, e.limit) }
func (quotaError) Kind() errors.Kind { return errors.RateLimited }
```

`Def1`–`Def3` have a typed `T(ctx, a, …)` for exactly this.

## Tests

Use `i18ntest` (see the i18n skill): declare keys at package level in test
files, set translations, and check both `err.Error()` and
`errors.T(ctx, err)`. A deployment's edits change `T`, never `Error()`.

## Not in v0.2.0

Field paths on errors, stack traces, an HTTP writer, inner codes in API
bodies, plurals and locale-aware numbers in arguments, and a vet check for a
bare `Def1`–`Def3`.

## Moving zp over (later, its own session)

Each sentinel becomes `errors.Key("errors.Err<Name>", "<message>")` with
the key zp's registry gives its message, so translations carry over;
variables sharing a key must agree on its kind. Kinds replace the handlers'
status checks; "log and return ErrUnknown" becomes `Wrap`; `err.Error()`
in API handlers becomes a helper like the one above. zp's
`errors.Unknown` key gives way to `errors.unknown`. Details: the repo's
docs/brief.md §11.

## Working with Gemini (agy)

agy reads workspace skills from `.agents/skills/`, so this file has an
identical copy at `.agents/skills/errors/SKILL.md`, and the repository's
`GEMINI.md` tells Gemini to read it. When you brief Gemini on errors code, name
that path and ask it to read the file first; don't paste the file into the
brief.

## Keeping this skill current

This file lives in errors's repository at `.claude/skills/errors/SKILL.md`
(https://github.com/epistemer/errors), with an identical copy for agy at
`.agents/skills/errors/SKILL.md`. When the exported API changes, update this file
in the same pull request and copy it over the `.agents` copy. When you
prepare a release, bump the "Written for" line and add the new tag to the
line "Release tags this skill is written for:". CI (neozp's
`tools/agents/check`) fails when the copies differ, when the API changed but
this file didn't, and when a release or a pushed tag isn't on that line. Apps vendor
it with neozp's `tools/skills/sync`.
