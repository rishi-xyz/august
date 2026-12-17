import { ClosingCta } from "@/components/marketing/closing-cta";
import { Faq } from "@/components/marketing/faq";
import { Hero } from "@/components/marketing/hero";
import { HowItWorks } from "@/components/marketing/how-it-works";
import { PricingTeaser } from "@/components/marketing/pricing-teaser";
import { SelfHosted } from "@/components/marketing/self-hosted";
import { ValueBlocks } from "@/components/marketing/value-blocks";

/** Landing page (.docs/04-frontend/landing.md). Static; copy lives in `@/content/marketing`. */
export default function LandingPage() {
  return (
    <>
      <Hero />
      <HowItWorks />
      <ValueBlocks />
      <SelfHosted />
      <PricingTeaser />
      <Faq />
      <ClosingCta />
    </>
  );
}
