import { ButtonLink } from "@/components/ui/button-link";
import { SkipLink } from "@/components/ui/skip-link";
import { Wordmark } from "@/components/ui/wordmark";
import { authLinks, mainId, navLinks } from "@/content/marketing";

import { containerClassName } from "./section";

/** Marketing-site header: skip link, wordmark, section links and the auth calls to action. */
export function SiteHeader() {
  return (
    <header className="sticky top-0 z-40 border-b border-border bg-background/85 backdrop-blur">
      <SkipLink target={mainId} />
      <div className={`${containerClassName} flex h-16 items-center gap-8`}>
        <Wordmark />
        <nav aria-label="Main" className="hidden md:block">
          <ul className="flex gap-1">
            {navLinks.map((link) => (
              <li key={link.href}>
                <ButtonLink href={link.href} variant="ghost" size="sm">
                  {link.label}
                </ButtonLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className="ml-auto flex items-center gap-2">
          <ButtonLink href={authLinks.signIn.href} variant="ghost" size="sm">
            {authLinks.signIn.label}
          </ButtonLink>
          {/* Below sm the hero's own call to action is the first thing on screen. */}
          <span className="hidden sm:block">
            <ButtonLink href={authLinks.signUp.href} size="sm">
              {authLinks.signUp.label}
            </ButtonLink>
          </span>
        </div>
      </div>
    </header>
  );
}
