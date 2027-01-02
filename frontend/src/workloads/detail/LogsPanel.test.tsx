import {act, fireEvent, screen, waitFor} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest";
import type {LogsQuery} from "../../api/services";
import {render} from "../../test/render";
import type {Logs} from "../types";
import {LogsPanel} from "./LogsPanel";
import {FOLLOW} from "./useLog";

/** A line of a log, a second after the one before it. */
const line = (at: number) => ({at: `2026-11-22T10:00:0${at}Z`, seq: 0, line: `line ${at}`});

/** The box the log is scrolled in, as tall as height says, showing 100 of it. */
function boxOf(height: () => number): HTMLElement {
  const box = document.querySelector<HTMLElement>(".mantine-ScrollArea-viewport");
  if (!box) {
    throw new Error("the log is in no box");
  }

  Object.defineProperty(box, "clientHeight", {configurable: true, value: 100});
  Object.defineProperty(box, "scrollHeight", {configurable: true, get: height});

  return box;
}

/** Scrolls box to top. */
function scroll(box: HTMLElement, top: number) {
  box.scrollTop = top;
  fireEvent.scroll(box);
}

const written = (text: string) => document.querySelector(".mantine-Code-root")?.textContent?.includes(text) ?? false;

describe("LogsPanel", () => {
  const read = vi.fn<(query: LogsQuery) => Promise<Logs>>();

  beforeEach(() => {
    vi.useFakeTimers({shouldAdvanceTime: true});
    read.mockReset();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("opens on the last page, and follows from its last line", async () => {
    read.mockResolvedValueOnce({items: [line(3), line(4)], next: "p3"}).mockResolvedValue({items: [line(4), line(5)]});
    render(<LogsPanel read={read} active />);

    await waitFor(() => expect(written("line 4")).toBe(true));
    expect(read).toHaveBeenCalledExactlyOnceWith({});

    await act(() => vi.advanceTimersByTimeAsync(FOLLOW));

    await waitFor(() => expect(written("line 5")).toBe(true));
    expect(read).toHaveBeenLastCalledWith({from: line(4).at});
    expect(document.querySelector(".mantine-Code-root")?.textContent?.match(/line 4/g)).toHaveLength(1);
  });

  it("reads the page before when it is asked for, until there is none", async () => {
    read.mockImplementation(async ({before}) => (before ? {items: [line(1), line(2)]} : {items: [line(3), line(4)], next: "p3"}));
    render(<LogsPanel read={read} active />);

    await userEvent.click(await screen.findByRole("button", {name: "Read older lines"}));

    await waitFor(() => expect(written("line 1")).toBe(true));
    expect(read).toHaveBeenCalledWith({before: "p3"});
    expect(screen.queryByRole("button", {name: "Read older lines"})).not.toBeInTheDocument();
  });

  it("reads the page before once the top is scrolled to, staying where it was read and following no more", async () => {
    read.mockImplementation(async ({before}) => (before ? {items: [line(1), line(2)], next: "p1"} : {items: [line(3), line(4)], next: "p3"}));
    render(<LogsPanel read={read} active />);
    await waitFor(() => expect(written("line 4")).toBe(true));

    const box = boxOf(() => (written("line 1") ? 1900 : 1000));
    scroll(box, 10);

    await waitFor(() => expect(written("line 1")).toBe(true));
    expect(box.scrollTop).toBe(910);
    expect(screen.getByRole("switch", {name: "Follow"})).not.toBeChecked();

    const reads = read.mock.calls.length;
    await act(() => vi.advanceTimersByTimeAsync(3 * FOLLOW));
    expect(read).toHaveBeenCalledTimes(reads);

    scroll(box, 1800);
    await waitFor(() => expect(screen.getByRole("switch", {name: "Follow"})).toBeChecked());
  });

  it("is not read while it is not shown", async () => {
    render(<LogsPanel read={read} active={false} />);

    await act(() => vi.advanceTimersByTimeAsync(3 * FOLLOW));

    expect(read).not.toHaveBeenCalled();
  });

  it("is read again when it is asked to, though it is not followed", async () => {
    read.mockResolvedValueOnce({items: [line(3)]}).mockResolvedValue({items: [line(3), line(4)]});
    render(<LogsPanel read={read} active />);
    await waitFor(() => expect(written("line 3")).toBe(true));

    await userEvent.click(screen.getByRole("switch", {name: "Follow"}));
    await userEvent.click(screen.getByRole("button", {name: "Refresh"}));

    await waitFor(() => expect(written("line 4")).toBe(true));
  });

  it("says why it could not be read, and keeps what it read", async () => {
    read.mockResolvedValueOnce({items: [line(3)]}).mockRejectedValue(new Error("x", {cause: {message: "the node is unreachable"}}));
    render(<LogsPanel read={read} active />);
    await waitFor(() => expect(written("line 3")).toBe(true));

    await act(() => vi.advanceTimersByTimeAsync(FOLLOW));

    expect(await screen.findByText("the node is unreachable")).toBeInTheDocument();
    expect(written("line 3")).toBe(true);
  });

  it("says that nothing was written", async () => {
    read.mockResolvedValue({items: []});
    render(<LogsPanel read={read} active />);

    expect(await screen.findByText("Nothing was written yet.")).toBeInTheDocument();
  });
});
