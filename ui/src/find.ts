// The search by name above the list of sessions, and wherever else a session
// is looked for by its name.

// plain is a text as it's compared: with no blanks around it, in one letter
// case, and with each accented letter written one way. Capitals, since a
// small sigma has two forms and a capital has one.
function plain(text: string): string {
  return text.trim().toUpperCase().normalize("NFC");
}

// seeks says whether there's anything to look for in what was typed.
export function seeks(typed: string): boolean {
  return plain(typed) !== "";
}

// nameHolds says whether a session's name holds what was typed, in any letter
// case. Every name holds nothing but blanks.
export function nameHolds(name: string, typed: string): boolean {
  return plain(name).includes(plain(typed));
}

// foundIn are the sessions whose name holds what was typed, in the order
// they're given in. The list and Overview both ask it, so the same text finds
// the same sessions in both.
export function foundIn<T extends { task: { name: string } }>(sessions: readonly T[], typed: string): T[] {
  return sessions.filter(({ task }) => nameHolds(task.name, typed));
}
