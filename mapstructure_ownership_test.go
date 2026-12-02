package mapstructure

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Two squashed structs must not both consume the same source key. The key
// is reserved once, by the first field in flatten order, and the losing
// field stays unset instead of being written with the same value.
func TestDecoder_Ownership_DuplicateTagAcrossSquash(t *testing.T) {
	t.Parallel()

	type Outer struct {
		Name string `mapstructure:"name"`
	}
	type Inner struct {
		Alias string `mapstructure:"name"`
	}
	type Target struct {
		Outer `mapstructure:",squash"`
		Inner `mapstructure:",squash"`
	}

	input := map[string]interface{}{
		"name": "shared",
	}

	var result Target
	if err := Decode(input, &result); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if result.Outer.Name != "shared" {
		t.Fatalf("outer field should own the key, got %q", result.Outer.Name)
	}
	if result.Inner.Alias != "" {
		t.Fatalf("inner field must not re-claim the key, got %q", result.Inner.Alias)
	}
}

// A key that MatchName can route to several fields is ambiguous. It must
// surface a stable AmbiguousKeyError rather than being assigned based on
// Go's randomized map iteration order, and it can never be written twice.
func TestDecoder_Ownership_AmbiguousMatchName(t *testing.T) {
	t.Parallel()

	type Target struct {
		Foo   string
		FOO   string
		Other string
	}

	input := map[string]interface{}{
		"foo":   "v1",
		"other": "v2",
	}

	for i := 0; i < 10; i++ {
		var result Target
		err := Decode(input, &result)

		var ambiguous *AmbiguousKeyError
		if !errors.As(err, &ambiguous) {
			t.Fatalf("run %d: expected AmbiguousKeyError, got %v", i, err)
		}
		if ambiguous.Key != "foo" {
			t.Fatalf("run %d: expected ambiguous key foo, got %q", i, ambiguous.Key)
		}
		expectedFields := []string{"Foo", "FOO"}
		if !reflect.DeepEqual(ambiguous.Fields, expectedFields) {
			t.Fatalf("run %d: expected competing fields %v, got %v", i, expectedFields, ambiguous.Fields)
		}
		if result.Foo != "" || result.FOO != "" {
			t.Fatalf("run %d: ambiguous key must not be decoded, got %#v", i, result)
		}
		if result.Other != "v2" {
			t.Fatalf("run %d: unrelated field should still decode, got %q", i, result.Other)
		}
	}
}

// Exact tag names claim keys before MatchName fuzzy matching, so an exact
// match is never stolen by a fuzzy candidate.
func TestDecoder_Ownership_ExactNameBeatsMatchName(t *testing.T) {
	t.Parallel()

	type Target struct {
		Exact string `mapstructure:"foo"`
		Fuzzy string
		Other string
	}

	input := map[string]interface{}{
		"foo":         "exact",
		"fuzzy-alias": "fuzzy",
		"other":       "plain",
	}

	var result Target
	config := &DecoderConfig{
		Result: &result,
		// Only the Fuzzy field accepts its aliased key; the exact "foo"
		// tag must still be claimed in phase 1 regardless of this matcher.
		MatchName: func(mapKey, fieldName string) bool {
			return strings.EqualFold(mapKey, fieldName) ||
				(fieldName == "Fuzzy" && mapKey == "fuzzy-alias")
		},
	}

	decoder, err := NewDecoder(config)
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	if err := decoder.Decode(input); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if result.Exact != "exact" {
		t.Fatalf("exact field should own foo, got %q", result.Exact)
	}
	if result.Fuzzy != "fuzzy" {
		t.Fatalf("fuzzy field should take the remaining key, got %q", result.Fuzzy)
	}
	if result.Other != "plain" {
		t.Fatalf("other field should decode normally, got %q", result.Other)
	}
}

// Unexported fields and fields tagged with "-" cannot be populated, so they
// are not tracked as unset and must not trigger ErrorUnset.
func TestDecoder_Ownership_IgnoredFieldsNotUnset(t *testing.T) {
	t.Parallel()

	type Target struct {
		unexported string
		Public     string `mapstructure:"public"`
		Skipped    string `mapstructure:"-"`
	}

	input := map[string]interface{}{
		"public": "ok",
	}

	var result Target
	config := &DecoderConfig{
		ErrorUnset: true,
		Result:     &result,
	}

	decoder, err := NewDecoder(config)
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	if err := decoder.Decode(input); err != nil {
		t.Fatalf("ignored fields must not be reported unset: %s", err)
	}
	if result.Public != "ok" {
		t.Fatalf("exported field not decoded: %q", result.Public)
	}
}

// ErrorUnused failures are exposed as a typed UnusedKeyError so callers can
// classify them without parsing the rendered error string.
func TestDecoder_Ownership_UnusedKeyErrorType(t *testing.T) {
	t.Parallel()

	type Target struct {
		Name string
	}

	input := map[string]interface{}{
		"name":  "ok",
		"extra": "unused",
	}

	var result Target
	config := &DecoderConfig{
		ErrorUnused: true,
		Result:      &result,
	}

	decoder, err := NewDecoder(config)
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	err = decoder.Decode(input)

	var unused *UnusedKeyError
	if !errors.As(err, &unused) {
		t.Fatalf("expected UnusedKeyError, got %v", err)
	}
	if len(unused.Keys) != 1 || unused.Keys[0] != "extra" {
		t.Fatalf("expected unused key extra, got %v", unused.Keys)
	}
}

// ErrorUnset failures are exposed as a typed UnsetFieldError, and only
// settable, non-ignored fields participate.
func TestDecoder_Ownership_UnsetFieldErrorType(t *testing.T) {
	t.Parallel()

	type Target struct {
		Present string
		Missing string
		skipped string
	}

	input := map[string]interface{}{
		"present": "ok",
	}

	var result Target
	config := &DecoderConfig{
		ErrorUnset: true,
		Result:     &result,
	}

	decoder, err := NewDecoder(config)
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	err = decoder.Decode(input)

	var unset *UnsetFieldError
	if !errors.As(err, &unset) {
		t.Fatalf("expected UnsetFieldError, got %v", err)
	}
	if len(unset.Fields) != 1 || unset.Fields[0] != "Missing" {
		t.Fatalf("expected only Missing to be unset, got %v", unset.Fields)
	}
}

// WrappedErrors keeps returning one error per rendered message and preserves
// the new structured types for classification.
func TestDecoder_Ownership_WrappedErrorsTyped(t *testing.T) {
	t.Parallel()

	type Target struct {
		Name string
	}

	input := map[string]interface{}{
		"extra": "unused",
	}

	var result Target
	config := &DecoderConfig{
		ErrorUnused: true,
		ErrorUnset:  true,
		Result:      &result,
	}

	decoder, err := NewDecoder(config)
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	err = decoder.Decode(input)

	var decodeErr *Error
	if !errors.As(err, &decodeErr) {
		t.Fatalf("expected *Error, got %T", err)
	}

	wrapped := decodeErr.WrappedErrors()
	if len(wrapped) != len(decodeErr.Errors) {
		t.Fatalf("wrapped count %d != messages count %d", len(wrapped), len(decodeErr.Errors))
	}

	var hasUnused, hasUnset bool
	for _, wrappedErr := range wrapped {
		var unused *UnusedKeyError
		if errors.As(wrappedErr, &unused) {
			hasUnused = true
		}
		var unset *UnsetFieldError
		if errors.As(wrappedErr, &unset) {
			hasUnset = true
		}
	}
	if !hasUnused || !hasUnset {
		t.Fatalf("expected typed unused and unset errors, got %v", wrapped)
	}
}
