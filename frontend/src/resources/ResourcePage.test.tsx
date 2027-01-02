import {screen, waitFor, within} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {Browser} from "@wailsio/runtime";
import type {ReactElement} from "react";
import {beforeEach, describe, expect, it, vi} from "vitest";
import {type Listing, type ResourceDefinition, Resources} from "../api/services";
import {type Navigation, NavigationContext} from "../shell/navigation";
import {render as renderThemed} from "../test/render";
import {ResourcePage} from "./ResourcePage";

vi.mock("../api/services", () => ({
  Resources: {List: vi.fn(), Delete: vi.fn(), Action: vi.fn()},
}));

const routes = {list: true, get: true, create: true, update: true, delete: true};

const pages = {
  name: "page",
  plural: "pages",
  title: "Pages",
  description: "What is written",
  section: "Content",
  key: ["correlation_uuid", "language_code"],
  audiences: ["mine", "everyone"],
  mine: {...routes, create: false},
  everyone: routes,
  actions: [
    {name: "publish", description: "Publishes it", title: "Publish", confirm: "", mine: false, keyed: true, allowed: true},
    {name: "archive", description: "Archives it", title: "Archive", confirm: "Archive it for good?", mine: false, keyed: true, allowed: true},
    {name: "export", description: "Exports them", title: "Export", confirm: "", mine: false, keyed: false, allowed: false},
  ],
  filters: [{name: "language_code", description: "only a language", values: ["en", "fa"], moment: false, audiences: []}],
  cursor: false,
  columns: ["Title", "Language"],
  new: {name: "New page", url: "https://web.example/dashboard/pages/new"},
  links: [
    {name: "View page", kind: "view", resource: "", audiences: ["mine", "everyone"]},
    {name: "Edit page", kind: "edit", resource: "", audiences: ["everyone"]},
    {name: "Comments", kind: "list", resource: "comment", audiences: ["mine", "everyone"]},
  ],
} as unknown as ResourceDefinition;

const listing = {
  columns: ["Title", "Language"],
  rows: [
    {
      key: ["c-1", "en"],
      cells: ["Hello", "en"],
      item: {title: "Hello"},
      links: {"View page": "https://web.example/en/pages/c-1", "Edit page": "https://web.example/dashboard/pages/c-1/en", Comments: "object_uuid=c-1&language_code=en"},
      actions: ["publish", "archive"],
      protected: false,
    },
    {key: ["c-2", "fa"], cells: ["Draft", "fa"], item: {}, links: {}, actions: [], protected: true},
  ],
  total_pages: 1,
  current_page: 1,
  next: "",
} as unknown as Listing;

/** Where a page is, navigating as navigate says. */
function navigationTo(navigate = vi.fn()): Navigation {
  return {view: {page: "resource", name: "page"}, home: {page: "containers"}, navigate, back: vi.fn()};
}

/** Renders ui where navigating is navigate. */
function render(ui: ReactElement, navigate = vi.fn()) {
  return renderThemed(<NavigationContext.Provider value={navigationTo(navigate)}>{ui}</NavigationContext.Provider>);
}

/** Opens the menu of what to do with the row named name. */
async function menuOf(name: string) {
  await userEvent.click(await screen.findByRole("button", {name: `What to do with ${name}`}));
}

