import type {LogLine, Logs} from "./types";

/** A line of a log, as it is shown: when, from where, and what. */
export function lineOf(line: LogLine): string {
  const at = new Date(line.at);
  const when = Number.isNaN(at.getTime()) ? "" : at.toLocaleTimeString();
  const from = line.source || line.stream || "";

  return [when, from && `[${from}]`, line.line].filter(Boolean).join(" ");
}

/** The lines of the pages read of a log, its last page first: the oldest line first. */
export function linesOf(pages: Logs[]): LogLine[] {
  return pages.toReversed().flatMap((page) => page.items ?? []);
}

/**
 * The pages read of a log, its last one first, once it was read again from
 * the last line of them on, which is answered again: what comes after it is
 * added to the last page. When that line is not answered, more was written
 * since than a page carries, and the log is shown from that page on, as what
 * is before it is read when it is asked for.
 */
export function withWritten(pages: Logs[], read: Logs): Logs[] {
  const [latest, ...older] = pages;
  const shown = latest.items ?? [];
  const answered = read.items ?? [];
  const last = shown.at(-1);
  const known = answered.findIndex((line) => line.at === last?.at && line.seq === last.seq);

  if (known === -1 && read.next) {
    return [read];
  }

  const written = answered.slice(known + 1);

  return written.length === 0 ? pages : [{...latest, items: [...shown, ...written]}, ...older];
}
