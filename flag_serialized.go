package cli

import (
	"cmp"
	"encoding"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// A ValueSource returns text, and so does Serialize. A list or a map is
// therefore passed to the Set method of a flag as JSON behind slPfx. So is a
// number from a source for an integer flag, which would read text in its own base.
// This file has everything that knows about that text.
//
// It reads and writes flat JSON only: strings, numbers, bools and null in one
// array or object. For these it does the same as encoding/json, which it does
// not use because that package alone makes a program 370 KB bigger. It needs
// reflection because an element can be of any type of the user, as T of
// SliceBase and MapBase or in the map of a MapSource.

var slPfx = sync.OnceValue(func() string {
	return fmt.Sprintf("sl:::%d:::", time.Now().UTC().UnixNano())
})

var (
	// errNested is the error for an element that JSON writes as an array or
	// an object.
	errNested = errors.New("not a scalar")
	// errNotFinite is the error for NaN and infinities, which JSON lacks.
	errNotFinite = errors.New("not a finite number")

	errUnterminated = errors.New("unterminated string")
	errNullElement  = errors.New("null element")
)

type jsonMarshaler interface{ MarshalJSON() ([]byte, error) }

// unsafeInHTML are the characters that JSON for a web page has to escape. They
// occur in strings only.
const unsafeInHTML = "<>&\u2028\u2029"

// appendString appends s as a JSON string.
func appendString(b []byte, s string) []byte {
	b = append(b, '"')
	for _, r := range s {
		switch short := strings.IndexRune("\b\f\n\r\t\"\\", r); {
		case short >= 0:
			b = append(b, '\\', `bfnrt"\`[short])
		case r < ' ' || strings.ContainsRune(unsafeInHTML, r):
			b = fmt.Appendf(b, `\u%04x`, r)
		default:
			b = utf8.AppendRune(b, r)
		}
	}
	return append(b, '"')
}

// appendJSON appends text, which is JSON already.
func appendJSON(b []byte, text string) []byte {
	for _, r := range text {
		if strings.ContainsRune(unsafeInHTML, r) {
			b = fmt.Appendf(b, `\u%04x`, r)
		} else {
			b = utf8.AppendRune(b, r)
		}
	}
	return b
}

// appendScalar appends the JSON of v.
func appendScalar(b []byte, v reflect.Value) ([]byte, error) {
	k := toKind(v.Kind())
	if !v.IsValid() || k == kindPointer && v.IsNil() {
		return append(b, "null"...), nil
	}

	receiver := v
	if v.CanAddr() {
		// a method can have a pointer receiver
		receiver = v.Addr()
	}
	switch m := receiver.Interface().(type) {
	case jsonMarshaler:
		text, err := m.MarshalJSON()
		if err != nil {
			return nil, err
		}
		tok := compactJSON(string(text))
		if strings.HasPrefix(tok, "[") || strings.HasPrefix(tok, "{") {
			return nil, errNested
		}
		first, rest, err := cutScalar(tok, ',')
		if err != nil || rest != "" || !isString(first) && !isBare(first) {
			return nil, fmt.Errorf("%q is not JSON", text)
		}
		return appendJSON(b, tok), nil
	case encoding.TextMarshaler:
		text, err := m.MarshalText()
		return appendString(b, string(text)), err
	}

	switch k {
	case kindPointer:
		if isEndless(v) {
			return nil, errors.New("pointer without a value")
		}
		return appendScalar(b, v.Elem())
	case kindBool:
		return strconv.AppendBool(b, v.Bool()), nil
	case kindInteger, kindUintptr:
		if v.CanInt() {
			return strconv.AppendInt(b, v.Int(), 10), nil
		}
		return strconv.AppendUint(b, v.Uint(), 10), nil
	case kindFloat:
		return appendFloat(b, v.Float(), v.Type().Bits())
	case kindString:
		if !isJSONNumber(v) {
			return appendString(b, v.String()), nil
		}
		if num := cmp.Or(v.String(), "0"); isNumber(num) {
			return append(b, num...), nil
		}
		return nil, fmt.Errorf("%q is not a number", v)
	case kindSlice, kindMap:
		if v.IsNil() {
			return append(b, "null"...), nil
		}
		if isBytes(v) {
			return appendString(b, base64.StdEncoding.EncodeToString(v.Bytes())), nil
		}
		return nil, errNested
	case kindArray, kindStruct:
		return nil, errNested
	}
	return nil, fmt.Errorf("JSON has no %s", v.Type())
}

// isEndless reports whether v only leads back to itself, as after "x = &x" for an
// x of type any.
func isEndless(v reflect.Value) bool {
	seen := map[uintptr]bool{}
	for toKind(v.Kind()) == kindPointer {
		if v.Kind() == reflect.Pointer {
			if seen[v.Pointer()] {
				return true
			}
			seen[v.Pointer()] = true
		}
		v = v.Elem()
	}
	return false
}

// appendElement appends the JSON of v, an element of a list or a map. What JSON
// has no form for becomes a string that the flag's own parser reads: a float
// that is not finite, and an array or an object if nested is not nil, which
// returns the text of the element with the index i.
func appendElement(b []byte, v reflect.Value, i int, nested func(i int) string) ([]byte, error) {
	next, err := appendScalar(b, v)
	switch {
	case err == errNotFinite && v.CanFloat():
		return appendString(b, fmt.Sprint(v.Float())), nil
	case err == errNested && nested != nil:
		return appendString(b, nested(i)), nil
	}
	return next, err
}

func appendFloat(b []byte, f float64, bits int) ([]byte, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, errNotFinite
	}
	abs := math.Abs(f)
	exponent := abs < 1e-6 || abs >= 1e21
	if bits == 32 {
		// the nearest float32 to 1e-6 is less than that
		exponent = float32(abs) < 1e-6 || float32(abs) >= 1e21
	}
	format := byte('f')
	if exponent && f != 0 {
		format = 'e'
	}
	text := strconv.FormatFloat(f, format, -1, bits)
	return append(b, strings.Replace(text, "e-0", "e-", 1)...), nil
}

// isNotFinite reports whether text is what appendElement writes for a float that
// is not finite.
func isNotFinite(text string) bool {
	return text == "NaN" || text == "+Inf" || text == "-Inf"
}

// isBytes reports whether JSON has the list v as one base64 string, as a list
// of bytes that don't have a text of their own.
func isBytes(v reflect.Value) bool {
	if toKind(v.Kind()) != kindSlice || v.Type().Elem().Kind() != reflect.Uint8 {
		return false
	}
	switch reflect.New(v.Type().Elem()).Interface().(type) {
	case jsonMarshaler, encoding.TextMarshaler:
		return false
	}
	return true
}

// isJSONNumber reports whether v is a json.Number, a string that JSON has as a
// number.
func isJSONNumber(v reflect.Value) bool {
	return v.Type().PkgPath() == "encoding/json" && v.Type().Name() == "Number"
}

// serializeList returns the JSON array of a slice or array. If nested is not
// nil, it returns the text for an element that JSON writes as an array or an
// object. Otherwise such an element is an error.
func serializeList(list any, nested func(i int) string) (string, error) {
	v := reflect.ValueOf(list)
	switch m := list.(type) {
	case jsonMarshaler:
		text, err := m.MarshalJSON()
		return string(appendJSON(nil, compactJSON(string(text)))), err
	case encoding.TextMarshaler:
		return "", errNested
	}
	if text, err := appendScalar(nil, v); err == nil {
		// nil, or bytes in base64
		return string(text), nil
	}
	return serializeElements(v, nested)
}

// serializeElements is serializeList for a list without a JSON of its own. It
// writes bytes as numbers.
func serializeElements(v reflect.Value, nested func(i int) string) (string, error) {
	b := []byte{'['}
	for i := range v.Len() {
		if i > 0 {
			b = append(b, ',')
		}
		elem := v.Index(i)
		if elem.Kind() == reflect.Interface {
			elem = elem.Elem()
		}
		var err error
		if b, err = appendElement(b, elem, i, nested); err != nil {
			return "", err
		}
	}
	return string(append(b, ']')), nil
}

// numberReader is implemented by values whose Set can read the text of
// serializeNumber. A slice can if its elements can.
type numberReader interface{ readsNumbers() bool }

func readsNumbers[V any]() bool {
	var v V
	r, ok := any(v).(numberReader)
	return ok && r.readsNumbers()
}

// serializeNumber returns the serialized text of v if v is a number. Like in a
// list, a named integer is its number, not what its String method returns.
func serializeNumber(v any) (string, bool) {
	var text string
	if rv := reflect.ValueOf(v); rv.CanFloat() {
		// JSON can have an exponent, which integer flags can't parse.
		text = strconv.FormatFloat(rv.Float(), 'f', -1, rv.Type().Bits())
	} else if b, err := appendScalar(nil, rv); err == nil {
		text = string(b)
	}
	return slPfx() + text, isNumber(text)
}

// integerText returns the digits that an integer flag parses for s, and their
// base. A serialized number is decimal, whatever the base of the flag is.
func integerText(s string, base int) (string, int) {
	if number, ok := strings.CutPrefix(s, slPfx()); ok {
		return number, 10
	}
	return s, base
}

// compactJSON removes the white space between the tokens of s.
func compactJSON(s string) string {
	const punctuation = "[]{},:"
	var b []byte
	inString, space := false, false
	for i := 0; i < len(s); i++ {
		if !inString && strings.IndexByte(" \t\r\n", s[i]) >= 0 {
			space = true
			continue
		}
		// "1 2" are two tokens, so they must not become one
		if space && len(b) > 0 && strings.IndexByte(punctuation, b[len(b)-1]) < 0 && strings.IndexByte(punctuation, s[i]) < 0 {
			b = append(b, ' ')
		}
		space = false
		if s[i] == '"' {
			inString = !inString
		}
		b = append(b, s[i])
		if inString && s[i] == '\\' && i+1 < len(s) {
			i++
			b = append(b, s[i])
		}
	}
	return string(b)
}

// cutScalar cuts the token off the start of s, which is a quoted string or ends
// before sep. It does not check that the token is valid.
func cutScalar(s string, sep byte) (tok, rest string, err error) {
	if !isString(s) {
		end := strings.IndexByte(s, sep)
		if end < 0 {
			end = len(s)
		}
		if strings.ContainsAny(s[:end], "[{") {
			return "", "", fmt.Errorf("%q is not a scalar", s[:end])
		}
		return s[:end], s[end:], nil
	}
	end := 1
	for end < len(s) && s[end] != '"' {
		if s[end] == '\\' {
			end++
		}
		end++
	}
	if end >= len(s) {
		return "", "", errUnterminated
	}
	return s[:end+1], s[end+1:], nil
}

// splitList splits a JSON array into one token per element. A list must be
// written without white space, as serializeList does. An element that is not a
// string, a number or a bool is an error, not a shorter list or a zero value.
func splitList(s string) ([]string, error) {
	if s == "null" {
		// A nil slice serializes to JSON null; keep that distinction.
		return nil, nil
	}
	errList := func(format string, args ...any) error {
		return fmt.Errorf("could not decode serialized list: "+format, args...)
	}
	if len(s) < 2 || s[0] != '[' || s[len(s)-1] != ']' {
		return nil, errList("%q is not a JSON array", s)
	}
	elems := []string{}
	for rest := s[1 : len(s)-1]; rest != ""; {
		tok, after, err := cutScalar(rest, ',')
		switch {
		case err == errUnterminated:
			return nil, errList("%w in %q", err, s)
		case err != nil:
			return nil, errList("%w", err)
		case tok == "" || after == ",":
			return nil, errList("empty element in %q", s)
		case tok == "null":
			return nil, errList("%w in %q", errNullElement, s)
		case after != "" && after[0] != ',' || !isString(tok) && !isBare(tok):
			return nil, errList("%q is not a JSON array", s)
		}
		if _, err := tokenText(tok); err != nil {
			return nil, errList("%w", err)
		}
		elems = append(elems, tok)
		rest = strings.TrimPrefix(after, ",")
	}
	return elems, nil
}

// splitDict splits a compact JSON object into its keys and the tokens of its
// values.
func splitDict(s string) (keys, values []string, err error) {
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, nil, fmt.Errorf("%q is not a JSON object", s)
	}
	for rest := s[1 : len(s)-1]; rest != ""; {
		tok, after, err := cutScalar(rest, ':')
		if err != nil {
			return nil, nil, err
		}
		key, err := tokenText(tok)
		if err != nil || !isString(tok) || !strings.HasPrefix(after, ":") {
			return nil, nil, fmt.Errorf("%q is not a key", tok)
		}
		tok, after, err = cutScalar(after[1:], ',')
		if err != nil {
			return nil, nil, err
		}
		if after == "," || after != "" && after[0] != ',' {
			return nil, nil, fmt.Errorf("unexpected %q after %q", after, tok)
		}
		keys, values = append(keys, key), append(values, tok)
		rest = strings.TrimPrefix(after, ",")
	}
	return keys, values, nil
}

func isString(tok string) bool {
	return strings.HasPrefix(tok, `"`)
}

// isBare reports whether tok is a valid token without quotes.
func isBare(tok string) bool {
	return tok == "null" || tok == "true" || tok == "false" || isNumber(tok)
}

// tokenText returns the text a token stands for: a JSON string is unquoted, and
// a bare number or bool is already text.
func tokenText(tok string) (string, error) {
	if !isString(tok) {
		return tok, nil
	}
	// strconv.Unquote reads every JSON escape except "\/" and the two halves of
	// a UTF-16 pair. As in encoding/json, a half on its own becomes U+FFFD.
	var b []byte
	for s := tok; s != ""; {
		n := 1
		if s[0] == '\\' {
			n = min(2, len(s))
		}
		if half := surrogate(s); half != 0 {
			n = 6
			r := utf16.DecodeRune(half, surrogate(s[n:]))
			if r != utf8.RuneError {
				n = 12
			}
			b = utf8.AppendRune(b, r)
		} else if s[:n] == `\/` {
			b = append(b, '/')
		} else {
			b = append(b, s[:n]...)
		}
		s = s[n:]
	}
	return strconv.Unquote(string(b))
}

// surrogate returns the half of a UTF-16 pair whose escape s starts with, or 0
// if s starts with anything else.
func surrogate(s string) rune {
	if len(s) < 6 || s[:2] != `\u` {
		return 0
	}
	n, err := strconv.ParseUint(s[2:6], 16, 16)
	if err != nil || !utf16.IsSurrogate(rune(n)) {
		return 0
	}
	return rune(n)
}

// isNumber reports whether tok is a number in JSON, which has fewer forms than
// strconv.ParseFloat reads.
func isNumber(tok string) bool {
	digits := func() bool {
		n := len(tok)
		tok = strings.TrimLeft(tok, "0123456789")
		return len(tok) < n
	}
	tok = strings.TrimPrefix(tok, "-")
	if rest, ok := strings.CutPrefix(tok, "0"); ok {
		tok = rest
	} else if !digits() {
		return false
	}
	if rest, ok := strings.CutPrefix(tok, "."); ok {
		if tok = rest; !digits() {
			return false
		}
	}
	if tok != "" && (tok[0] == 'e' || tok[0] == 'E') {
		if tok = tok[1:]; tok != "" && (tok[0] == '+' || tok[0] == '-') {
			tok = tok[1:]
		}
		if !digits() {
			return false
		}
	}
	return tok == ""
}

// decodeScalar sets the value that p points to from a token.
func decodeScalar(tok string, p any) error {
	v := reflect.ValueOf(p).Elem()
	if v.Kind() == reflect.Pointer && tok != "null" {
		v.Set(reflect.New(v.Type().Elem()))
		return decodeScalar(tok, v.Interface())
	}
	if !isString(tok) && !isBare(tok) {
		return fmt.Errorf("%q is not a JSON value", tok)
	}
	if u, ok := p.(interface{ UnmarshalJSON([]byte) error }); ok {
		return u.UnmarshalJSON([]byte(tok))
	}

	text, err := tokenText(tok)
	if err != nil {
		return err
	}
	what := "number " + tok
	switch {
	case tok == "null":
		return nil
	case isString(tok):
		what = "string"
	case !isNumber(tok):
		what = "bool"
	}
	mismatch := func() error {
		return fmt.Errorf("json: cannot unmarshal %s into Go value of type %s", what, v.Type())
	}

	if u, ok := p.(encoding.TextUnmarshaler); ok {
		if !isString(tok) {
			return mismatch()
		}
		return u.UnmarshalText([]byte(text))
	}
	k := toKind(v.Kind())
	if k == kindPointer && v.NumMethod() == 0 {
		// any
		switch what {
		case "string":
			v.Set(reflect.ValueOf(text))
			return nil
		case "bool":
			v.Set(reflect.ValueOf(tok == "true"))
			return nil
		}
		f, err := strconv.ParseFloat(tok, 64)
		if err == nil {
			v.Set(reflect.ValueOf(f))
		}
		return err
	}

	switch {
	case k == kindBool && what == "bool":
		v.SetBool(tok == "true")
		return nil
	case k == kindString && (what == "string" && !isJSONNumber(v) || isNumber(text) && isJSONNumber(v)):
		v.SetString(text)
		return nil
	case k == kindFloat && isNumber(tok):
		if f, err := strconv.ParseFloat(tok, v.Type().Bits()); err == nil {
			v.SetFloat(f)
			return nil
		}
	case v.CanInt():
		if n, err := strconv.ParseInt(tok, 10, v.Type().Bits()); err == nil {
			v.SetInt(n)
			return nil
		}
	case v.CanUint():
		if n, err := strconv.ParseUint(tok, 10, v.Type().Bits()); err == nil {
			v.SetUint(n)
			return nil
		}
	case what == "string" && isBytes(v):
		b, err := base64.StdEncoding.DecodeString(text)
		if err != nil {
			return fmt.Errorf("%w: %w", mismatch(), err)
		}
		v.SetBytes(b)
		return nil
	}
	return mismatch()
}

// scalarSourceText returns the comma-joined text of a list from a map or
// struct source, without the internal serialization prefix. Slice and map flags
// parse the list itself; other flags parse this text.
func scalarSourceText(val string) string {
	texts, ok := listTexts(val)
	if !ok {
		return val
	}
	return strings.Join(texts, defaultSliceFlagSeparator)
}

// checkSourceList returns an error if val is a serialized list with an element
// that has no value. No type of flag can parse it.
func checkSourceList(val string) error {
	if s, ok := strings.CutPrefix(val, slPfx()); ok {
		if _, err := splitList(s); errors.Is(err, errNullElement) {
			return err
		}
	}
	return nil
}

// listTexts returns the text of each element if val is a serialized list.
func listTexts(val string) ([]string, bool) {
	s, ok := strings.CutPrefix(val, slPfx())
	if !ok {
		return nil, false
	}
	elems, err := splitList(s)
	if err != nil {
		return nil, false
	}
	for i, tok := range elems {
		elems[i], _ = tokenText(tok)
	}
	return elems, true
}
