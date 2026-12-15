// What a listing holds on the reader's behalf.
import type { ListField, VisibleFields } from '../field-picker/types';
import type { ListingView } from '../listing-controls/types';
import { PAGE_SIZES, type PageSize } from '../pager/sizes';
import type { PagerControls } from '../pager/types';
import { viewPreferences } from '../view-preferences';
import type {
  FacetDimension,
  ListingStateOptions,
  ListingStore,
  Sort,
} from './types';

export type {
  FacetDimension,
  ListingStateOptions,
  ListingStore,
  Sort,
} from './types';

/** What survives a reload. A filter does not: see the spec. */
interface Held {
  fields?: string[];
  /**
   * Every field the listing had when `fields` was written. A field missing
   * from it came later, so the reader never hid it. A choice written before
   * this key existed has none, and its missing fields stay hidden.
   */
  known?: string[];
  /**
   * Set by every write that holds only the reader's own picks in `view` and
   * `pageSize`. A store without it was written by a build that saved the view
   * and size whatever the reader had touched, so both are ignored.
   */
  picks?: boolean;
  view?: string;
  pageSize?: number;
  sort?: Sort;
}

const isSort = (value: unknown): value is Sort =>
  typeof value === 'object' &&
  value !== null &&
  'field' in value &&
  typeof value.field === 'string' &&
  'order' in value &&
  (value.order === 'asc' || value.order === 'desc');

const isPageSize = (value: number | undefined): value is PageSize =>
  PAGE_SIZES.some((size) => size === value);

/** A private window throws on storage access rather than answering empty. */
const readHeld = (store: ListingStore, key: string): Held => {
  try {
    const raw = store.read(key);
    if (raw === null) return {};

    const parsed: unknown = JSON.parse(raw);

    return typeof parsed === 'object' && parsed !== null ? parsed : {};
  } catch {
    return {};
  }
};

/** What every saved listing view's `localStorage` key starts with. */
export const LISTING_KEY_PREFIX = 'listing.';

export class ListingState<Row> {
  #page = $state(0);
  #pageSize = $state<PageSize>(viewPreferences.rowsPerPage);
  #visible = $state.raw<readonly string[]>([]);
  #view = $state('');
  // What the reader picked on the list, as against what the settings gave.
  // Only a pick is stored, so a sort or a column change leaves the settings in
  // force for the view and the page size.
  #pickedView: string | undefined;
  #pickedPageSize: PageSize | undefined;
  #sort = $state.raw<Sort | undefined>();
  #selection: readonly string[] = [];
  #facets = $state.raw<readonly FacetDimension[]>([]);

  readonly #options: ListingStateOptions<Row>;
  readonly #key: string;

  constructor(options: ListingStateOptions<Row>) {
    this.#options = options;
    this.#key = `${LISTING_KEY_PREFIX}${options.id}`;

    const held = readHeld(options.store, this.#key);

    const { fields, known } = held;
    this.#visible =
      fields === undefined
        ? this.#defaults()
        : options.fields
            .filter(
              (field) =>
                fields.includes(field.id) ||
                (known?.includes(field.id) === false &&
                  this.#shownByDefault(field)),
            )
            .map((field) => field.id);

    // The setting is where this listing opens; `held.view` is the one this
    // reader picked on the list, which outranks it.
    const preferred = viewPreferences.defaultView(
      options.viewSetting ?? options.id,
    );
    const opening = options.views.some((view) => view.value === preferred)
      ? (preferred ?? options.initialView)
      : options.initialView;

    const picked = held.picks === true;
    this.#pickedView =
      picked && options.views.some((view) => view.value === held.view)
        ? held.view
        : undefined;
    this.#view = this.#pickedView ?? opening;

    // A listing this reader has already given a size keeps it.
    this.#pickedPageSize =
      picked && isPageSize(held.pageSize) ? held.pageSize : undefined;
    this.#pageSize = this.#pickedPageSize ?? viewPreferences.rowsPerPage;

    this.#sort = isSort(held.sort) ? held.sort : undefined;
  }

  /** Every field but the ones a reader has to ask for. */
  #defaults(): string[] {
    return this.#options.fields
      .filter((field) => this.#shownByDefault(field))
      .map((field) => field.id);
  }

  #shownByDefault(field: ListField): boolean {
    return field.required === true || field.hiddenByDefault !== true;
  }

  #remember(): void {
    try {
      this.#options.store.write(
        this.#key,
        JSON.stringify({
          fields: [...this.#visible],
          known: this.#options.fields.map((field) => field.id),
          picks: true,
          view: this.#pickedView,
          pageSize: this.#pickedPageSize,
          sort: this.#sort,
        }),
      );
    } catch {
      // A browser refusing storage keeps the choice for this visit only.
    }
  }

