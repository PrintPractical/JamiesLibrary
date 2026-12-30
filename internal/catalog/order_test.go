package catalog

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"jamieslibrary/internal/apperr"
)

var allOrders = []Order{OrderTitle, OrderAuthor, OrderNewest}

func searchIn(t *testing.T, s *Service, q string, loc int64, o Order, page int) SearchResult {
	t.Helper()
	r, err := s.Search(ctx, q, loc, o, page)
	if err != nil {
		t.Fatalf("Search(%q, %d, %q, %d): %v", q, loc, o, page, err)
	}
	return r
}

func wantTitles(t *testing.T, what string, r SearchResult, want ...string) {
	t.Helper()
	if got := titles(r); !slices.Equal(got, want) || r.Total != len(want) {
		t.Errorf("%s: %v (total %d); want %v", what, got, r.Total, want)
	}
}

func TestAuthorKey(t *testing.T) {
	for author, want := range map[string]string{
		"Jane Austen":            "austen\njane",
		"Austen, Jane":           "austen\njane",
		"JANE AUSTEN":            "austen\njane",
		"  Jane   Austen  ":      "austen\njane",
		"Austen ,  Jane":         "austen\njane",
		", Jane Austen":          "austen\njane",
		", Austen, Jane":         "austen\njane",
		"Austen,":                "austen\n",
		"Plato":                  "plato\n",
		"Ursula K. Le Guin":      "guin\nursula k. le",
		"Le Guin, Ursula K.":     "le guin\nursula k.",
		"King, Martin, Jr.":      "king\nmartin, jr.",
		"Émile Zola":             "zola\némile",
		"Jane Austen\nAnn Other": "austen\njane", // only the first author counts
		",":                      "",
		"":                       "",
	} {
		if got := authorKey(cleanBook{title: "A, Title", authors: []string{author}}.searchText()); got != want {
			t.Errorf("authorKey of %q = %q; want %q", author, got, want)
		}
	}
	for _, text := range []string{"", "a title only"} {
		if got := authorKey(text); got != "" {
			t.Errorf("authorKey(%q) = %q; want nothing", text, got)
		}
	}
}

func TestSearchOrders(t *testing.T) {
	s := newService(t, nil)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	study := location(t, s, "Study")
	ids := map[string]int64{}
	for _, b := range []struct {
		title, author string
		loc           int64
	}{
		{"Persuasion", "Austen, Jane", study.ID},
		{"The Dispossessed", "Ursula K. Le Guin", study.ID},
		{"Emma", "Jane Austen", study.ID},
		{"The Republic", "PLATO", 1},
		{"The Hobbit", "J. R. R. Tolkien", study.ID},
		{"A Wizard of Earthsea", "Ursula K. Le Guin", 1},
	} {
		now = now.Add(time.Hour)
		book := add(t, s, b.title, b.author)
		addCopy(t, s, book.ID, CopyInput{LocationID: b.loc})
		ids[b.title] = book.ID
	}

	byTitle := []string{"A Wizard of Earthsea", "Emma", "Persuasion", "The Dispossessed", "The Hobbit", "The Republic"}
	wantTitles(t, "no order", searchIn(t, s, "", 0, "", 1), byTitle...)
	wantTitles(t, "title", searchIn(t, s, "", 0, OrderTitle, 1), byTitle...)
	wantTitles(t, "author", searchIn(t, s, "", 0, OrderAuthor, 1),
		"Emma", "Persuasion", "A Wizard of Earthsea", "The Dispossessed", "The Republic", "The Hobbit")
	newest := []string{"A Wizard of Earthsea", "The Hobbit", "The Republic", "Emma", "The Dispossessed", "Persuasion"}
	wantTitles(t, "newest", searchIn(t, s, "", 0, OrderNewest, 1), newest...)

	// Together with a location, and with a search word as well.
	wantTitles(t, "author in the study", searchIn(t, s, "", study.ID, OrderAuthor, 1),
		"Emma", "Persuasion", "The Dispossessed", "The Hobbit")
	wantTitles(t, "title, the, in the study", searchIn(t, s, "the", study.ID, OrderTitle, 1), "The Dispossessed", "The Hobbit")
	wantTitles(t, "author, the, in the study", searchIn(t, s, "the", study.ID, OrderAuthor, 1), "The Dispossessed", "The Hobbit")
	wantTitles(t, "newest, the, in the study", searchIn(t, s, "the", study.ID, OrderNewest, 1), "The Hobbit", "The Dispossessed")

	// A further copy of an old book does not make it a new one.
	now = now.Add(time.Hour)
	addCopy(t, s, ids["Persuasion"], CopyInput{LocationID: 1})
	wantTitles(t, "newest after a further copy", searchIn(t, s, "", 0, OrderNewest, 1), newest...)

	// A book whose author is corrected moves, and stays as old as it was.
	if _, err := s.UpdateBook(ctx, 1, ids["Emma"], BookInput{Title: "Emma", Authors: []string{"Emile Zola"}}); err != nil {
		t.Fatal(err)
	}
	wantTitles(t, "author after an update", searchIn(t, s, "", 0, OrderAuthor, 1),
		"Persuasion", "A Wizard of Earthsea", "The Dispossessed", "The Republic", "The Hobbit", "Emma")
	wantTitles(t, "newest after an update", searchIn(t, s, "", 0, OrderNewest, 1), newest...)
}

func TestSearchRefusesAnUnknownOrder(t *testing.T) {
	s := newService(t, nil)
	for _, o := range []Order{"bogus", "Title", "title, id", "id; DROP TABLE books"} {
		_, err := s.Search(ctx, "", 0, o, 1)
		wantField(t, err, apperr.Invalid, "sort")
	}
}

// Books that an order cannot tell apart still have one place each: no page repeats or loses one.
func TestSearchPagesHoldEveryBookOnce(t *testing.T) {
	s := newService(t, nil)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	const n = 120
	for i := 0; i < n; i++ {
		add(t, s, fmt.Sprintf("Same title %d", i%2), "Same Author")
	}
	for _, o := range allOrders {
		seen := map[int64]bool{}
		for page := 1; page <= 3; page++ {
			for _, b := range searchIn(t, s, "same", 0, o, page).Books {
				if seen[b.ID] {
					t.Errorf("order %s: book %d appears twice", o, b.ID)
				}
				seen[b.ID] = true
			}
		}
		if len(seen) != n {
			t.Errorf("order %s: the pages hold %d books, want %d", o, len(seen), n)
		}
	}
}

func TestUnknownOrderIsExplained(t *testing.T) {
	_, err := Order("bogus").sql()
	e, ok := apperr.As(err)
	if !ok {
		t.Fatalf("error = %v", err)
	}
	for _, o := range allOrders {
		if !strings.Contains(e.Message, string(o)) {
			t.Errorf("message %q does not name %s", e.Message, o)
		}
	}
}
