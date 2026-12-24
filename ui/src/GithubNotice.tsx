// The new-session form's GitHub notice: a kind of session that ends by opening
// a pull request needs gh signed in, so the form asks the desktop app whether
// it is, and says what to do when it isn't. It's advice: the person can start
// the session anyway, and bunki-core knows nothing of it.
import type { Bridge } from "./notify";

// GithubProblem is an answer the form shows a notice for.
export type GithubProblem = "gh-missing" | "not-signed-in" | "unknown";

// askGithub asks the desktop app whether gh is signed in: null when it is,
// and otherwise the case to show. A refused call, or a word the page doesn't
// know, is one bunki couldn't tell about.
export async function askGithub(bridge: Pick<Bridge, "githubSignIn">): Promise<GithubProblem | null> {
  try {
    const answer = await bridge.githubSignIn();
    if (answer === "signed-in") {
      return null;
    }
    return answer === "gh-missing" || answer === "not-signed-in" ? answer : "unknown";
  } catch {
    return "unknown";
  }
}

// GH_ADDRESS has no scheme: it is text to copy, not a link, and the lint
// refuses a string that holds one.
export const GH_ADDRESS = "cli.github.com";
export const GH_SIGN_IN = "gh auth login";

export const GITHUB_SENTENCES: Record<GithubProblem, string> = {
  "gh-missing":
    "This kind of session opens a pull request with gh, GitHub's command line tool, and gh isn't installed. Install it from this address, then sign in with this command in a terminal.",
  "not-signed-in":
    "This kind of session opens a pull request with gh, GitHub's command line tool, and gh isn't signed in. Sign in with this command in a terminal.",
  unknown:
    "This kind of session opens a pull request with gh, GitHub's command line tool, and bunki couldn't tell whether gh is signed in. If it isn't, sign in with this command in a terminal.",
};

export const START_ANYWAY = "You can also start the session without it.";

// GithubNotice draws one case: what's wrong, then what to copy, one to a line.
export function GithubNotice({ problem }: { problem: GithubProblem }) {
  const fix = problem === "gh-missing" ? [GH_ADDRESS, GH_SIGN_IN] : [GH_SIGN_IN];
  return (
    <div className="notice github-notice" role="status">
      <p>{GITHUB_SENTENCES[problem]}</p>
      {fix.map((line) => (
        <code key={line} className="github-fix">
          {line}
        </code>
      ))}
      <p>{START_ANYWAY}</p>
    </div>
  );
}
