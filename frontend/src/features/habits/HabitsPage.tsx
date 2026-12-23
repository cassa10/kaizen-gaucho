import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Link, useLocation, useMatch, useNavigate } from "react-router";
import { strings } from "../../shared/lib/i18n";
import { useIsDesktop } from "../../shared/lib/useIsDesktop";
import { Icon } from "../../shared/ui/Icon";
import { Skeleton } from "../../shared/ui/Skeleton";
import { useHabits, type TrackedHabit } from "./queries";
import { HabitCard } from "./HabitCard";
import { HabitDeleteDialog } from "./HabitDeleteDialog";
import { HabitDetail } from "./HabitDetail";
import { HabitEditor } from "./HabitEditor";
import "./HabitsPage.css";

const t = strings.habits;
const formatDate = new Intl.DateTimeFormat("es-AR", { dateStyle: "full", timeZone: "UTC" });

export function HabitsPage() {
  const archived = !!useMatch("/habitos/archivados/*");
  const list = useHabits(archived);
  const navigate = useNavigate();
  // Desde dónde se abrió el editor y si arranca en la meta (aviso de sugerencia).
  const navigation = useLocation().state as { from?: string; focus?: string } | null;
  const fromHabits = navigation?.from === "habits";
  const focusGoal = navigation?.focus === "goal";
  const desktop = useIsDesktop();
  const creating = !!useMatch("/habitos/nuevo");
  const editId = useMatch("/habitos/:id/editar")?.params.id;
  const matchedId = useMatch("/habitos/:id")?.params.id;
  const archivedId = useMatch("/habitos/archivados/:id")?.params.id;
  const listPath = archived ? "/habitos/archivados" : "/habitos";
  const detailId = archived ? archivedId : creating ? undefined : (editId ?? matchedId);
  const editing = creating || !!editId;
  const mobileDetail = !!detailId && !desktop;
  const today = list.data;
  const done = today?.habits.filter((habit) => habit.completed_today).length ?? 0;
  // Hacia abajo: 100 % solo con todos hechos (RN-63). Pondera por peso; sin peso cuenta como 1 (RN-64).
  const weightOf = (habit: TrackedHabit) => habit.weight ?? 1;
  const totalWeight = today?.habits.reduce((sum, habit) => sum + weightOf(habit), 0) ?? 0;
  const doneWeight =
    today?.habits.reduce((sum, habit) => sum + (habit.completed_today ? weightOf(habit) : 0), 0) ??
    0;
  const percent = Math.floor((doneWeight * 100) / (totalWeight || 1));
  const selected = detailId
    ? today?.habits.find((habit) => habit.id === detailId)
    : desktop
      ? today?.habits[0]
      : undefined;
  const opener = useRef<HTMLElement>(null);
  const [announcement, setAnnouncement] = useState("");
  const [removing, setRemoving] = useState<TrackedHabit>();
  const close = () => {
    if (fromHabits) void navigate(-1);
    else void navigate(editId ? `/habitos/${editId}` : "/habitos", { replace: true });
  };
  const rememberOpener = (element: HTMLElement) => {
    opener.current = element;
    setAnnouncement("");
  };

  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (!editing && !mobileDetail && (!opener.current?.isConnected || announcement)) {
      heading.current?.focus();
    }
  }, [editing, announcement, mobileDetail]);

  function saved() {
    setAnnouncement(editId ? t.edited : t.saved);
    close();
  }

  function returnToList(message: string) {
    setAnnouncement(message);
    if (detailId) void navigate(listPath, { replace: true });
  }

  const editor = (creating || (editId && selected && today)) && (
    <HabitEditor
      key={editId ?? "new"}
      editing={editId && selected && today ? { habit: selected, date: today.date } : undefined}
      desktop={desktop}
      focusGoal={focusGoal}
      onClose={close}
      onSaved={saved}
      returnFocusTo={opener}
    />
  );
  if (!desktop && editor) return editor;

  const confirmation = removing && (
    <HabitDeleteDialog
      key={`delete-${removing.id}`}
      habit={removing}
      returnFocusTo={opener}
      onClose={() => {
        setRemoving(undefined);
      }}
      onDeleted={() => {
        setRemoving(undefined);
        returnToList(t.removed);
      }}
    />
  );
  const detail = selected && today && (
    <HabitDetail
      key={selected.id}
      habit={selected}
      date={today.date}
      desktop={desktop}
      archived={archived}
      onArchiveChange={() => {
        returnToList(archived ? t.unarchived : t.archived);
      }}
      onEdit={(button) => {
        rememberOpener(button);
        void navigate(`/habitos/${selected.id}/editar`, { state: { from: "habits" } });
      }}
      onSuggestion={rememberOpener}
      onRemove={(button) => {
        opener.current = button;
        setAnnouncement("");
        setRemoving(selected);
      }}
    />
  );
  if (mobileDetail) {
    return (
      <section className="habits-page">
        <Link to={listPath} className="habit-back">
          <Icon name="next" />
          {archived ? t.archivedList : t.title}
        </Link>
        <p role="status" className="visually-hidden">
          {announcement}
        </p>
        {list.isPending && <Skeleton label={t.loading} />}
        {list.isError && <p role="alert">{t.listError}</p>}
        {today && (detail ?? <h1>{t.notFound}</h1>)}
        {confirmation}
      </section>
    );
  }

  const add = (
    <button
      type="button"
      className="habit-button primary"
      aria-haspopup={desktop ? "dialog" : undefined}
      onClick={(event) => {
        opener.current = event.currentTarget;
        setAnnouncement("");
        void navigate("/habitos/nuevo", { state: { from: "habits" } });
      }}
    >
      <Icon name="plus" />
      {today?.habits.length ? t.add : t.create}
    </button>
  );

  const listHeader = (
    <header className="habit-list-header">
      <div className="habit-list-title">
        <h2 id="habit-list-title">{archived ? t.archivedList : t.list}</h2>
        {!archived && !!today?.habits.length && (
          <span
            className="habits-day-ring"
            role="img"
            aria-label={t.dayProgress(done, today.habits.length, percent)}
            // Con foco, el valor también se ve con teclado y al tocar.
            tabIndex={0}
            data-tip={t.dayPercent(percent)}
            style={{ "--percent": percent } as CSSProperties}
          />
        )}
      </div>
      <Link className="habit-button" to={archived ? "/habitos" : "/habitos/archivados"}>
        <Icon name={archived ? "habits" : "archive"} />
        {archived ? t.list : t.archivedList}
      </Link>
    </header>
  );
  return (
    <section className="habits-page">
      <header className="habits-header">
        <h1 ref={heading} tabIndex={-1}>
          {t.title}
        </h1>
        {!archived && !!today?.habits.length && add}
        {!archived && today && (
          <time className="habits-date" dateTime={today.date}>
            {formatDate.format(new Date(today.date))}
          </time>
        )}
      </header>
      <p role="status" className="visually-hidden">
        {announcement}
      </p>
      {list.isPending && <Skeleton label={t.loading} />}
      {list.isError && <p role="alert">{t.listError}</p>}
      {today &&
        (today.habits.length ? (
          <div className="habits-layout">
            <section aria-labelledby="habit-list-title">
              {listHeader}
              <ul className="habits-list" role="list">
                {today.habits.map((habit) => (
                  <HabitCard
                    key={habit.id}
                    habit={habit}
                    date={today.date}
                    selected={habit.id === selected?.id}
                    archived={archived}
                    onSuggestion={rememberOpener}
                  />
                ))}
              </ul>
            </section>
            {detail ?? (detailId && <p role="status">{t.notFound}</p>)}
          </div>
        ) : (
          <section aria-labelledby="habit-list-title">
            {listHeader}
            <div className="habits-empty">
              <span className="habit-empty-icon">
                <Icon name={archived ? "archive" : "habits"} />
              </span>
              <h2>{detailId ? t.notFound : archived ? t.emptyArchived : t.empty}</h2>
              {!archived && <p>{t.emptyDetail}</p>}
              {!archived && add}
            </div>
          </section>
        ))}
      {editor}
      {confirmation}
    </section>
  );
}
