package repository

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOrderBy(t *testing.T) {
	for _, tt := range []struct{ input, expected string }{
		{"", "u.email asc"},
		{"email DESC", "u.email desc"},
		{"createdAt", "u.created_at asc"},
		{"created_at\tDESC, email ASC", "u.created_at desc, u.email asc"},
		{"unknown DESC", "u.email asc"},
		{"password", "u.email asc"},
		{"email INVALID", "u.email asc"},
		{"email DESC; drop table users --", "u.email asc"},
		{"(select 1)", "u.email asc"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			require.Equal(t, tt.expected, orderBy(tt.input, userSortColumns, userDefaultOrder))
		})
	}
}
