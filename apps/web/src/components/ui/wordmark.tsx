import Link from "next/link";

import { site } from "@/content/marketing";

import { LogoMark } from "./icons";
import { focusRing } from "./styles";

/** Props of {@link Wordmark}. */
export interface WordmarkProps {
  /** Where the wordmark links: home on public pages, the app home inside the dashboard. */
  href?: string;
}

/** The product wordmark. Shared by the marketing header and footer, the auth pages and the dashboard. */
export function Wordmark({ href = "/" }: WordmarkProps) {
  return (
    <Link
      href={href}
      className={`flex items-center gap-2 rounded-md text-lg font-semibold tracking-tight ${focusRing}`}
    >
      <LogoMark className="size-6 text-primary" />
      {site.name}
    </Link>
  );
}
