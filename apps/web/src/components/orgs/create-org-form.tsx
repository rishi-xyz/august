"use client";

import { useState, type SubmitEvent } from "react";

import { useAction, useApi } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, fieldIds, Input } from "@/components/ui/field";
import { onboardingSegment, orgPath } from "@/config/routes";

import { maxSlugLength, slugify, slugPattern } from "./slug";

/** Names a new org (`POST /v1/orgs`); the slug follows the name until edited by hand. */
export function CreateOrgForm() {
  const api = useApi();
  const { pending, error, run } = useAction();
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    let created = "";
    run(
      async () => {
        created = (await api.post("/v1/orgs", { body: { name: name.trim(), slug } })).slug;
      },
      () => {
        window.location.assign(orgPath(created, onboardingSegment));
      },
    );
  }

  return (
    <form onSubmit={submit} className="grid gap-5">
      <Field id="org-name" label="Name" hint="Usually your company or team.">
        <Input
          id="org-name"
          name="name"
          required
          maxLength={100}
          autoComplete="organization"
          value={name}
          onChange={(event) => {
            setName(event.target.value);
            if (!slugEdited) {
              setSlug(slugify(event.target.value));
            }
          }}
          aria-describedby={fieldIds("org-name").hint}
        />
      </Field>
      <Field
        id="org-slug"
        label="URL"
        hint={`Lowercase letters, numbers and dashes. Your dashboard will live at /${slug || "your-org"}.`}
      >
        <Input
          id="org-slug"
          name="slug"
          required
          maxLength={maxSlugLength}
          pattern={slugPattern}
          spellCheck={false}
          autoCapitalize="none"
          value={slug}
          onChange={(event) => {
            setSlugEdited(true);
            setSlug(event.target.value.toLowerCase());
          }}
          aria-describedby={fieldIds("org-slug").hint}
        />
      </Field>
      {error ? (
        <Alert tone="error" requestId={error.requestId}>
          {error.message}
        </Alert>
      ) : null}
      <div>
        <Button type="submit" pending={pending}>
          Create org
        </Button>
      </div>
    </form>
  );
}
