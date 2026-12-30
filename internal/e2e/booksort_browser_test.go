package e2e

// Searching, narrowing and sorting the books (CAT-2, CAT-8) in a real browser: Browse as
// a patron and as a visitor, and Catalog as a librarian, against a real installation, at a
// phone's width and a desktop's. The server's orders and the page's search bar are proven
// together here: what is compared is the list of titles on the screen.
//
// They need Node 22+ and Chromium and a built web app (see browser_test.go);
// without them they skip.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"jamieslibrary/internal/testutil"
)

// bookList is what a page with the shared search bar shows. A list that is not there is null.
type bookList struct {
	Address   string
	Q         string
	Location  *string // what is chosen, as it reads
	Sort      *string
	Locations []string
	Sorts     []string
	Page      string
	Titles    []string
	Fits      bool
}

// choice is what a person reads as chosen in one of the lists.
func choice(s *string) string {
	if s == nil {
		return "(no such list)"
	}
	return *s
}

// listed waits until the page is at address with its books loaded and nothing on it has changed
// for a moment, and keeps what it shows. If that never comes, it keeps what is there instead.
func listed(as, address string) map[string]any {
	return eval(as, fmt.Sprintf(`(async () => {
  const look = () => {
    const list = (id) => document.getElementById(id);
    const chosen = (el) => el && el.selectedOptions[0].textContent;
    const options = (el) => el && [...el.options].map((o) => o.textContent);
    return {
      address: location.pathname + location.search,
      q: list("books-q")?.value ?? "",
      location: chosen(list("books-location")), sort: chosen(list("books-sort")),
      locations: options(list("books-location")), sorts: options(list("books-sort")),
      page: document.querySelector("nav.pager span")?.textContent ?? "",
      titles: [...document.querySelectorAll("ul.books .book-title")].map((e) => e.textContent),
      fits: %s,
    };
  };
  let before = "", same = 0;
  for (let i = 0; i < 150 && same < 4; i++) {
    await new Promise((r) => setTimeout(r, 100));
    const seen = look(), now = JSON.stringify(seen);
    same = now === before && seen.address === %q && !document.body.innerText.includes("Loading") ? same + 1 : 0;
    before = now;
  }
  return look();
})()`, noSideways, address))
}

func (v scanVisit) list(t *testing.T, as string) bookList {
	t.Helper()
	b, _ := json.Marshal(v.Evals[as])
	var out bookList
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("the list %v: %v", v.Evals[as], err)
	}
	return out
}

// choose chooses the option that reads option in the list with this id.
func choose(id, option string) map[string]any {
	return eval("picked", fmt.Sprintf(`(() => {
  const el = document.getElementById(%q);
  const o = [...(el?.options ?? [])].find((o) => o.textContent === %q);
  if (!o) throw new Error("cannot choose " + %[2]q + " in " + %[1]q);
  el.value = o.value;
  el.dispatchEvent(new Event("change", { bubbles: true }));
  return true;
})()`, id, option))
}

func openBook(title string) map[string]any {
	return eval("opened", fmt.Sprintf(`(() => {
  const a = [...document.querySelectorAll("a.book-row")].find((a) => a.querySelector(".book-title").textContent === %q);
  if (!a) throw new Error("no book " + %[1]q);
  a.click();
  return true;
})()`, title))
}

func goBack() map[string]any { return eval("went", `(history.back(), true)`) }

const (
	allLocations = "All locations"
	byTitle      = "Title (A to Z)"
	byAuthor     = "Author (A to Z)"
	byNewest     = "Newest addition"
)

// sortShelf is a library whose books were added in an order that is neither that of their
// titles nor that of their authors.
type sortShelf struct {
	s           *testutil.Server
	root        *who
	attic, main int64
}

