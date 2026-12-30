import { Link } from "react-router";
import { searchBooks } from "../../api/catalog";
import { PageError } from "../../components/Errors";
import { Pager } from "../patrons/Pager";
import { useLoad } from "../patrons/useLoad";
import { Cover } from "../../components/Cover";
import { BookSearchBar, NothingFound, useBookSearch } from "./BookSearch";
import { Availability } from "./parts";
import "./catalog.css";
import "./manage.css";

/** /catalog: where staff find a book to edit, and the way to the other catalog tools (CAT-5, CAT-7, CAT-8). */
export function Catalog() {
  const search = useBookSearch();
  const { q, location, sort, page, change } = search;
  const results = useLoad((signal) => searchBooks({ q, location, sort, page }, signal), `${location}|${sort}|${page}|${q}`);

  return (
    <div className="stack browse">
      <h1>Catalog</h1>
      <div className="row mg-tools">
        <Link className="btn btn-primary" to="/catalog/new">
          Add a book
        </Link>
        <Link className="btn btn-secondary" to="/catalog/locations">
          Locations
        </Link>
        <Link className="btn btn-secondary" to="/catalog/labels">
          Print labels
        </Link>
      </div>
      <BookSearchBar search={search} label="Find a book to change" />
      {results.state.status === "loading" && (
        <p className="muted" role="status">
          Loading books…
        </p>
      )}
      {results.state.status === "error" && <PageError error={results.state.error} onRetry={results.reload} />}
      {results.state.status === "ready" &&
        (results.state.data.books.length === 0 ? (
          q || location ? (
            <NothingFound search={search} />
          ) : (
            <div className="card">
              <h2>No books yet</h2>
              <p className="muted">Add the first book to start the catalog.</p>
            </div>
          )
        ) : (
          <>
            <ul className="card books" aria-label="Books">
              {results.state.data.books.map((b) => (
                <li key={b.id}>
                  <Link className="book-row" to={`/catalog/books/${b.id}`}>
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
            <Pager page={results.state.data.page} perPage={results.state.data.perPage} total={results.state.data.total} onPage={(p) => change({ page: p })} />
          </>
        ))}
    </div>
  );
}
