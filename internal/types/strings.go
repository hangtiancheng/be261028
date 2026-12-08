package types

import "strings"

// IsBlank reports whether a string is empty or contains only whitespace.
func IsBlank(s string) bool { return strings.TrimSpace(s) == "" }

// IsNotBlank is the negation of IsBlank.
func IsNotBlank(s string) bool { return !IsBlank(s) }
