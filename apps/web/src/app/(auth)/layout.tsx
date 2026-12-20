import { SkipLink } from "@/components/ui/skip-link";
import { Wordmark } from "@/components/ui/wordmark";

const mainId = "main";

/** Shell of the sign-in pages: the wordmark and one centred card, no session needed. */
export default function AuthLayout({ children }: LayoutProps<"/">) {
  return (
    <div className="flex min-h-full flex-1 flex-col bg-muted/40">
      <SkipLink target={mainId} />
      <header className="flex h-16 items-center px-6">
        <Wordmark />
      </header>
      <main
        id={mainId}
        tabIndex={-1}
        className="flex flex-1 items-start justify-center px-4 pt-8 pb-16 focus:outline-none sm:pt-16"
      >
        {children}
      </main>
    </div>
  );
}
