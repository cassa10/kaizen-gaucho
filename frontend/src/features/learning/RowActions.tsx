import { strings } from "../../shared/lib/i18n";
import { Icon } from "../../shared/ui/Icon";

const t = strings.readings;

/** Editar y eliminar de una fila, solo con ícono: el nombre accesible lleva el título y el tooltip, la acción. */
export function RowActions({
  title,
  onEdit,
  onDelete,
}: {
  title: string;
  onEdit: (button: HTMLButtonElement) => void;
  onDelete: (button: HTMLButtonElement) => void;
}) {
  return (
    <div className="reading-row-actions">
      <button
        type="button"
        className="reading-icon-button"
        aria-label={t.editFor(title)}
        data-tooltip={strings.learning.edit}
        aria-haspopup="dialog"
        onClick={(event) => {
          onEdit(event.currentTarget);
        }}
      >
        <Icon name="pencil" />
      </button>
      <button
        type="button"
        className="reading-icon-button is-danger"
        aria-label={t.deleteFor(title)}
        data-tooltip={t.delete}
        aria-haspopup="dialog"
        onClick={(event) => {
          onDelete(event.currentTarget);
        }}
      >
        <Icon name="trash" />
      </button>
    </div>
  );
}
