import Link from "next/link";

import { focusRing } from "@/components/ui/styles";
import { authLinks, footer, navLinks } from "@/content/marketing";

import { containerClassName } from "./section";
import { Wordmark } from "@/components/ui/wordmark";

/** Marketing-site footer: wordmark, links and the open-source note. */
export function SiteFooter() {
  const links = [...navLinks, authLinks.signIn];
  return (
    <footer className="border-t border-border">
      <div
        className={`${containerClassName} flex flex-col gap-8 py-12 md:flex-row md:items-start md:justify-between`}
      >
        <div className="flex max-w-sm flex-col gap-3">
          <Wordmark />
          <p className="text-sm text-muted-foreground">{footer.note}</p>
        </div>
        <nav aria-label="Footer">
          <ul className="grid grid-cols-2 gap-x-10 gap-y-3 text-sm sm:grid-cols-3">
            {links.map((link) => (
              <li key={link.href}>
                <Link
                  href={link.href}
                  className={`rounded-sm text-muted-foreground hover:text-foreground ${focusRing}`}
                >
                  {link.label}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
      </div>
    </footer>
  );
}
