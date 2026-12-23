package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/janobono/auth-service/generated/sqlc"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/db"
)

const authorityDefaultOrder = "a.authority asc"

var authoritySortColumns = map[string]string{
	"id":        "a.id",
	"authority": "a.authority",
}

type AuthorityRepository interface {
	AddAuthority(ctx context.Context, data *AuthorityData) (*Authority, error)
	CountById(ctx context.Context, id pgtype.UUID) (int64, error)
	CountByAuthority(ctx context.Context, authority string) (int64, error)
	CountByAuthorityAndNotId(ctx context.Context, authority string, id pgtype.UUID) (int64, error)
	DeleteAuthorityById(ctx context.Context, id pgtype.UUID) error
	GetAllAuthorities(ctx context.Context) ([]*Authority, error)
	GetAuthorityById(ctx context.Context, id pgtype.UUID) (*Authority, error)
	GetAuthorityByAuthority(ctx context.Context, authority string) (*Authority, error)
	SearchAuthorities(ctx context.Context, criteria *SearchAuthoritiesCriteria, pageable *common.Pageable) (*common.Page[*Authority], error)
	SetAuthority(ctx context.Context, id pgtype.UUID, data *AuthorityData) (*Authority, error)
}

var _ AuthorityRepository = (*authorityRepository)(nil)

type authorityRepository struct {
	dataSource *db.DataSource
}

func NewAuthorityRepository(dataSource *db.DataSource) AuthorityRepository {
	return &authorityRepository{dataSource}
}

func (a *authorityRepository) AddAuthority(ctx context.Context, data *AuthorityData) (*Authority, error) {
	authority, err := a.dataSource.Queries.AddAuthority(ctx, sqlc.AddAuthorityParams{
		ID:        common.NewUUID(),
		Authority: data.Authority,
	})

	if err != nil {
		return nil, err
	}

	return toAuthority(&authority), nil
}

func (a *authorityRepository) CountById(ctx context.Context, id pgtype.UUID) (int64, error) {
	return a.dataSource.Queries.CountAuthoritiesById(ctx, id)
}

func (a *authorityRepository) CountByAuthority(ctx context.Context, authority string) (int64, error) {
	return a.dataSource.Queries.CountAuthoritiesByAuthority(ctx, authority)
}

func (a *authorityRepository) CountByAuthorityAndNotId(ctx context.Context, authority string, id pgtype.UUID) (int64, error) {
	return a.dataSource.Queries.CountAuthoritiesByAuthorityNotId(ctx, sqlc.CountAuthoritiesByAuthorityNotIdParams{
		Authority: authority,
		ID:        id,
	})
}

func (a *authorityRepository) DeleteAuthorityById(ctx context.Context, id pgtype.UUID) error {
	return a.dataSource.Queries.DeleteAuthorityById(ctx, id)
}

func (a *authorityRepository) GetAllAuthorities(ctx context.Context) ([]*Authority, error) {
	authorities, err := a.dataSource.Queries.GetAllAuthorities(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]*Authority, len(authorities))
	for index, authority := range authorities {
		result[index] = toAuthority(&authority)
	}
	return result, nil
}

func (a *authorityRepository) GetAuthorityById(ctx context.Context, id pgtype.UUID) (*Authority, error) {
	dbAuthority, err := a.dataSource.Queries.GetAuthorityById(ctx, id)

	if err != nil {
		return nil, err
	}

	return toAuthority(&dbAuthority), nil
}

func (a *authorityRepository) GetAuthorityByAuthority(ctx context.Context, authority string) (*Authority, error) {
	dbAuthority, err := a.dataSource.Queries.GetAuthorityByAuthority(ctx, authority)

	if err != nil {
		return nil, err
	}

	return toAuthority(&dbAuthority), nil
}

func (a *authorityRepository) SearchAuthorities(ctx context.Context, criteria *SearchAuthoritiesCriteria, pageable *common.Pageable) (*common.Page[*Authority], error) {
	totalRows, err := a.countAuthorities(ctx, criteria)

	if err != nil {
		return nil, err
	}

	content, err := a.searchAuthorities(ctx, criteria, pageable)

	if err != nil {
		return nil, err
	}

	return common.NewPage(pageable, totalRows, content), nil
}

func (a *authorityRepository) SetAuthority(ctx context.Context, id pgtype.UUID, data *AuthorityData) (*Authority, error) {
	authority, err := a.dataSource.Queries.SetAuthority(ctx, sqlc.SetAuthorityParams{
		ID:        id,
		Authority: data.Authority,
	})

	if err != nil {
		return nil, err
	}

	return toAuthority(&authority), nil
}

func (a *authorityRepository) countAuthorities(ctx context.Context, criteria *SearchAuthoritiesCriteria) (int64, error) {
	var query strings.Builder
	query.WriteString("select count(*) from authority a")

	paramIndex := 1
	conditions, parameters := a.buildSearchQueryParts(criteria, &paramIndex)

	if len(conditions) > 0 {
		query.WriteString(" where ")
		query.WriteString(strings.Join(conditions, " and "))
	}

	row := a.dataSource.Pool.QueryRow(ctx, query.String(), parameters...)
	var count int64
	err := row.Scan(&count)
	return count, err
}

func (a *authorityRepository) searchAuthorities(ctx context.Context, criteria *SearchAuthoritiesCriteria, pageable *common.Pageable) ([]*Authority, error) {
	var query strings.Builder
	query.WriteString("select a.id, a.authority from authority a")

	paramIndex := 1
	conditions, parameters := a.buildSearchQueryParts(criteria, &paramIndex)

	if len(conditions) > 0 {
		query.WriteString(" where ")
		query.WriteString(strings.Join(conditions, " and "))
	}

	query.WriteString(" order by " + orderBy(pageable.Sort, authoritySortColumns, authorityDefaultOrder))
	fmt.Fprintf(&query, " limit %d offset %d", pageable.Limit(), pageable.Offset())

	rows, err := a.dataSource.Pool.Query(ctx, query.String(), parameters...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var content []*Authority
	for rows.Next() {
		var authority sqlc.Authority
		if err := rows.Scan(
			&authority.ID,
			&authority.Authority,
		); err != nil {
			return nil, err
		}
		content = append(content, toAuthority(&authority))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return content, nil
}

func (a *authorityRepository) buildSearchQueryParts(criteria *SearchAuthoritiesCriteria, paramIndex *int) (conditions []string, parameters []any) {
	conditions = []string{}
	parameters = []any{}

	searchValues := common.SplitWithoutBlank(common.ToScDf(criteria.SearchField), " ")
	if len(searchValues) > 0 {
		if cond, params := a.buildKeySearchConditions(searchValues, paramIndex); cond != "" {
			conditions = append(conditions, cond)
			parameters = append(parameters, params...)
		}
	}

	return conditions, parameters
}

func (a *authorityRepository) buildKeySearchConditions(values []string, paramIndex *int) (string, []any) {
	if len(values) == 0 {
		return "", nil
	}

	var sb strings.Builder
	params := make([]any, 0, len(values))

	sb.WriteString("(")
	for i, val := range values {
		if i > 0 {
			sb.WriteString(" or ")
		}
		fmt.Fprintf(&sb, "unaccent(a.authority) ilike $%d", *paramIndex)
		params = append(params, "%"+val+"%")
		*paramIndex++
	}
	sb.WriteString(")")

	return sb.String(), params
}
