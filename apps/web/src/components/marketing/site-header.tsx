import Link from "next/link";

import { ButtonLink } from "@/components/ui/button-link";
import { focusRing } from "@/components/ui/styles";
import { authLinks, mainId, navLinks, site } from "@/content/marketing";

import { LogoMark } from "./icons";
import { containerClassName } from "./section";

/** The product wordmark, linking home. Shared by the header and the footer. */
export function Wordmark() {
  return (
    <Link
      href="/"
      className={`flex items-center gap-2 rounded-md text-lg font-semibold tracking-tight ${focusRing}`}
    >
      <LogoMark className="size-6 text-primary" />
      {site.name}
    </Link>
  );
}

/** Marketing-site header: skip link, wordmark, section links and the auth calls to action. */
export function SiteHeader() {
  return (
    <header className="sticky top-0 z-40 border-b border-border bg-background/85 backdrop-blur">
      <a
        href={`#${mainId}`}
        className={`sr-only rounded-md border border-border bg-background shadow-md focus:not-sr-only focus:absolute focus:top-3 focus:left-3 focus:z-50 focus:px-4 focus:py-2 ${focusRing}`}
      >
        Skip to content
      </a>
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
