import { ButtonLink } from "@/components/ui/button-link";
import { EmptyState } from "@/components/ui/states";
import { appHomePath } from "@/config/routes";

/** A page or record under the org that doesn't exist (or the caller can't see). */
export default function OrgNotFound() {
  return (
    <EmptyState
      title="Nothing here"
      description="This page doesn't exist, or it was removed."
      action={
        <ButtonLink href={appHomePath} variant="secondary" size="sm">
          Go to your dashboard
        </ButtonLink>
      }
    />
  );
}
