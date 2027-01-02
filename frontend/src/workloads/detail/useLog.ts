import {useCallback, useEffect, useRef, useState} from "react";
import {type Failure, failureOf, isCancelled} from "../../api/failure";
import type {LogsQuery} from "../../api/services";
import {useSignedOut} from "../../api/signedOut";
import {linesOf, withWritten} from "../logs";
import type {LogLine, Logs} from "../types";

/** How often what was written since is read, while a log is followed. */
export const FOLLOW = 2000;

/**
 * How many lines a log that is followed may come to: past this it is shown
 * from its last page again, as nobody reads the first of them while they
 * watch the last.
 */
const MAX_FOLLOWED = 1000;

type Options = {
  /** Whether the log is shown, which it is only read while it is. */
  active: boolean;

  /** Whether what is written from now on is read too. */
  following: boolean;
};

export type Log = {
  /** The lines read, oldest first; nothing until the log was read. */
  lines: LogLine[] | undefined;

  /** Why the log could not be read the last time it was. */
  failure: Failure | null;

  /** Whether there are lines before the ones read. */
  hasOlder: boolean;

  /** Reads the page before the lines read. */
  readOlder: () => void;

  /** Whether that page is being read. */
  readingOlder: boolean;

  /** Reads what was written since the last line read. */
  readOn: () => void;
};

/**
 * A log a page at a time, as the API answers it: its last page when it is
 * opened, and the one before whenever it is asked for. While it is followed,
 * what was written since the last line read is read every so often, so that
 * nothing written in between is missed.
 */
export function useLog(read: (query: LogsQuery) => Promise<Logs>, {active, following}: Options): Log {
  const signedOut = useSignedOut();
  const latest = useRef(read);
  const kept = useRef<Logs[]>([]);
  const turn = useRef<Promise<void>>(Promise.resolve());
  const askedOlder = useRef(false);
  const [pages, setPages] = useState<Logs[]>();
  const [failure, setFailure] = useState<Failure | null>(null);
  const [readingOlder, setReadingOlder] = useState(false);

  useEffect(() => {
    latest.current = read;
  });

  // One read at a time, each from where the one before left the log, so that
  // what is shown is always one stretch of it.
  const take = useCallback(
    (next: (pages: Logs[]) => Promise<Logs[]>) => {
      turn.current = turn.current.then(async () => {
        try {
          kept.current = await next(kept.current);
          setPages(kept.current);
          setFailure(null);
        } catch (error) {
          if (isCancelled(error)) {
            return;
          }

          const failed = failureOf(error);
          if (failed.logged_out) {
            signedOut(failed);
          }

          setFailure(failed);
        }
      });

      return turn.current;
    },
    [signedOut],
  );

  const readOn = useCallback(
    (most = Infinity) =>
      take(async (pages) => {
        const last = pages[0]?.items?.at(-1);

        return last && linesOf(pages).length <= most ? withWritten(pages, await latest.current({from: last.at})) : [await latest.current({})];
      }),
    [take],
  );

  useEffect(() => {
    if (!active || (!following && kept.current.length > 0)) {
      return;
    }

    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;

    const poll = async () => {
      await readOn(MAX_FOLLOWED);

      if (!stopped && following) {
        timer = setTimeout(() => void poll(), FOLLOW);
      }
    };

    void poll();

    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [active, following, readOn]);

  const readOlder = useCallback(() => {
    if (askedOlder.current) {
      return;
    }

    askedOlder.current = true;
    setReadingOlder(true);

    void take(async (pages) => {
      const before = pages.at(-1)?.next;

      return before ? [...pages, await latest.current({before})] : pages;
    }).finally(() => {
      askedOlder.current = false;
      setReadingOlder(false);
    });
  }, [take]);

  return {
    lines: pages && linesOf(pages),
    failure,
    hasOlder: Boolean(pages?.at(-1)?.next),
    readOlder,
    readingOlder,
    readOn: useCallback(() => void readOn(), [readOn]),
  };
}
