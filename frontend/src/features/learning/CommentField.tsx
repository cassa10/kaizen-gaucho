import type { Ref } from "react";
import { strings } from "../../shared/lib/i18n";
import { length } from "./fields";

const t = strings.notes;
export const COMMENT_MAX = 500;

/** Comentario de una nota, con el contador de puntos de código. */
export function CommentField({
  ref,
  value,
  onChange,
}: {
  ref?: Ref<HTMLTextAreaElement>;
  value: string;
  onChange: (value: string) => void;
}) {
  const count = length(value);
  const tooLong = count > COMMENT_MAX;
  return (
    <div>
      <label className="resource-field">
        {t.comment}
        <textarea
          ref={ref}
          value={value}
          aria-invalid={tooLong}
          aria-describedby={
            tooLong ? "note-comment-error note-comment-count" : "note-comment-count"
          }
          onChange={(event) => {
            onChange(event.target.value);
          }}
        />
      </label>
      {tooLong && (
        <p id="note-comment-error" role="alert">
          {t.commentError}
        </p>
      )}
      <p id="note-comment-count" className="note-count">
        {count} / {COMMENT_MAX}
      </p>
    </div>
  );
}
