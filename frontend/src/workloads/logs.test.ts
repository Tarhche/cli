import {describe, expect, it} from "vitest";
import {lineOf, linesOf, withWritten} from "./logs";
import type {Logs} from "./types";

/** A line of a log: where it is in the minute, and among the lines of its moment. */
const line = (at: number, seq = 0) => ({at: `2026-11-22T10:00:0${at}Z`, seq, line: `${at}.${seq}`});

const said = (pages: Logs[]) => linesOf(pages).map((l) => l.line);

describe("lineOf", () => {
  it("says when, from where and what", () => {
    const at = "2026-11-22T10:00:00Z";
    const when = new Date(at).toLocaleTimeString();

    expect(lineOf({at, seq: 0, source: "kernel", line: "booted"})).toBe(`${when} [kernel] booted`);
    expect(lineOf({at, seq: 0, stream: "stderr", line: "oops"})).toBe(`${when} [stderr] oops`);
    expect(lineOf({at: "", seq: 0, line: "bare"})).toBe("bare");
  });
});

describe("the pages of a log", () => {
  const older: Logs = {items: [line(1), line(2)]};
  const latest: Logs = {items: [line(3), line(3, 1)], next: "p1"};

  it("are its lines, the oldest first", () => {
    expect(said([latest, older])).toEqual(["1.0", "2.0", "3.0", "3.1"]);
    expect(said([{items: null}])).toEqual([]);
  });

  it("take what was written since after the last line, once", () => {
    expect(said(withWritten([latest, older], {items: [line(3), line(3, 1), line(3, 2), line(4)]}))).toEqual(["1.0", "2.0", "3.0", "3.1", "3.2", "4.0"]);
  });

  it("stay as they are when nothing was", () => {
    const pages = [latest, older];

    expect(withWritten(pages, {items: [line(3), line(3, 1)]})).toBe(pages);
  });

  it("start again from the last page when more was written than one carries", () => {
    const read: Logs = {items: [line(6), line(7)], next: "p5"};

    expect(withWritten([latest, older], read)).toEqual([read]);
  });
});
