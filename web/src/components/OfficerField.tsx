import { useState, type ComponentProps } from "react";
import { errorMessage } from "../api/errors.ts";
import { Field } from "./Form.tsx";

const limits = { heading: 60, category: 60, budget: 120, line: 200, entry: 500 };
type Kind = keyof typeof limits;

// Match Go strings.TrimSpace, including U+0085 but not U+FEFF.
export function trimOfficerText(value: string) {
  return value.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, "");
}

export function lengthError(value: string, kind: Kind) {
  if (Array.from(trimOfficerText(value)).length <= limits[kind]) return null;
  if (kind === "entry") return errorMessage("description_too_long");
  if (kind === "line") return errorMessage("description_too_long", "budget");
  return errorMessage("name_too_long", kind);
}

type Props = ComponentProps<typeof Field> & { kind: Exclude<Kind, "heading"> };

export function OfficerField({ kind, error, onChange, ...props }: Props) {
  const [draft, setDraft] = useState("");
  const value = typeof props.value === "string" ? props.value : draft;
  const warning = lengthError(value, kind);
  // HTML counts UTF-16 units. The larger ceiling must not cut off valid emoji.
  return (
    <div aria-live="polite">
      <Field
        {...props}
        hint={`Máximo: ${limits[kind]} caracteres.`}
        maxLength={kind === "entry" ? 8192 : 4096}
        error={warning ?? error}
        onChange={(event) => {
          if (props.value === undefined) setDraft(event.target.value);
          onChange?.(event);
        }}
      />
    </div>
  );
}
