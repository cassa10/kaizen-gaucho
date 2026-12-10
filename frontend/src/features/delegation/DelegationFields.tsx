import { useId } from "react";
import { strings } from "../../shared/lib/i18n";
import "./DelegationFields.css";

/** Código del contexto de sistema Delegar (RN-37). */
export const DELEGATE_CONTEXT_CODE = "delegate";

export interface Delegation {
  delegatedTo: string;
  followUpDate: string;
}

/** Delegar pide persona (sin espacios de los extremos) y fecha de seguimiento (RN-37). */
export function isDelegationComplete(delegation: Delegation): boolean {
  return delegation.delegatedTo.trim() !== "" && delegation.followUpDate !== "";
}

interface DelegationFieldsProps {
  value: Delegation;
  onChange: (value: Delegation) => void;
}

/** Persona y fecha de seguimiento de una acción delegada. Cada etiqueta va asociada a su control. */
export function DelegationFields({ value, onChange }: DelegationFieldsProps) {
  const id = useId();
  return (
    <>
      <div className="delegation-field">
        <label htmlFor={`${id}-delegated-to`}>{strings.delegation.delegatedToLabel}</label>
        <input
          id={`${id}-delegated-to`}
          type="text"
          maxLength={200}
          autoComplete="off"
          required
          value={value.delegatedTo}
          onChange={(event) => {
            onChange({ ...value, delegatedTo: event.target.value });
          }}
        />
      </div>
      <div className="delegation-field">
        <label htmlFor={`${id}-follow-up`}>{strings.delegation.followUpLabel}</label>
        <input
          id={`${id}-follow-up`}
          type="date"
          required
          value={value.followUpDate}
          onChange={(event) => {
            onChange({ ...value, followUpDate: event.target.value });
          }}
        />
      </div>
    </>
  );
}
