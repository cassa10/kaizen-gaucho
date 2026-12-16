import { useId } from "react";
import { setTheme, useTheme } from "../../state/theme";
import { strings } from "../lib/i18n";
import { Icon } from "./Icon";

export function ThemePicker({ compact = false }: { compact?: boolean }) {
  const theme = useTheme();
  const group = useId();
  return (
    <fieldset className={compact ? "theme-picker is-compact" : "theme-picker"}>
      <legend>{strings.theme.label}</legend>
      <div>
        {(["light", "dark", "system"] as const).map((value) => (
          <label key={value} title={strings.theme[value]}>
            <input
              type="radio"
              name={group}
              value={value}
              aria-label={strings.theme[value]}
              checked={theme === value}
              onChange={() => {
                setTheme(value);
              }}
            />
            {compact ? <Icon name={value} /> : strings.theme[value]}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
