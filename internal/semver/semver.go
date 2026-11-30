package semver

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Version represents a major.minor.patch semantic version.
type Version struct {
	Major int `json:"major"`
	Minor int `json:"minor"`
	Patch int `json:"patch"`
}

func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compare returns -1 if v < other, 0 if v == other, 1 if v > other.
func (v Version) Compare(other Version) int {
	if v.Major != other.Major {
		if v.Major < other.Major {
			return -1
		}
		return 1
	}
	if v.Minor != other.Minor {
		if v.Minor < other.Minor {
			return -1
		}
		return 1
	}
	if v.Patch != other.Patch {
		if v.Patch < other.Patch {
			return -1
		}
		return 1
	}
	return 0
}

var versionExtractRe = regexp.MustCompile(`(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// Extract finds the first version number inside arbitrary tool output (e.g. "go version go1.27.2 windows/amd64").
func Extract(text string) (Version, bool) {
	m := versionExtractRe.FindStringSubmatch(text)
	if len(m) == 0 {
		return Version{}, false
	}
	maj, err := strconv.Atoi(m[1])
	if err != nil {
		return Version{}, false
	}
	min, patch := 0, 0
	if m[2] != "" {
		min, _ = strconv.Atoi(m[2])
	}
	if m[3] != "" {
		patch, _ = strconv.Atoi(m[3])
	}
	return Version{Major: maj, Minor: min, Patch: patch}, true
}

// Satisfies checks whether v satisfies a SemVer constraint expression (supports ||, AND ranges, >=, <=, >, <, =, ^, ~, x/*).
func Satisfies(v Version, expr string) (bool, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "*" || expr == "latest" {
		return true, nil
	}

	orBranches := strings.Split(expr, "||")
	for _, branch := range orBranches {
		branch = strings.TrimSpace(branch)
		if branch == "" {
			continue
		}
		ok, err := satisfiesAnd(v, branch)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func satisfiesAnd(v Version, branch string) (bool, error) {
	// Normalize comma-separated constraints like ">=3.11, <3.14"
	normalized := strings.ReplaceAll(branch, ",", " ")
	// Keep operator attached to version if separated by space, e.g. ">= 1.20" -> ">=1.20"
	rawTokens := strings.Fields(normalized)
	var tokens []string
	for i := 0; i < len(rawTokens); i++ {
		t := rawTokens[i]
		if (t == ">=" || t == "<=" || t == ">" || t == "<" || t == "=" || t == "==" || t == "^" || t == "~") && i+1 < len(rawTokens) {
			tokens = append(tokens, t+rawTokens[i+1])
			i++
			continue
		}
		tokens = append(tokens, t)
	}

	for _, tok := range tokens {
		ok, err := satisfiesSingle(v, tok)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func satisfiesSingle(v Version, tok string) (bool, error) {
	tok = strings.TrimSpace(tok)
	if tok == "" || tok == "*" || tok == "x" {
		return true, nil
	}

	switch {
	case strings.HasPrefix(tok, ">="):
		target, ok := Extract(tok[2:])
		if !ok {
			return false, fmt.Errorf("invalid constraint %q", tok)
		}
		return v.Compare(target) >= 0, nil
	case strings.HasPrefix(tok, "<="):
		target, ok := Extract(tok[2:])
		if !ok {
			return false, fmt.Errorf("invalid constraint %q", tok)
		}
		return v.Compare(target) <= 0, nil
	case strings.HasPrefix(tok, ">"):
		target, ok := Extract(tok[1:])
		if !ok {
			return false, fmt.Errorf("invalid constraint %q", tok)
		}
		return v.Compare(target) > 0, nil
	case strings.HasPrefix(tok, "<"):
		target, ok := Extract(tok[1:])
		if !ok {
			return false, fmt.Errorf("invalid constraint %q", tok)
		}
		return v.Compare(target) < 0, nil
	case strings.HasPrefix(tok, "=="):
		return matchExactOrWildcard(v, tok[2:])
	case strings.HasPrefix(tok, "="):
		return matchExactOrWildcard(v, tok[1:])
	case strings.HasPrefix(tok, "^"):
		return matchCaret(v, tok[1:])
	case strings.HasPrefix(tok, "~"):
		return matchTilde(v, tok[1:])
	default:
		return matchExactOrWildcard(v, tok)
	}
}

func matchExactOrWildcard(v Version, raw string) (bool, error) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if raw == "" || raw == "*" || raw == "x" {
		return true, nil
	}
	parts := strings.Split(raw, ".")
	if len(parts) == 1 || (len(parts) >= 2 && (parts[1] == "x" || parts[1] == "*")) {
		maj, err := strconv.Atoi(parts[0])
		if err != nil {
			return false, fmt.Errorf("invalid version %q", raw)
		}
		return v.Major == maj, nil
	}
	if len(parts) == 2 || (len(parts) >= 3 && (parts[2] == "x" || parts[2] == "*")) {
		maj, err1 := strconv.Atoi(parts[0])
		min, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			return false, fmt.Errorf("invalid version %q", raw)
		}
		return v.Major == maj && v.Minor == min, nil
	}
	target, ok := Extract(raw)
	if !ok {
		return false, fmt.Errorf("invalid version %q", raw)
	}
	return v.Compare(target) == 0, nil
}

func matchCaret(v Version, raw string) (bool, error) {
	target, ok := Extract(raw)
	if !ok {
		return false, fmt.Errorf("invalid caret constraint %q", raw)
	}
	if v.Compare(target) < 0 {
		return false, nil
	}
	if target.Major > 0 {
		return v.Major == target.Major, nil
	}
	if target.Minor > 0 {
		return v.Major == 0 && v.Minor == target.Minor, nil
	}
	return v.Major == 0 && v.Minor == 0 && v.Patch == target.Patch, nil
}

func matchTilde(v Version, raw string) (bool, error) {
	target, ok := Extract(raw)
	if !ok {
		return false, fmt.Errorf("invalid tilde constraint %q", raw)
	}
	if v.Compare(target) < 0 {
		return false, nil
	}
	return v.Major == target.Major && v.Minor == target.Minor, nil
}
