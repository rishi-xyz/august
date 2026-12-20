import { PageSkeleton } from "@/components/app/page-skeleton";

/** Shown while an org page loads; the shell around it stays. */
export default function OrgLoading() {
  return <PageSkeleton />;
}
