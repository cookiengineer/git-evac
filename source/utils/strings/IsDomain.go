package strings

import std_strings "strings"

func IsDomain(value string) bool {

	if value == "" || len(value) > 253 {
		return false
	}

	labels := std_strings.Split(value, ".")

	if len(labels) < 1 {
		return false
	}

	for _, label := range labels {

		if label == "" || len(label) > 63 {
			return false
		}

		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}

		for i := 0; i < len(label); i++ {
			chr := label[i]
			if chr >= 'a' && chr <= 'z' {
				continue
			} else if chr >= 'A' && chr <= 'Z' {
				continue
			} else if chr >= '0' && chr <= '9' {
				continue
			} else if chr == '-' {
				continue
			}
			return false
		}

	}

	return true

}