describe("ResourcePage", () => {
  beforeEach(() => {
    vi.mocked(Resources.List).mockReset().mockResolvedValue(listing as never);
    vi.mocked(Resources.Action).mockReset().mockResolvedValue(null as never);
    vi.mocked(Browser.OpenURL).mockClear();
  });

  it("lists one's own as the definition's table", async () => {
    render(<ResourcePage definition={pages} />);

    expect(await screen.findByText("Hello")).toBeInTheDocument();
    expect(screen.getByRole("heading", {name: "Pages"})).toBeInTheDocument();
    expect(screen.getByRole("columnheader", {name: "Title"})).toBeInTheDocument();
    expect(Resources.List).toHaveBeenCalledWith("page", false, {page: 1, cursor: "", filters: {}, spam: false});
  });

  it("opens on the audience and the filters it is asked to", async () => {
    render(<ResourcePage definition={pages} audience="everyone" filters={{language_code: "fa"}} />);

    await waitFor(() => expect(Resources.List).toHaveBeenCalledWith("page", true, {page: 1, cursor: "", filters: {language_code: "fa"}, spam: false}));
  });

  it("makes a new one on the web dashboard, in the browser", async () => {
    render(<ResourcePage definition={pages} />);
    await screen.findByText("Hello");

    await userEvent.click(screen.getByRole("button", {name: "New page"}));

    expect(Browser.OpenURL).toHaveBeenCalledWith("https://web.example/dashboard/pages/new");
  });

  it("offers nothing to make where the session may make nothing, nor an action of the resource it may not ask", async () => {
    render(<ResourcePage definition={{...pages, new: {name: "", url: ""}} as unknown as ResourceDefinition} />);
    await screen.findByText("Hello");

    expect(screen.queryByRole("button", {name: "New page"})).not.toBeInTheDocument();
    expect(screen.queryByRole("button", {name: "Export"})).not.toBeInTheDocument();
  });

  it("lists everybody's when asked", async () => {
    render(<ResourcePage definition={pages} />);
    await screen.findByText("Hello");

    await userEvent.click(screen.getByText("Everybody's"));

    await waitFor(() => expect(Resources.List).toHaveBeenLastCalledWith("page", true, {page: 1, cursor: "", filters: {}, spam: false}));
  });

  it("narrows the listing by its filters", async () => {
    render(<ResourcePage definition={pages} />);
    await screen.findByText("Hello");

    await userEvent.click(screen.getByRole("combobox", {name: "language_code"}));
    await userEvent.click(await screen.findByRole("option", {name: "fa"}));
    await userEvent.click(screen.getByRole("button", {name: "Filter"}));

    await waitFor(() => expect(Resources.List).toHaveBeenLastCalledWith("page", false, {page: 1, cursor: "", filters: {language_code: "fa"}, spam: false}));
  });

  it("offers a row the links of its audience it has a page for, its actions and its delete, and nothing to inspect", async () => {
    render(<ResourcePage definition={pages} />);
    await menuOf("Hello");

    const items = (await screen.findAllByRole("menuitem")).map((item) => item.textContent);

    expect(items).toEqual(["View page", "Comments", "Publish", "Archive", "Delete"]);
  });

  it("opens a page of the website in the browser", async () => {
    render(<ResourcePage definition={pages} audience="everyone" />);
    await menuOf("Hello");

    await userEvent.click(await screen.findByRole("menuitem", {name: /Edit page/}));

    expect(Browser.OpenURL).toHaveBeenCalledWith("https://web.example/dashboard/pages/c-1/en");
  });

  it("goes to the listing a link of the app names, narrowed to the row", async () => {
    const navigate = vi.fn();
    render(<ResourcePage definition={pages} />, navigate);
    await menuOf("Hello");

    await userEvent.click(await screen.findByRole("menuitem", {name: "Comments"}));

    expect(navigate).toHaveBeenCalledWith({page: "resource", name: "comment", audience: "everyone", filters: {object_uuid: "c-1", language_code: "en"}});
    expect(Browser.OpenURL).not.toHaveBeenCalled();
  });

  it("offers nothing for a row with no link, no action, and that is not deleted", async () => {
    render(<ResourcePage definition={pages} />);
    await screen.findByText("Draft");

    expect(screen.queryByRole("button", {name: "What to do with Draft"})).not.toBeInTheDocument();
  });

  it("deletes a row, once that is confirmed", async () => {
    vi.mocked(Resources.Delete).mockResolvedValue(undefined as never);
    render(<ResourcePage definition={pages} />);
    await menuOf("Hello");

    await userEvent.click(await screen.findByRole("menuitem", {name: "Delete"}));
    const dialog = await screen.findByRole("dialog");
    await userEvent.click(within(dialog).getByRole("button", {name: "Delete"}));

    await waitFor(() => expect(Resources.Delete).toHaveBeenCalledWith("page", false, ["c-1", "en"]));
  });

  it("asks a row an action, and says it was done", async () => {
    render(<ResourcePage definition={pages} />);
    await menuOf("Hello");

    await userEvent.click(await screen.findByRole("menuitem", {name: "Publish"}));

    await waitFor(() => expect(Resources.Action).toHaveBeenCalledWith("page", "publish", false, ["c-1", "en"]));
    expect(await screen.findByText("Publish: done")).toBeInTheDocument();
  });

  it("asks first what an action says to, and asks nothing when that is cancelled", async () => {
    render(<ResourcePage definition={pages} />);
    await menuOf("Hello");

    await userEvent.click(await screen.findByRole("menuitem", {name: "Archive"}));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Archive it for good?")).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", {name: "Cancel"}));

    expect(Resources.Action).not.toHaveBeenCalled();

    await menuOf("Hello");
    await userEvent.click(await screen.findByRole("menuitem", {name: "Archive"}));
    await userEvent.click(within(await screen.findByRole("dialog")).getByRole("button", {name: "Archive"}));

    await waitFor(() => expect(Resources.Action).toHaveBeenCalledWith("page", "archive", false, ["c-1", "en"]));
  });

  it("offers no action the session may not ask, nor a delete its routes do not allow", async () => {
    const restricted = {
      ...pages,
      mine: {list: true, get: false, create: false, update: false, delete: false},
      actions: [{...pages.actions[0], allowed: false}, pages.actions[1]],
    } as unknown as ResourceDefinition;
    render(<ResourcePage definition={restricted} />);
    await menuOf("Hello");

    const items = (await screen.findAllByRole("menuitem")).map((item) => item.textContent);

    expect(items).toEqual(["View page", "Comments", "Archive"]);
  });

  it("offers no choice of whose when the session may list one audience alone", async () => {
    render(<ResourcePage definition={{...pages, audiences: ["mine"]} as unknown as ResourceDefinition} />);
    await screen.findByText("Hello");

    expect(screen.queryByText("Everybody's")).not.toBeInTheDocument();
  });

  it("lists the audience it may still list once the one shown may not be listed any more", async () => {
    const {rerender} = render(<ResourcePage definition={pages} />);
    await screen.findByText("Hello");
    await userEvent.click(screen.getByText("Everybody's"));
    await waitFor(() => expect(Resources.List).toHaveBeenLastCalledWith("page", true, {page: 1, cursor: "", filters: {}, spam: false}));

    rerender(
      <NavigationContext.Provider value={navigationTo()}>
        <ResourcePage definition={{...pages, audiences: ["mine"]} as unknown as ResourceDefinition} />
      </NavigationContext.Provider>,
    );

    await waitFor(() => expect(Resources.List).toHaveBeenLastCalledWith("page", false, {page: 1, cursor: "", filters: {}, spam: false}));
  });

  it("lists what was taken for spam beside the rest, narrowed by nothing and asked as everybody's", async () => {
    render(<ResourcePage definition={{...pages, spam: true}} filters={{language_code: "fa"}} />);
    await screen.findByText("Hello");

    await userEvent.click(screen.getByRole("radio", {name: "Spam"}));

    await waitFor(() => expect(Resources.List).toHaveBeenLastCalledWith("page", true, {page: 1, cursor: "", filters: {}, spam: true}));
    expect(screen.queryByText("only a language")).not.toBeInTheDocument();

    await menuOf("Hello");
    await userEvent.click(await screen.findByRole("menuitem", {name: "Publish"}));

    await waitFor(() => expect(Resources.Action).toHaveBeenCalledWith("page", "publish", true, ["c-1", "en"]));
  });

  it("says why the listing could not be read", async () => {
    vi.mocked(Resources.List).mockRejectedValue(new Error("x", {cause: {message: "forbidden", status: 403}}));
    render(<ResourcePage definition={pages} />);

    expect(await screen.findByText("forbidden")).toBeInTheDocument();
  });
});
