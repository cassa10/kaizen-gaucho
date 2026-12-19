import { OPTIONAL } from "../../state/optionalQuery";
import { useMemo, useState, type RefObject } from "react";
import { strings } from "../../shared/lib/i18n";
import { useModalDialog } from "../../shared/lib/modal";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useAreaEmojis } from "./areaQueries";

const t = strings.areas;

interface Props {
  returnFocusTo: RefObject<HTMLButtonElement | null>;
  onClose: () => void;
  onChoose: (emoji: string) => void;
}

function emojiKey(value: string) {
  return value.trim().replaceAll("\uFE0F", "");
}

export function EmojiPicker({ returnFocusTo, onClose, onChoose }: Props) {
  const { data, isPending, refetch } = useAreaEmojis(OPTIONAL);
  const [group, setGroup] = useState("Smileys & Emotion");
  const [input, setInput] = useState("");
  const dialog = useModalDialog({ returnFocusTo, onClose, pending: false });
  const catalog = useMemo(
    () =>
      new Map(
        Object.values(data ?? {})
          .flat()
          .map((value) => [emojiKey(value), value]),
      ),
    [data],
  );
  const selected = catalog.get(emojiKey(input));
  const invalid = !!data && !!input && !selected;

  return (
    <dialog
      {...dialog}
      onCancel={(event) => {
        event.stopPropagation();
        dialog.onCancel(event);
      }}
      className="area-editor emoji-picker"
      aria-labelledby="emoji-title"
      onKeyDown={(event) => {
        event.stopPropagation();
        dialog.onKeyDown(event);
      }}
    >
      <h2 id="emoji-title">{t.picker}</h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (selected) onChoose(selected);
        }}
      >
        <label className="area-name">
          {t.paste}
          <input
            value={input}
            onFocus={(event) => {
              event.target.select();
            }}
            onChange={(event) => {
              setInput(event.target.value);
            }}
            aria-invalid={invalid}
            autoComplete="off"
          />
        </label>
        {invalid && <p role="alert">{t.invalidEmoji}</p>}
        {isPending ? (
          <Skeleton label={t.loadingEmojis} rows={3} />
        ) : !data ? (
          <>
            <p role="alert">{t.emojiError}</p>
            <button type="button" onClick={() => void refetch()}>
              {strings.planning.retry}
            </button>
          </>
        ) : (
          <>
            <label className="area-name">
              {t.category}
              <select
                value={group}
                onChange={(event) => {
                  setGroup(event.target.value);
                }}
              >
                {Object.entries(t.groups).map(([id, name]) => (
                  <option key={id} value={id}>
                    {name}
                  </option>
                ))}
              </select>
            </label>
            <fieldset className="area-emojis" aria-label={t.picker}>
              <div key={group} className="emoji-grid">
                {data[group].map((value) => (
                  <label key={value}>
                    <input
                      type="radio"
                      name="catalog"
                      value={value}
                      checked={selected === value}
                      onChange={() => {
                        setInput(value);
                      }}
                    />
                    {value}
                  </label>
                ))}
              </div>
            </fieldset>
          </>
        )}
        <div className="area-actions">
          <button type="button" className="area-cancel" onClick={onClose}>
            {strings.planning.cancel}
          </button>
          <button type="submit" disabled={!selected}>
            {t.choose}
          </button>
        </div>
      </form>
    </dialog>
  );
}
