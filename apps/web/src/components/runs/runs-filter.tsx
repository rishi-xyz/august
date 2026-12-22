import type { Repo, RunStatus } from "@august/shared";
import Form from "next/form";

import { runStatusLook } from "@/components/status-pill";
import { Button } from "@/components/ui/button";
import { Field, Select } from "@/components/ui/field";

/** What the runs list is narrowed to; the URL holds it, so a filtered list can be shared. */
export interface RunsFilterValues {
  repo?: string | undefined;
  status?: RunStatus | undefined;
}

/** Props of {@link RunsFilter}. */
export interface RunsFilterProps {
  /** The runs page. */
  action: string;
  repos: Repo[];
  values: RunsFilterValues;
}

/** Filters the runs list by repository and status, through the URL. */
export function RunsFilter({ action, repos, values }: RunsFilterProps) {
  return (
    <Form action={action} className="flex flex-wrap items-end gap-3">
      <Field id="runs-repo" label="Repository">
        <Select id="runs-repo" name="repo" defaultValue={values.repo ?? ""}>
          <option value="">All repositories</option>
          {repos.map((repo) => (
            <option key={repo.id} value={repo.id}>
              {repo.full_name}
            </option>
          ))}
        </Select>
      </Field>
      <Field id="runs-status" label="Status">
        <Select id="runs-status" name="status" defaultValue={values.status ?? ""}>
          <option value="">Any status</option>
          {Object.entries(runStatusLook).map(([status, { label }]) => (
            <option key={status} value={status}>
              {label}
            </option>
          ))}
        </Select>
      </Field>
      <Button type="submit" variant="secondary" size="sm" className="mb-0.5">
        Filter
      </Button>
    </Form>
  );
}
