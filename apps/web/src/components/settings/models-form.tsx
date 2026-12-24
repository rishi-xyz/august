"use client";

import type { ModelPrice, ModelProvider, ModelSettings } from "@august/shared";
import { useState, type ComponentProps, type SubmitEvent } from "react";

import { ActionAlert } from "@/components/app/action-alert";
import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, fieldAria, Input, Select } from "@/components/ui/field";
import { focusRing } from "@/components/ui/styles";
import {
  draftFor,
  keepsKey,
  namedModels,
  providerNames,
  providers,
  purposeLabel,
  toPutModels,
  type ModelsDraft,
} from "@/lib/models";

const noPrice: ModelPrice = { input: "", output: "" };

/** Props of {@link CodeField}: a labelled input for text that is typed exactly. */
interface CodeFieldProps extends Omit<ComponentProps<typeof Input>, "id" | "onChange"> {
  id: string;
  label: string;
  hint?: string | undefined;
  onValue: (value: string) => void;
}

function CodeField({ id, label, hint, onValue, ...props }: CodeFieldProps) {
  return (
    <Field id={id} label={label} hint={hint}>
      <Input
        id={id}
        name={id}
        autoComplete="off"
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck={false}
        className="font-mono"
        {...fieldAria(id, { hint })}
        {...props}
        onChange={(event) => {
          onValue(event.target.value);
        }}
      />
    </Field>
  );
}

/** Chooses the org's own provider, key, models and prices (`PUT …/models`). */
export function ModelsForm({ settings }: { settings: ModelSettings }) {
  const org = useOrg();
  const api = useApi();
  const { pending, error, run } = useAction();
  const [draft, setDraft] = useState(() =>
    draftFor((settings.own ? settings.provider : undefined) ?? "openrouter", settings),
  );
  const [saved, setSaved] = useState(false);
  const info = providers[draft.provider];
  const keep = keepsKey(draft, settings);
  const models = namedModels(draft);

  const change = (fields: Partial<ModelsDraft>) => {
    setSaved(false);
    setDraft({ ...draft, ...fields });
  };

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaved(false);
    run(
      () => api.put("/v1/orgs/{org}/models", { path: { org: org.slug }, body: toPutModels(draft) }),
      () => {
        setSaved(true);
        setDraft({ ...draft, apiKey: "" });
      },
    );
  }

  return (
    <form onSubmit={submit} className="grid grid-cols-1 gap-4" autoComplete="off">
      <Field id="provider" label="Provider" hint={info.hint}>
        <Select
          id="provider"
          name="provider"
          value={draft.provider}
          {...fieldAria("provider", { hint: info.hint })}
          onChange={(event) => {
            setSaved(false);
            setDraft(draftFor(event.target.value as ModelProvider, settings));
          }}
        >
          {providerNames.map((name) => (
            <option key={name} value={name}>
              {providers[name].label}
            </option>
          ))}
        </Select>
      </Field>
      {info.baseUrl !== "none" || draft.baseUrl ? (
        <CodeField
          id="base-url"
          label="Address"
          type="url"
          required={info.baseUrl === "required"}
          maxLength={500}
          placeholder="https://models.example.com"
          value={draft.baseUrl}
          onValue={(baseUrl) => {
            change({ baseUrl });
          }}
        />
      ) : null}
      <CodeField
        id="api-key"
        label={info.key === "required" ? "API key" : "API key (if it needs one)"}
        hint={
          keep
            ? "A key is stored. Leave this empty to keep it."
            : "Stored encrypted, sent only to this provider, and never shown again."
        }
        type="password"
        autoComplete="new-password"
        required={info.key === "required" && !keep}
        maxLength={1000}
        value={draft.apiKey}
        onValue={(apiKey) => {
          change({ apiKey });
        }}
      />
      <CodeField
        id="model"
        label={info.model === "required" ? "Model" : "Model (optional)"}
        hint={`For every task, such as ${info.example}. It must support tool calls.`}
        required={info.model === "required"}
        maxLength={100}
        value={draft.model}
        onValue={(model) => {
          change({ model });
        }}
      />
      <details>
        <summary className={`w-fit cursor-pointer rounded-sm text-sm font-medium ${focusRing}`}>
          Other models for some tasks
        </summary>
        <div className="mt-3 grid grid-cols-1 gap-4 sm:grid-cols-2">
          {Object.keys(settings.models).map((purpose) => (
            <CodeField
              key={purpose}
              id={`model-${purpose}`}
              label={purposeLabel(purpose)}
              maxLength={100}
              value={draft.overrides[purpose] ?? ""}
              onValue={(model) => {
                change({ overrides: { ...draft.overrides, [purpose]: model } });
              }}
            />
          ))}
        </div>
      </details>
      {info.prices === "none"
        ? null
        : models.map((model) => (
            <PriceFields
              key={model}
              model={model}
              required={info.prices === "required"}
              price={draft.prices[model] ?? noPrice}
              onPrice={(price) => {
                change({ prices: { ...draft.prices, [model]: price } });
              }}
            />
          ))}
      <ActionAlert error={error} />
      {saved ? (
        <Alert tone="success">Saved. Model calls from now on go to your provider.</Alert>
      ) : null}
      <div>
        <Button type="submit" pending={pending}>
          {settings.own ? "Save changes" : "Use this provider"}
        </Button>
      </div>
    </form>
  );
}

const priceParts = [
  { part: "input", label: "Input" },
  { part: "output", label: "Output" },
  { part: "cache_read", label: "Cached input (optional)" },
] as const;

/** What one model costs; the run's budget is counted with it. */
function PriceFields({
  model,
  required,
  price,
  onPrice,
}: {
  model: string;
  required: boolean;
  price: ModelPrice;
  onPrice: (price: ModelPrice) => void;
}) {
  return (
    <fieldset className="grid grid-cols-1 gap-3">
      <legend className="mb-1.5 text-sm font-medium">
        Price of <span className="font-mono break-all">{model}</span>
      </legend>
      <p className="text-sm text-muted-foreground">
        In USD per million tokens. A run stops at its budget, which is counted with this.
        {required ? " Enter 0 if it's free." : " Leave it empty for a model August knows."}
      </p>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        {priceParts.map(({ part, label }) => (
          <CodeField
            key={part}
            id={`price-${part}-${model}`}
            label={label}
            inputMode="decimal"
            pattern="[0-9]+(\.[0-9]+)?"
            title="An amount such as 0.30"
            maxLength={20}
            required={part !== "cache_read" && (required || Boolean(price.input || price.output))}
            value={price[part] ?? ""}
            onValue={(value) => {
              onPrice({ ...price, [part]: value });
            }}
          />
        ))}
      </div>
    </fieldset>
  );
}
