package catalog

import (
	"strings"
	"unicode"

	"jamieslibrary/internal/apperr"
	"jamieslibrary/internal/store"
)

// Order is the order a search lists books in. Empty means OrderTitle.
type Order string

const (
	OrderTitle  Order = "title"  // A to Z
	OrderAuthor Order = "author" // A to Z by the first author's last name
	OrderNewest Order = "newest" // the book added last comes first; its copies do not count
)

// sql returns the ORDER BY terms for o. Each ends in the id, so that books
// alike in all else keep one place and no page repeats or loses one.
func (o Order) sql() (string, error) {
	switch o {
	case "", OrderTitle:
		return "search_text, id", nil
	case OrderAuthor:
		return "author_key(search_text), search_text, id", nil
	case OrderNewest:
		return "created_at DESC, id DESC", nil
	}
	return "", apperr.OnField(apperr.Invalid, "sort", "Books can be sorted by title, author or newest.")
}

func init() {
	store.RegisterTextFunc("author_key", authorKey)
}

// authorKey returns what a book sorts under by author, from its search text
// (see searchText): the first author's last name, a line break, then the rest
// of the name. The last name is the part before a comma, otherwise the last
// word, so "Austen, Jane" and "Jane Austen" have the same key.
func authorKey(searchText string) string {
	_, authors, _ := strings.Cut(searchText, "\n")
	name, _, _ := strings.Cut(authors, "\n")
	name = strings.TrimLeftFunc(name, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	last, rest, comma := strings.Cut(name, ",")
	lastWords, restWords := strings.Fields(last), strings.Fields(rest)
	if len(lastWords) == 0 {
		return ""
	}
	if !comma {
		n := len(lastWords) - 1
		lastWords, restWords = lastWords[n:], lastWords[:n]
	}
	return strings.Join(lastWords, " ") + "\n" + strings.Join(restWords, " ")
}
