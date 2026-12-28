package models

import (
	"strings"

	"go.laravel.com/model"
)

// Containing keeps the rows with text anywhere in one of the columns, ignoring case.
func Containing[T any](text string, columns ...string) func(*model.Builder[T]) *model.Builder[T] {
	return func(query *model.Builder[T]) *model.Builder[T] {
		return query.WhereGroup(func(q *model.Builder[T]) *model.Builder[T] {
			for _, column := range columns {
				q = q.OrWhereGroup(func(q *model.Builder[T]) *model.Builder[T] {
					return q.WhereContains(column, text)
				})
			}

			return q
		})
	}
}

var likeEscapes = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// LikePattern is typed text as it's written in a like pattern, where % and _ would match anything.
func LikePattern(text string) string { return likeEscapes.Replace(text) }
