import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { authLinks, faqs, hero, mainId, pricing, sections } from "@/content/marketing";

import MarketingLayout from "./layout";
import LandingPage from "./page";

// The page is static, so rendering it once on the server is the whole test surface.
const html = renderToStaticMarkup(
  <MarketingLayout params={Promise.resolve({})}>
    <LandingPage />
  </MarketingLayout>,
);

describe("landing page", () => {
  it("renders the hero headline and the sign-up call to action", () => {
    expect(html).toContain("<h1");
    for (const line of hero.headline) expect(html).toContain(line);
    expect(html).toContain(`href="${authLinks.signUp.href}"`);
    expect(html).toContain(`href="${authLinks.signIn.href}"`);
  });

  // Listed literally: the header's links and outside links depend on these anchors.
  it.each(["how-it-works", "why", "self-hosted", "pricing", "faq"])(
    "renders the %s section, labelled by its heading",
    (id) => {
      expect(html).toContain(`<section id="${id}" aria-labelledby="${id}-title"`);
      expect(html).toContain(`<h2 id="${id}-title"`);
    },
  );

  it("renders every section of the content module", () => {
    for (const section of Object.values(sections)) expect(html).toContain(section.title);
  });

  it("states the suggest-only safety principle", () => {
    expect(html).toContain("It never pushes them.");
  });

  it("renders every pricing tier and FAQ question", () => {
    for (const tier of pricing.tiers) expect(html).toContain(tier.price);
    for (const faq of faqs) expect(html).toContain(faq.question.replaceAll("'", "&#x27;"));
  });

  it("has exactly one main landmark and a skip link to it", () => {
    expect(html.match(/<main\b/g)).toHaveLength(1);
    expect(html).toMatch(new RegExp(`href="#${mainId}"[^>]*>Skip to content`));
  });
});
