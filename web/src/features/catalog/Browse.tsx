import { Link } from "react-router";
import { searchBooks, searchPublic } from "../../api/catalog";
import { PageError } from "../../components/Errors";
import { Pager } from "../patrons/Pager";
import { useLoad } from "../patrons/useLoad";
import { useSession } from "../../app/session";
import { Cover } from "../../components/Cover";
import { BookSearchBar, NothingFound, useBookSearch } from "./BookSearch";
import { Availability } from "./parts";
import "./catalog.css";

/** Browse and search the catalog (CAT-2, CAT-8). A visitor under the public catalog gets no locations (ACCESS-4). */
export function Browse() {
  const { me } = useSession();
  const search = useBookSearch();
  const { q, location, sort, page, chosen, change } = search;
  const results = useLoad(
    (signal) => (me ? searchBooks({ q, location, sort, page }, signal) : searchPublic({ q, sort, page }, signal)),
    `${me ? "m" : "v"}|${location}|${sort}|${page}|${q}`,
  );

  return (
    <div className="stack browse">
      <h1>Browse</h1>
      <BookSearchBar search={search} label="Search the library" />

      {results.state.status === "loading" && (
        <p className="muted" role="status">
          Loading books…
        </p>
      )}
      {results.state.status === "error" && <PageError error={results.state.error} onRetry={results.reload} />}
      {results.state.status === "ready" && (
        <section className="stack" aria-label="Results">
          {results.state.data.books.length === 0 ? (
            q || location ? (
              <NothingFound search={search} />
            ) : (
              <div className="card">
                <h2>Nothing found</h2>
                <p className="muted">There are no books in the library yet.</p>
              </div>
            )
          ) : (
            <>
              <p className="small muted" role="status">
                {results.state.data.total === 1 ? "1 book" : `${results.state.data.total} books`}
                {q ? ` matching “${q}”` : ""}
                {chosen ? ` in ${chosen.name}` : ""}
              </p>
              <ul className="card books">
                {results.state.data.books.map((b) => (
                  <li key={b.id}>
                    <Link className="book-row" to={`/books/${b.id}`}>
                      <Cover book={b} size="mini" />
                      <span className="book-main">
                        <b className="book-title">{b.title}</b>
                        {b.authors.length > 0 && <span className="small muted">{b.authors.join(", ")}</span>}
                      </span>
                      <Availability available={b.available} total={b.total} />
                    </Link>
                  </li>
                ))}
              </ul>
              <Pager
                page={results.state.data.page}
                perPage={results.state.data.perPage}
                total={results.state.data.total}
                onPage={(p) => change({ page: p })}
              />
            </>
          )}
        </section>
      )}
    </div>
  );
}
