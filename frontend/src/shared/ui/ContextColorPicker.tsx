import { useId, type CSSProperties } from "react";
import { CONTEXT_COLORS, type ContextColor } from "../lib/contextColors";
import { strings } from "../lib/i18n";
import { ContextBadge } from "./ContextBadge";
import { Icon } from "./Icon";

interface ContextColorPickerProps {
  /** Nombre del contexto: rotula el grupo ("Color de <nombre>") y, con vista previa, va en ella. */
  name: string;
  color: ContextColor;
  onChange: (color: ContextColor) => void;
  /** Vista previa con el nombre. Configuración la apaga: su fila ya muestra la píldora con el nombre guardado. */
  preview?: boolean;
}

/** Elegir el color de un contexto. Son radios nativos: las flechas mueven la selección. */
export function ContextColorPicker({
  name,
  color,
  onChange,
  preview = true,
}: ContextColorPickerProps) {
  const group = useId();
  const trimmed = name.trim();
  return (
    <fieldset
      className="context-color-picker"
      aria-label={trimmed ? strings.contextColors.groupFor(trimmed) : strings.contextColors.label}
    >
      <legend>{strings.contextColors.label}</legend>
      <div className="context-color-options">
        {CONTEXT_COLORS.map((value) => (
          <label key={value}>
            <input
              type="radio"
              name={group}
              value={value}
              checked={color === value}
              onChange={() => {
                onChange(value);
              }}
            />
            <span
              className="context-color-swatch"
              style={{ "--ctx": `var(--ctx-${value})` } as CSSProperties}
              aria-hidden="true"
            >
              {color === value && <Icon name="check" />}
            </span>
            {strings.contextColors[value]}
          </label>
        ))}
      </div>
      {preview && (
        <p className="context-color-preview">
          <span>{strings.contextColors.preview}</span>
          <ContextBadge name={trimmed || strings.contextColors.previewEmpty} color={color} />
        </p>
      )}
    </fieldset>
  );
}
