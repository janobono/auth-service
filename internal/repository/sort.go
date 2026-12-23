package repository

import (
	"strings"

	"github.com/janobono/auth-service/internal/common"
)

// orderBy builds an order by clause from a client supplied sort such as
// "email desc, id". The value ends up in the SQL text, so only the listed columns
// and directions are accepted. Anything else results in the default order.
func orderBy(sort string, columns map[string]string, defaultOrder string) string {
	parts := common.SplitWithoutBlank(sort, ",")
	if len(parts) == 0 {
		return defaultOrder
	}

	result := make([]string, 0, len(parts))
	for _, part := range parts {
		fields := strings.Fields(strings.ToLower(part))
		if len(fields) > 2 {
			return defaultOrder
		}

		column, ok := columns[fields[0]]
		if !ok {
			return defaultOrder
		}

		direction := "asc"
		if len(fields) == 2 {
			direction = fields[1]
		}
		if direction != "asc" && direction != "desc" {
			return defaultOrder
		}

		result = append(result, column+" "+direction)
	}

	return strings.Join(result, ", ")
}
