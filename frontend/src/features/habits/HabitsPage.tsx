import { useEffect, useRef, useState } from "react";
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
  const list = useHabits();
  const navigate = useNavigate();
  const fromHabits = useLocation().state === "habits";
  const desktop = useIsDesktop();
  const creating = !!useMatch("/habitos/nuevo");
  const editId = useMatch("/habitos/:id/editar")?.params.id;
  const matchedId = useMatch("/habitos/:id")?.params.id;
  const detailId = creating ? undefined : (editId ?? matchedId);
  const editing = creating || !!editId;
  const mobileDetail = !!detailId && !desktop;
  const today = list.data;
  const selected = detailId
    ? today?.habits.find((habit) => habit.id === detailId)
    : desktop
      ? today?.habits[0]
      : undefined;
  const opener = useRef<HTMLButtonElement>(null);
  const [announcement, setAnnouncement] = useState("");
  const [removing, setRemoving] = useState<TrackedHabit>();
  const close = () => {
    if (fromHabits) void navigate(-1);
    else void navigate(editId ? `/habitos/${editId}` : "/habitos", { replace: true });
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

  const editor = (creating || (editId && selected && today)) && (
    <HabitEditor
      key={editId ?? "new"}
      editing={editId && selected && today ? { habit: selected, date: today.date } : undefined}
      desktop={desktop}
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
        setAnnouncement(t.removed);
        if (detailId) void navigate("/habitos", { replace: true });
      }}
    />
  );
  const detail = selected && today && (
    <HabitDetail
      key={selected.id}
      habit={selected}
      date={today.date}
      desktop={desktop}
      onEdit={(button) => {
        opener.current = button;
        setAnnouncement("");
        void navigate(`/habitos/${selected.id}/editar`, { state: "habits" });
      }}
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
        <Link to="/habitos" className="habit-back">
          <Icon name="next" />
          {t.title}
        </Link>
        <p role="status" className="visually-hidden">
          {announcement}
        </p>
        {list.isPending && <Skeleton label={t.loading} />}
        {list.isError && <p role="alert">{t.progressError}</p>}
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
        void navigate("/habitos/nuevo", { state: "habits" });
      }}
    >
      <Icon name="plus" />
      {today?.habits.length ? t.add : t.create}
    </button>
  );

  return (
    <section className="habits-page">
      <header className="habits-header">
        <h1 ref={heading} tabIndex={-1}>
          {t.title}
        </h1>
        {!!today?.habits.length && add}
        {today && (
          <time className="habits-date" dateTime={today.date}>
            {formatDate.format(new Date(today.date))}
          </time>
        )}
      </header>
      <p role="status" className="visually-hidden">
        {announcement}
      </p>
      {list.isPending && <Skeleton label={t.loading} />}
      {today &&
        (today.habits.length ? (
          <div className="habits-layout">
            <section aria-labelledby="habit-list-title">
              <h2 id="habit-list-title">{t.list}</h2>
              <ul className="habits-list" role="list">
                {today.habits.map((habit) => (
                  <HabitCard
                    key={habit.id}
                    habit={habit}
                    date={today.date}
                    selected={habit.id === selected?.id}
                  />
                ))}
              </ul>
            </section>
            {detail ?? (detailId && <p role="status">{t.notFound}</p>)}
          </div>
        ) : (
          <div className="habits-empty">
            <span className="habit-empty-icon">
              <Icon name="habits" />
            </span>
            <h2>{detailId ? t.notFound : t.empty}</h2>
            <p>{t.emptyDetail}</p>
            {add}
          </div>
        ))}
      {editor}
      {confirmation}
    </section>
  );
}