// The order of the shelf's six books, each way.
var (
	titleOrder  = []string{"A Wizard of Earthsea", "Emma", "Northanger Abbey", "Persuasion", "Republic", "The Dispossessed"}
	authorOrder = []string{"Emma", "Northanger Abbey", "Persuasion", "A Wizard of Earthsea", "The Dispossessed", "Republic"} // Austen, (Le) Guin, Plato
	newestOrder = []string{"Persuasion", "A Wizard of Earthsea", "Northanger Abbey", "The Dispossessed", "Emma", "Republic"}
)

func newSortShelf(t *testing.T) *sortShelf {
	t.Helper()
	s, root := install(t, nil)
	sh := &sortShelf{s: s, root: root}
	sh.attic = idOf(root.want(201, "POST", "/api/locations", map[string]string{"name": "Attic"}), "id")
	sh.main = idOf(root.want(201, "POST", "/api/locations", map[string]string{"name": "Main hall"}), "id")
	republic := sh.add("Republic", "Plato", sh.main)
	sh.add("Emma", "Jane Austen", sh.attic)
	sh.add("The Dispossessed", "Ursula K. Le Guin", sh.main)
	sh.add("Northanger Abbey", "Austen, Jane", sh.main)
	sh.add("A Wizard of Earthsea", "Ursula K. Le Guin", sh.attic)
	sh.add("Persuasion", "Jane Austen", sh.main)
	sh.copy(republic, sh.attic) // a further copy: the book itself is still the oldest
	root.member("patron", "pat")
	root.member("librarian", "lib")
	root.want(200, "PUT", "/api/admin/settings", map[string]any{"public_catalog": true})
	return sh
}

func (sh *sortShelf) add(title, author string, location int64) int64 {
	id := idOf(sh.root.want(201, "POST", "/api/books", map[string]any{"title": title, "authors": []string{author}}), "id")
	sh.copy(id, location)
	return id
}

func (sh *sortShelf) copy(book, location int64) {
	sh.root.want(201, "POST", fmt.Sprintf("/api/books/%d/copies", book), map[string]any{"location_id": location, "condition": "good"})
}

// at runs the steps as user ("" for a visitor) and checks what holds for every page.
func (sh *sortShelf) at(t *testing.T, user string, width int, steps ...step) scanReport {
	t.Helper()
	rep := scanBrowseWith(t, sh.s.URL, user, camera{}, map[string]any{"width": width, "height": 800}, steps...)
	if len(rep.Blocked) > 0 {
		t.Errorf("requests left the installation: %v", rep.Blocked)
	}
	for _, c := range rep.Console {
		// A visitor is told "not signed in" by the browser's own log: the app asks who it is first.
		if user == "" && strings.Contains(c, "401 (Unauthorized)") && strings.HasSuffix(c, "/api/me") {
			continue
		}
		t.Errorf("the page reported: %s", c)
	}
	return rep
}

// sortPages are the two pages with the search bar, each as the person it is for.
var sortPages = []struct{ path, user string }{{"/browse", "pat"}, {"/catalog", "lib"}}

func (sh *sortShelf) forPages(t *testing.T, f func(t *testing.T, path, user string, width int)) {
	for _, p := range sortPages {
		for _, w := range widths {
			t.Run(fmt.Sprintf("%s %dpx", p.path[1:], w), func(t *testing.T) { f(t, p.path, p.user, w) })
		}
	}
}

func (l bookList) want(t *testing.T, what, address, q, location, sort string, titles []string) {
	t.Helper()
	if l.Address != address || l.Q != q || choice(l.Location) != location || choice(l.Sort) != sort {
		t.Errorf("%s: at %s with %q in the box, %s, %s; want %s with %q, %s, %s", what,
			l.Address, l.Q, choice(l.Location), choice(l.Sort), address, q, location, sort)
	}
	if !reflect.DeepEqual(l.Titles, titles) {
		t.Errorf("%s: the books are %q, want %q", what, l.Titles, titles)
	}
	if !l.Fits {
		t.Errorf("%s: the page scrolls sideways", what)
	}
}

