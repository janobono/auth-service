package common

import (
	"strings"
	"uuid"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"golang.org/x/text/unicode/norm"
)

func SplitWithoutBlank(value, separator string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}

	return FilterBlank(strings.Split(value, separator))
}

func FilterBlank(values []string) []string {
	result := make([]string, 0, len(values))

	for _, part := range values {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}

	return result
}

func Deduplicate(values []string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0, len(values))

	for _, v := range values {
		if _, exists := seen[v]; !exists {
			seen[v] = struct{}{}
			result = append(result, v)
		}
	}

	return result
}

func ToDf(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}

	var result strings.Builder
	for _, r := range text {
		normalized := norm.NFD.String(string(r))
		if len(normalized) > 1 {
			result.WriteRune(rune(normalized[0]))
		} else {
			result.WriteRune(r)
		}
	}

	return result.String()
}

func ToScDf(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(ToDf(text)))
}

func PtrToString(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

func StringToOpenapiUUID(s string) (*openapi_types.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, err
	}

	result := openapi_types.UUID(id)
	return &result, nil
}
