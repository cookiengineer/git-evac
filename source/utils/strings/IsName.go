package strings

import std_strings "strings"

// IsName validates owner, repository, identity, remote and service names.
// It intentionally supports common real-world Git hosting names (letters in
// both cases, digits, dots, hyphens and underscores) while rejecting traversal,
// whitespace, control characters and names that could be interpreted as flags.
func IsName(name string) bool {

	if name == "" || len(name) > 100 {
		return false
	}

	if name == "." || name == ".." {
		return false
	}

	if name[0] == '-' || name[0] == '.' || name[0] == '_' {
		return false
	}

	for n := 0; n < len(name); n++ {

		chr := name[n]

		if chr >= 'a' && chr <= 'z' {
			continue
		} else if chr >= 'A' && chr <= 'Z' {
			continue
		} else if chr >= '0' && chr <= '9' {
			continue
		} else if chr == '.' || chr == '-' || chr == '_' {
			continue
		}

		return false

	}

	if std_strings.HasSuffix(name, ".") || std_strings.HasSuffix(name, "-") || std_strings.HasSuffix(name, "_") {
		return false
	}

	normalized := std_strings.ToLower(name)

	if isOffensiveName(normalized) == true {
		return false
	}

	return true

}