// Both pages offer the same choices and put the same books in the same order, also with a
// location and a word to search for.
func (sh *sortShelf) testOrders(t *testing.T) {
	sh.forPages(t, func(t *testing.T, path, user string, width int) {
		loc := fmt.Sprintf("location=%d", sh.main)
		v := sh.at(t, user, width, at(path,
			listed("title", path),
			choose("books-sort", byAuthor), listed("author", path+"?sort=author"),
			choose("books-sort", byNewest), listed("newest", path+"?sort=newest"),
			choose("books-location", "Main hall"), listed("main", path+"?"+loc+"&sort=newest"),
			map[string]any{"type": map[string]any{"selector": "#books-q", "text": "austen"}},
			listed("word", path+"?q=austen&"+loc+"&sort=newest"),
			choose("books-sort", byAuthor), listed("wordByAuthor", path+"?q=austen&"+loc+"&sort=author"),
			choose("books-sort", byTitle), listed("wordByTitle", path+"?q=austen&"+loc),
		)).Visits[0]

		first := v.list(t, "title")
		if want := []string{allLocations, "Attic", "Main hall", "Main shelf"}; !reflect.DeepEqual(first.Locations, want) { // Main shelf comes with every library
			t.Errorf("the locations offered are %q, want %q", first.Locations, want)
		}
		if want := []string{byTitle, byAuthor, byNewest}; !reflect.DeepEqual(first.Sorts, want) {
			t.Errorf("the orders offered are %q, want %q", first.Sorts, want)
		}
		first.want(t, "by title", path, "", allLocations, byTitle, titleOrder)
		v.list(t, "author").want(t, "by author", path+"?sort=author", "", allLocations, byAuthor, authorOrder)
		v.list(t, "newest").want(t, "by newest", path+"?sort=newest", "", allLocations, byNewest, newestOrder)
		v.list(t, "main").want(t, "one location", path+"?"+loc+"&sort=newest", "", "Main hall", byNewest,
			[]string{"Persuasion", "Northanger Abbey", "The Dispossessed", "Republic"})
		v.list(t, "word").want(t, "location, word and newest", path+"?q=austen&"+loc+"&sort=newest", "austen", "Main hall", byNewest,
			[]string{"Persuasion", "Northanger Abbey"})
		v.list(t, "wordByAuthor").want(t, "location, word and author", path+"?q=austen&"+loc+"&sort=author", "austen", "Main hall", byAuthor,
			[]string{"Northanger Abbey", "Persuasion"})
		v.list(t, "wordByTitle").want(t, "location, word and title", path+"?q=austen&"+loc, "austen", "Main hall", byTitle,
			[]string{"Northanger Abbey", "Persuasion"})
	})
}

// Back from a book brings back the search as it was; back once more undoes the last choice only.
func (sh *sortShelf) testBack(t *testing.T) {
	inMain := []string{"Northanger Abbey", "Persuasion", "Republic", "The Dispossessed"}
	inMainByAuthor := []string{"Northanger Abbey", "Persuasion", "The Dispossessed", "Republic"}
	sh.forPages(t, func(t *testing.T, path, user string, width int) {
		located := fmt.Sprintf("%s?location=%d", path, sh.main)
		v := sh.at(t, user, width, at(path,
			listed("start", path),
			choose("books-location", "Main hall"), listed("located", located),
			choose("books-sort", byAuthor), listed("sorted", located+"&sort=author"),
			openBook("The Dispossessed"), sleepMs(1000), eval("book", `location.pathname + " " + document.querySelectorAll("ul.books").length`),
			goBack(), listed("back", located+"&sort=author"),
			goBack(), listed("backAgain", located),
		)).Visits[0]
		if b := v.str("book"); !strings.Contains(b, "/books/") || !strings.HasSuffix(b, " 0") {
			t.Fatalf("the book did not open: at %s", b)
		}
		v.list(t, "located").want(t, "location chosen", located, "", "Main hall", byTitle, inMain)
		v.list(t, "sorted").want(t, "order chosen", located+"&sort=author", "", "Main hall", byAuthor, inMainByAuthor)
		v.list(t, "back").want(t, "back from the book", located+"&sort=author", "", "Main hall", byAuthor, inMainByAuthor)
		v.list(t, "backAgain").want(t, "back once more", located, "", "Main hall", byTitle, inMain)
	})
}

