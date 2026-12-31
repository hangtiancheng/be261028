package types

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// IsBlank reports whether a string is empty or contains only whitespace.
func IsBlank(s string) bool { return strings.TrimSpace(s) == "" }

// IsNotBlank is the negation of IsBlank.
func IsNotBlank(s string) bool { return !IsBlank(s) }

// ValidID keeps identifiers unambiguous across JSON, database indexes and logs.
func ValidID(s string, limit int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) < 0
}

func ValidActivityID(id int64) bool { return id > 0 && id <= 1<<53-1 }
