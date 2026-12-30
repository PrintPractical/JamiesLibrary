import { useState, type FormEvent } from "react";
import { useLocation, useNavigate } from "react-router";
import { getLocations, type BookQuery, type Location, type Order } from "../../api/catalog";
import { useSession } from "../../app/session";
import { useLoad } from "../patrons/useLoad";
import "./catalog.css";

const ORDERS: { id: Order; label: string }[] = [
  { id: "title", label: "Title (A to Z)" },
  { id: "author", label: "Author (A to Z)" },
  { id: "newest", label: "Newest addition" },
];

export type BookSearch = BookQuery & {
  /** The locations to choose from. Null while they load, and for a visitor, who is never shown them (ACCESS-4). */
  locations: Location[] | null;
  /** The location searched in, once its name is known. */
  chosen?: Location;
  /** Changes part of the search and keeps the rest. Anything but a change of page starts again at page 1. */
  change: (next: Partial<BookQuery>) => void;
};

const wholeNumber = (s: string | null) => (s && /^\d+$/.test(s) ? Number(s) : 0);

/** The search for books on Browse and Catalog: its words, location, order and page (CAT-2, CAT-8). */
export function useBookSearch(): BookSearch {
  const { me } = useSession();
  // The search lives in the address, so it can be bookmarked and the back button works. (Not react-router's
  // useSearchParams: its bundled warning text names a URL, which the build check for foreign hosts would refuse.)
  const params = new URLSearchParams(useLocation().search);
  const navigate = useNavigate();
  const q = params.get("q") ?? "";
  const location = me ? wholeNumber(params.get("location")) : 0;
  const sort = ORDERS.find((o) => o.id === params.get("sort"))?.id ?? "title";
  const page = wholeNumber(params.get("page")) || 1;

  const loaded = useLoad((signal) => (me ? getLocations(signal) : Promise.resolve([])), me ? "m" : "v").state;
  // When the list can't be loaded, a location in the address can still be left.
  const locations = !me || loaded.status === "loading" ? null : loaded.status === "ready" ? loaded.data : [];

  function change(next: Partial<BookQuery>) {
    const to = { q, location, sort, page: 1, ...next };
    const p = new URLSearchParams();
    if (to.q) p.set("q", to.q);
    if (to.location) p.set("location", String(to.location));
    if (to.sort !== "title") p.set("sort", to.sort);
    if (to.page > 1) p.set("page", String(to.page));
    const qs = p.toString();
    navigate(qs ? `?${qs}` : ".");
  }

  return { q, location, sort, page, locations, chosen: locations?.find((l) => l.id === location), change };
}

/** The search box, whose label the page gives, with the lists of locations and orders. */
export function BookSearchBar({ search, label }: { search: BookSearch; label: string }) {
  const { q, location, sort, locations, chosen, change } = search;
  // Each new address, also one the back button brings, puts its own words in the box.
  const address = useLocation().key;
  const [box, setBox] = useState({ address, term: q });
  if (box.address !== address) setBox({ address, term: q });
  const term = box.term.trim();

  function submit(e: FormEvent) {
    e.preventDefault();
    change({ q: term });
  }

  // A choice takes along words typed but not yet searched for, so the box always fits the results.
  return (
    <form className="card catalog-search" role="search" onSubmit={submit}>
      <div className="field grow">
        <label htmlFor="books-q">{label}</label>
        <input
          id="books-q"
          className="input"
          type="search"
          value={box.term}
          maxLength={200}
          placeholder="Title, author or ISBN"
          onChange={(e) => setBox({ address, term: e.target.value })}
        />
      </div>
      {locations && (locations.length > 0 || location > 0) && (
        <div className="field">
          <label htmlFor="books-location">Location</label>
          <select id="books-location" className="input" value={location} onChange={(e) => change({ q: term, location: Number(e.target.value) })}>
            <option value={0}>All locations</option>
            {location > 0 && !chosen && <option value={location}>Unknown location</option>}
            {locations.map((l) => (
              <option key={l.id} value={l.id}>
                {l.name}
              </option>
            ))}
          </select>
        </div>
      )}
      <div className="field">
        <label htmlFor="books-sort">Sort</label>
        <select id="books-sort" className="input" value={sort} onChange={(e) => change({ q: term, sort: e.target.value as Order })}>
          {ORDERS.map((o) => (
            <option key={o.id} value={o.id}>
              {o.label}
            </option>
          ))}
        </select>
      </div>
      <button type="submit" className="btn btn-primary">
        Search
      </button>
    </form>
  );
}

/** What a page says when no book matches the words or the location searched for. */
export function NothingFound({ search: { q, location, chosen } }: { search: BookSearch }) {
  return (
    <div className="card">
      <h2>Nothing found</h2>
      <p className="muted">
        No book matches{q && ` “${q}”`}
        {location > 0 && ` in ${chosen?.name ?? "this location"}`}. {q ? "Check the spelling, or try fewer words" : "Try another location"}
        {q && location > 0 && " or another location"}.
      </p>
    </div>
  );
}
