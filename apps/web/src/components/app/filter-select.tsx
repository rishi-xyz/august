"use client";

import { useState } from "react";

import { Select } from "@/components/ui/field";

import type { FilterField } from "./url-filter";

/** One select of a filter; choosing an option applies it at once. It keeps focus, so a keyboard user can go on choosing. */
export function FilterSelect({ field: { name, label, value, options } }: { field: FilterField }) {
  const [shown, setShown] = useState({ chosen: value, applied: value });
  // The URL moved on (Back, "Show all runs"): show what it holds now.
  if (shown.applied !== value) {
    setShown({ chosen: value, applied: value });
  }
  return (
    <Select
      name={name}
      aria-label={label}
      value={shown.chosen}
      onChange={(event) => {
        setShown({ chosen: event.target.value, applied: value });
        event.target.form?.requestSubmit();
      }}
      className="max-w-64"
    >
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </Select>
  );
}
