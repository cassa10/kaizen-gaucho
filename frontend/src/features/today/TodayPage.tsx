import type { components } from "../../api/generated/schema";
import { strings } from "../../shared/lib/i18n";
import { PlanSection } from "./PlanSection";
import { useSetToday, useToday } from "./queries";
import "./TodayPage.css";

type TodayAction = components["schemas"]["TodayAction"];

const OVERDUE_ID = "today-overdue";
const DUE_TODAY_ID = "today-due";

/** Para hoy: vencidas arriba, las de hoy abajo. El vencimiento lo decide el servidor (ADR-0011). */
export function TodayPage() {
  const today = useToday();
  const setToday = useSetToday();
  const actions = today.data?.actions ?? [];
  const overdue = actions.filter((action) => action.due_status === "overdue");
  const dueToday = actions.filter((action) => action.due_status !== "overdue");
  const removingId = setToday.isPending ? setToday.variables.id : null;

  return (
    <div className="today">
      <h1 className="today-title">{strings.today.title}</h1>
      {today.isPending && <p role="status">{strings.today.loading}</p>}
      {today.isError && (
        <p role="alert" className="today-error">
          {strings.today.loadError}
        </p>
      )}
      {today.data && (
        <p className="today-date">
          <time dateTime={today.data.date}>{today.data.date}</time>
        </p>
      )}
      {today.data && <PlanSection today={today.data.date} />}
      {today.data && actions.length === 0 && <p className="today-empty">{strings.today.empty}</p>}
      {overdue.length > 0 && (
        <TodaySection
          id={OVERDUE_ID}
          title={strings.today.overdue}
          actions={overdue}
          removingId={removingId}
          onRemove={(id) => {
            setToday.mutate({ id, today: false });
          }}
        />
      )}
      {dueToday.length > 0 && (
        <TodaySection
          id={DUE_TODAY_ID}
          title={strings.today.label}
          actions={dueToday}
          removingId={removingId}
          onRemove={(id) => {
            setToday.mutate({ id, today: false });
          }}
        />
      )}
      {setToday.isError && (
        <p role="alert" className="today-error">
          {strings.today.errors.set}
        </p>
      )}
    </div>
  );
}

interface TodaySectionProps {
  id: string;
  title: string;
  actions: TodayAction[];
  removingId: string | null;
  onRemove: (id: string) => void;
}

function TodaySection({ id, title, actions, removingId, onRemove }: TodaySectionProps) {
  return (
    <section aria-labelledby={id} className="today-section">
      <h2 id={id} className="today-section-title">
        {title}
      </h2>
      <ul className="today-list">
        {actions.map((action) => (
          <li key={action.id} className="today-row">
            <div className="today-row-body">
              <p className="today-row-title">{action.title}</p>
              {action.segment_name && <span className="today-row-meta">{action.segment_name}</span>}
            </div>
            {action.due_status === "overdue" && (
              <span className="today-badge">{strings.today.overdue}</span>
            )}
            <button
              type="button"
              className="today-remove"
              disabled={removingId === action.id}
              aria-label={strings.today.removeFor(action.title)}
              onClick={() => {
                onRemove(action.id);
              }}
            >
              {strings.today.remove}
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