  get #ordered(): readonly Row[] {
    const rows = this.#options.rows();
    if (this.#options.total !== undefined) return rows;

    const compare = this.#options.compare;

    if (compare === undefined) return rows;

    return [...rows].sort(compare);
  }

  get total(): number {
    return this.#options.total?.() ?? this.#ordered.length;
  }

  get pageIndex(): number {
    return this.#page;
  }

  setPage(next: number): void {
    this.#page = next;
  }

  /** The reader's choice, else the initial sort, which is never stored. */
  get sort(): Sort | undefined {
    return this.#sort ?? this.#options.initialSort;
  }

  setSort(field: string, order: 'asc' | 'desc'): void {
    this.#sort = { field, order };
    this.#remember();
  }

  /** Every row of the listing in its order, on every page. */
  get rows(): readonly Row[] {
    return this.#ordered;
  }

  get page(): readonly Row[] {
    if (this.#options.total !== undefined) {
      return this.#ordered;
    }

    const from = this.#page * this.#pageSize;

    return this.#ordered.slice(from, from + this.#pageSize);
  }

  get pager(): PagerControls | null {
    return {
      page: this.#page,
      pageCount: Math.max(1, Math.ceil(this.total / this.#pageSize)),
      pageSize: this.#pageSize,
      onPageChange: (next: number) => {
        this.#page = next;
      },
      onPageSizeChange: (next: PageSize) => {
        this.#pageSize = next;
        this.#pickedPageSize = next;
        // Asking for more at once means the top of the list.
        this.#page = 0;
        this.#remember();
      },
    };
  }

  get fields(): VisibleFields {
    return {
      visible: [...this.#visible],
      onToggle: (id: string) => {
        const field = this.#options.fields.find((one) => one.id === id);
        if (field?.required === true) return;

        this.#visible = this.#visible.includes(id)
          ? this.#visible.filter((held) => held !== id)
          : // Declaration order, so a field toggled back lands where the other
            this.#options.fields
              .map((one) => one.id)
              .filter((one) => one === id || this.#visible.includes(one));
        this.#remember();
      },
      onReset: () => {
        this.#visible = this.#defaults();
        this.#remember();
      },
    };
  }

  get view(): ListingView {
    return {
      value: this.#view,
      options: this.#options.views,
      onValueChange: (next: string) => {
        this.#view = next;
        this.#pickedView = next;
        this.#remember();
      },
    };
  }

  get facets(): readonly FacetDimension[] {
    return this.#facets;
  }

  /** The screen owns what a facet means and hands the dimensions in. */
  setFacets(next: readonly FacetDimension[]): void {
    this.#facets = next;

    // A server-paged screen hands the dimensions back on every response; only
    // a changed selection sends the reader to the first page.
    const selection = next.map((dimension) =>
      dimension.selected.join('\u0000'),
    );
    const changed =
      selection.length !== this.#selection.length ||
      selection.some((one, index) => one !== this.#selection[index]);
    this.#selection = selection;
    if (changed) this.#page = 0;
  }
}
