// The conversation's header with the lines under it, as a conversation draws the
// two, for the tests that need no more of it. It installs no DOM, so static
// markup can be made of it too.
import type { ComponentProps } from "react";
import { ConversationHeader, HeaderLines } from "../src/ConversationHeader";

type Header = ComponentProps<typeof ConversationHeader>;
type Lines = ComponentProps<typeof HeaderLines>;
type Props = Omit<Header, "nameId" | "lineId"> & Pick<Lines, "presenceFailed" | "unlisted" | "loading" | "notice"> & { nameId?: string };

export function WholeHeader({ nameId = "name-id", presenceFailed, unlisted, loading, notice, ...header }: Props) {
  return (
    <>
      <ConversationHeader {...header} nameId={nameId} lineId="line-id" />
      <HeaderLines nameId={nameId} lineId="line-id" wait={header.wait} steps={header.steps} presenceFailed={presenceFailed} unlisted={unlisted} loading={loading} notice={notice} />
    </>
  );
}