// A visitor can sort, but is not shown locations and cannot filter by one through the address.
func (sh *sortShelf) testVisitor(t *testing.T) {
	for _, width := range widths {
		t.Run(fmt.Sprintf("%dpx", width), func(t *testing.T) {
			bookmark := fmt.Sprintf("/browse?location=%d&sort=author", sh.attic)
			rep := sh.at(t, "", width,
				at("/browse", listed("title", "/browse"), choose("books-sort", byNewest), listed("newest", "/browse?sort=newest")),
				at(bookmark, listed("located", bookmark)))
			const none = "(no such list)"
			rep.Visits[0].list(t, "title").want(t, "by title", "/browse", "", none, byTitle, titleOrder)
			rep.Visits[0].list(t, "newest").want(t, "by newest", "/browse?sort=newest", "", none, byNewest, newestOrder)
			rep.Visits[1].list(t, "located").want(t, "a location in the address", bookmark, "", none, byAuthor, authorOrder)
			asked := false
			for _, c := range rep.Calls {
				asked = asked || strings.HasPrefix(c, "GET /api/public/books?")
				if strings.Contains(c, "/api/locations") || strings.Contains(c, "/api/") && strings.Contains(c, "location=") {
					t.Errorf("a visitor's page asked for %s", c)
				}
			}
			if !asked {
				t.Errorf("the record of calls holds no search, so it proves nothing: %v", rep.Calls)
			}
		})
	}
}

// With more than one page of books, a new order starts at page 1, and no book is lost or shown
// twice between the pages. This adds the books it needs, so it runs last.
func (sh *sortShelf) testPages(t *testing.T) {
	all := []string{"Northanger Abbey", "Persuasion", "Republic", "The Dispossessed"} // in the main hall
	for i := 1; i <= 55; i++ {
		title := fmt.Sprintf("Filler %02d", i)
		sh.add(title, "Many Books", sh.main)
		all = append(all, title)
	}
	slices.Sort(all)
	sh.forPages(t, func(t *testing.T, path, user string, width int) {
		located := fmt.Sprintf("%s?location=%d", path, sh.main)
		v := sh.at(t, user, width, at(located,
			listed("start", located),
			clickText("Next"), listed("second", located+"&page=2"),
			choose("books-sort", byAuthor), listed("sorted", located+"&sort=author"),
			clickText("Next"), listed("sortedSecond", located+"&sort=author&page=2"),
		)).Visits[0]
		v.list(t, "second").want(t, "page 2 by title", located+"&page=2", "", "Main hall", byTitle, all[50:])
		one, two := v.list(t, "sorted"), v.list(t, "sortedSecond")
		if one.Address != located+"&sort=author" || one.Page != "Page 1 of 2" || len(one.Titles) != 50 {
			t.Errorf("a new order on page 2 led to %s, %q with %d books, want page 1 with 50", one.Address, one.Page, len(one.Titles))
		}
		if two.Address != located+"&sort=author&page=2" || two.Page != "Page 2 of 2" {
			t.Errorf("Next led to %s, %q", two.Address, two.Page)
		}
		both := slices.Concat(one.Titles, two.Titles)
		slices.Sort(both)
		if !reflect.DeepEqual(both, all) {
			t.Errorf("the two pages by author hold %d books, want each of the %d once: %q", len(both), len(all), both)
		}
	})
}

// TestBrowserSortAndFilterBooks runs every scenario against one library, one browser at a time.
func TestBrowserSortAndFilterBooks(t *testing.T) {
	sh := newSortShelf(t)
	t.Run("Orders", sh.testOrders)
	t.Run("Back", sh.testBack)
	t.Run("Visitor", sh.testVisitor)
	t.Run("Pages", sh.testPages)
}
