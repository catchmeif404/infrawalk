// Package secrets finds values that look like credentials. infrawalk files
// hold names, never secret values: a match is always an error.
package secrets

import (
	"regexp"
	"unicode"
)

// Finding is one match: which rule matched.
type Finding struct {
	Rule string
}

type rule struct {
	name  string
	re    *regexp.Regexp
	check func(match string) bool
}

var rules = []rule{
	{name: "full AWS access key ID (keep at most the first 8 characters)", re: regexp.MustCompile(`\b(AKIA|ASIA)[A-Z0-9]{16}\b`)},
	// A secret access key is 40 characters of [A-Za-z0-9/+] ("=" never occurs
	// in it, so KEY=value still matches). Long plain words and paths fit the
	// same class, so the candidate must mix upper case, lower case and digits
	// like real keys do.
	{name: "AWS secret access key (40 characters)", re: regexp.MustCompile(`(^|[^A-Za-z0-9/+])([A-Za-z0-9/+]{40})($|[^A-Za-z0-9/+])`), check: mixedCase},
	{name: "private key", re: regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
	{name: "GitHub token", re: regexp.MustCompile(`\b(ghp|gho|ghs|ghu|ghr|github_pat)_[A-Za-z0-9_]{20,}`)},
	{name: "Slack token", re: regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`)},
	{name: "Supabase access token", re: regexp.MustCompile(`\bsbp_[a-f0-9]{40}\b`)},
	{name: "Supabase secret key", re: regexp.MustCompile(`\bsb_secret_[A-Za-z0-9_-]{20,}`)},
	{name: "JWT", re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{5,}`)},
	{name: "pre-signed URL", re: regexp.MustCompile(`(?i)X-Amz-(Signature|Credential)=`)},
}

// Find returns every rule that matches s.
func Find(s string) []Finding {
	var out []Finding
	for _, r := range rules {
		if r.check == nil {
			if r.re.MatchString(s) {
				out = append(out, Finding{Rule: r.name})
			}
			continue
		}
		for _, m := range r.re.FindAllStringSubmatch(s, -1) {
			if r.check(m[2]) {
				out = append(out, Finding{Rule: r.name})
				break
			}
		}
	}
	return out
}

func mixedCase(s string) bool {
	var upper, lower, digit bool
	for _, c := range s {
		switch {
		case unicode.IsUpper(c):
			upper = true
		case unicode.IsLower(c):
			lower = true
		case unicode.IsDigit(c):
			digit = true
		}
	}
	return upper && lower && digit
}
