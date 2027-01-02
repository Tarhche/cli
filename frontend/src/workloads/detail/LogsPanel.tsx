import {Button, Code, Group, ScrollArea, Stack, Switch} from "@mantine/core";
import {IconRefresh} from "@tabler/icons-react";
import {useLayoutEffect, useRef, useState} from "react";
import type {LogsQuery} from "../../api/services";
import {FailureAlert} from "../../components/FailureAlert";
import {lineOf} from "../logs";
import type {Logs} from "../types";
import {useLog} from "./useLog";

/** How close to an end of the log, in pixels, counts as being at it. */
const AT_END = 24;

type Props = {
  /** Reads a page of the log. */
  read: (query: LogsQuery) => Promise<Logs>;

  /** Whether the log is shown, which it is only read while it is. */
  active: boolean;
};

/**
 * What a VM or a container wrote: its last lines, followed or not, and the
 * ones before them a page at a time, as the top of them is scrolled to.
 * Scrolling up to read something stops following it, and scrolling back down
 * to the end follows it again.
 */
export function LogsPanel({read, active}: Props) {
  const [following, setFollowing] = useState(true);
  const {lines, failure, hasOlder, readOlder, readingOlder, readOn} = useLog(read, {active, following});
  const viewport = useRef<HTMLDivElement>(null);

  // Where one reads is kept as how far it is from the log's end: at the end
  // while it is followed, and as far from it as it was when older lines come
  // in before it.
  const fromEnd = useRef(0);

  useLayoutEffect(() => {
    const box = viewport.current;
    if (!box || !active) {
      return;
    }

    if (following) {
      fromEnd.current = 0;
    }

    box.scrollTop = box.scrollHeight - box.clientHeight - fromEnd.current;
  }, [lines, hasOlder, following, active]);

  const scrolled = () => {
    const box = viewport.current;
    if (!box || box.clientHeight === 0) {
      return;
    }

    const distance = box.scrollHeight - box.clientHeight - box.scrollTop;
    if (Math.abs(distance - fromEnd.current) < 1) {
      return;
    }

    fromEnd.current = distance;
    setFollowing(distance < AT_END);

    if (hasOlder && box.scrollTop < AT_END) {
      readOlder();
    }
  };

  return (
    <Stack>
      <Group>
        <Switch label="Follow" checked={following} onChange={(event) => setFollowing(event.currentTarget.checked)} />
        <Button variant="default" leftSection={<IconRefresh size={16} />} onClick={readOn}>
          Refresh
        </Button>
      </Group>
      <FailureAlert failure={failure} title="The log could not be read" />
      <ScrollArea h={480} type="auto" viewportRef={viewport} onScrollPositionChange={scrolled}>
        {hasOlder && (
          <Group justify="center" py={4}>
            <Button variant="subtle" size="compact-xs" loading={readingOlder} onClick={readOlder}>
              Read older lines
            </Button>
          </Group>
        )}
        <Code block style={{whiteSpace: "pre-wrap", wordBreak: "break-all", minHeight: 480}}>
          {lines && lines.length > 0 ? lines.map(lineOf).join("\n") : lines === undefined && !failure ? "Reading…" : "Nothing was written yet."}
        </Code>
      </ScrollArea>
    </Stack>
  );
}
