package strings

import std_strings "strings"

func IsEmail(value string) bool {

	if value == "" || len(value) > 254 {
		return false
	}

	if std_strings.Count(value, "@") != 1 {
		return false
	}

	parts := std_strings.Split(value, "@")

	if len(parts) != 2 {
		return false
	}

	local := parts[0]
	domain := parts[1]

	if local == "" || len(local) > 64 || domain == "" {
		return false
	}

	if local[0] == '.' || local[len(local)-1] == '.' || std_strings.Contains(local, "..") {
		return false
	}

	for i := 0; i < len(local); i++ {
		chr := local[i]
		if chr >= 'a' && chr <= 'z' {
			continue
		} else if chr >= 'A' && chr <= 'Z' {
			continue
		} else if chr >= '0' && chr <= '9' {
			continue
		} else if chr == '.' || chr == '!' || chr == '#' || chr == '$' || chr == '%' ||
			chr == '&' || chr == '\'' || chr == '*' || chr == '+' || chr == '-' ||
			chr == '/' || chr == '=' || chr == '?' || chr == '^' || chr == '_' ||
			chr == '`' || chr == '{' || chr == '|' || chr == '}' || chr == '~' {
			continue
		}
		return false
	}

	if !IsDomain(domain) {
		return false
	}

	return true

}
