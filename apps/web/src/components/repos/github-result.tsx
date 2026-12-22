import { Alert, type AlertTone } from "@/components/ui/alert";
import { firstParam, type SearchParams } from "@/lib/search-params";

interface Message {
  tone: AlertTone;
  title: string;
  text: string;
}

/** What the API's install flow reports back in `?github=` (githubapp.SettingsPath). */
const outcomes = new Map<string, Message>([
  [
    "connected",
    {
      tone: "success",
      title: "GitHub is connected",
      text: "Pull requests and pushes to the default branch now start runs in the repositories you picked.",
    },
  ],
  [
    "requested",
    {
      tone: "info",
      title: "Waiting for approval on GitHub",
      text: "An owner of the GitHub organization has to approve the install. Connect again here once they have.",
    },
  ],
]);

const installFailed: Message = {
  tone: "error",
  title: "Connecting GitHub didn't work",
  text: "Try again, and make sure you can manage the GitHub account you pick.",
};

/** And in `?error=`. */
const failures = new Map<string, Message>([
  ["github_install", installFailed],
  [
    "github_claimed",
    {
      tone: "error",
      title: "That GitHub account is connected to another org",
      text: "Each GitHub account belongs to one August org. Uninstall the App on GitHub first to move it.",
    },
  ],
]);

/** The message for the install flow's result, or nothing on an ordinary visit. */
export function GitHubResult({ params }: { params: SearchParams }) {
  const error = firstParam(params.error);
  const message = error
    ? (failures.get(error) ?? installFailed)
    : outcomes.get(firstParam(params.github) ?? "");
  return message ? (
    <Alert tone={message.tone} title={message.title}>
      {message.text}
    </Alert>
  ) : null;
}
