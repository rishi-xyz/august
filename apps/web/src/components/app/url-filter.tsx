import type { Repo } from "@august/shared";
import Form from "next/form";

import { Button } from "@/components/ui/button";

import { FilterSelect } from "./filter-select";

/** One choice in a {@link FilterField}. */
export interface FilterOption {
  value: string;
  label: string;
}

/** One select of a {@link UrlFilter}. */
export interface FilterField {
  /** The query parameter; also makes the control's id. */
  name: string;
  label: string;
  /** The current value; "" is the option that filters nothing. */
  value: string;
  options: FilterOption[];
}

/** Props of {@link UrlFilter}. */
export interface UrlFilterProps {
  /** The page the filter narrows. */
  action: string;
  fields: FilterField[];
}

/** The repository filter every list shares. */
export function repoField(repos: Repo[], value: string | undefined): FilterField {
  return {
    name: "repo",
    label: "Repository",
    value: value ?? "",
    options: [
      { value: "", label: "All repositories" },
      ...repos.map((repo) => ({ value: repo.id, label: repo.full_name })),
    ],
  };
}

/** Selects that narrow a page through its URL, so a filtered page can be shared. */
export function UrlFilter({ action, fields }: UrlFilterProps) {
  return (
    <Form action={action} className="flex flex-wrap items-center gap-2">
      {fields.map((field) => (
        <FilterSelect key={field.name} field={field} />
      ))}
      <noscript>
        <Button type="submit" variant="secondary" size="sm">
          Filter
        </Button>
      </noscript>
    </Form>
  );
}
