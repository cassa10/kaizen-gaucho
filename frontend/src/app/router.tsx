import { createRoutesFromElements, Navigate, Outlet, Route } from "react-router";
import { LoginPage } from "../features/auth/LoginPage";
import { ErrorDialogProvider } from "../shared/ui/ErrorDialog";
import { ErrorView } from "./ErrorView";
import { NotFoundPage } from "./NotFoundPage";
import { PublicLayout } from "./PublicLayout";
import { PublicOnly, RequireAuth } from "./guards";
import { lazyRoute } from "./lazyRoute";

// Las pantallas privadas se descargan recién cuando la guarda permite renderizarlas.
const AppShell = lazyRoute(() => import("./AppShell").then((module) => module.AppShell));
const InboxPage = lazyRoute(() =>
  import("../features/inbox/InboxPage").then((module) => module.InboxPage),
);
const TodayPage = lazyRoute(() =>
  import("../features/today/TodayPage").then((module) => module.TodayPage),
);
const KanbanPage = lazyRoute(() =>
  import("../features/kanban/KanbanPage").then((module) => module.KanbanPage),
);
const ProjectsPage = lazyRoute(() =>
  import("../features/projects/ProjectsPage").then((module) => module.ProjectsPage),
);
const ProjectDetailPage = lazyRoute(() =>
  import("../features/projects/ProjectDetailPage").then((module) => module.ProjectDetailPage),
);
const PlanningPage = lazyRoute(() =>
  import("../features/planning/PlanningPage").then((module) => module.PlanningPage),
);
const AreasPage = lazyRoute(() =>
  import("../features/planning/AreasPage").then((module) => module.AreasPage),
);
const GoalsPage = lazyRoute(() =>
  import("../features/planning/GoalsPage").then((module) => module.GoalsPage),
);
const AnnualVisionPage = lazyRoute(() =>
  import("../features/planning/AnnualVisionPage").then((module) => module.AnnualVisionPage),
);
const MonthlyReviewPage = lazyRoute(() =>
  import("../features/review/MonthlyReviewPage").then((module) => module.MonthlyReviewPage),
);
const RemindersPage = lazyRoute(() =>
  import("../features/reminders/RemindersPage").then((module) => module.RemindersPage),
);
const HabitsPage = lazyRoute(() =>
  import("../features/habits/HabitsPage").then((module) => module.HabitsPage),
);
const ResourcesPage = lazyRoute(() =>
  import("../features/learning/ResourcesPage").then((module) => module.ResourcesPage),
);
const ResourceDetailPage = lazyRoute(() =>
  import("../features/learning/ResourceDetailPage").then((module) => module.ResourceDetailPage),
);
const ReadingsPage = lazyRoute(() =>
  import("../features/learning/ReadingsPage").then((module) => module.ReadingsPage),
);
const NotesPage = lazyRoute(() =>
  import("../features/learning/NotesPage").then((module) => module.NotesPage),
);
const WeeklyReviewPage = lazyRoute(() =>
  import("../features/review/WeeklyReviewPage").then((module) => module.WeeklyReviewPage),
);
const SettingsPage = lazyRoute(() =>
  import("../features/settings/SettingsPage").then((module) => module.SettingsPage),
);

const GuidePage = lazyRoute(() =>
  import("../features/guide/GuidePage").then((module) => module.GuidePage),
);

function Root() {
  return (
    <ErrorDialogProvider>
      <Outlet />
    </ErrorDialogProvider>
  );
}

// Un error de render o de carga cae en el errorElement más cercano: el de las pantallas deja el marco de la app (menú) en pie;
// el de la raíz atrapa lo que falle fuera de ellas (el marco, las guardas, el login).
export const appRoutes = createRoutesFromElements(
  <Route
    element={<Root />}
    errorElement={
      <PublicLayout>
        <main>
          <ErrorView />
        </main>
      </PublicLayout>
    }
  >
    <Route element={<PublicOnly />}>
      <Route
        path="/login"
        element={
          <PublicLayout>
            <LoginPage />
          </PublicLayout>
        }
      />
    </Route>
    <Route element={<RequireAuth />}>
      <Route element={<AppShell />}>
        <Route errorElement={<ErrorView />}>
          <Route path="/" element={<InboxPage />} />
          <Route path="/hoy" element={<TodayPage />} />
          <Route path="/kanban" element={<KanbanPage />} />
          <Route path="/proyectos" element={<ProjectsPage />} />
          <Route path="/proyectos/:id" element={<ProjectDetailPage />} />
          <Route path="/planificacion" element={<PlanningPage />} />
          <Route path="/planificacion/areas" element={<AreasPage />} />
          <Route path="/planificacion/objetivos" element={<GoalsPage />} />
          <Route path="/planificacion/vision-anual" element={<AnnualVisionPage />} />
          <Route path="/planificacion/revision-mensual" element={<MonthlyReviewPage />} />
          <Route path="/recordatorios" element={<RemindersPage />} />
          <Route path="/habitos" element={<HabitsPage />} />
          <Route path="/habitos/nuevo" element={<HabitsPage />} />
          <Route path="/habitos/archivados" element={<HabitsPage />} />
          <Route path="/habitos/archivados/:id" element={<HabitsPage />} />
          <Route path="/habitos/:id" element={<HabitsPage />} />
          <Route path="/habitos/:id/editar" element={<HabitsPage />} />
          <Route path="/aprendizaje" element={<Navigate to="/aprendizaje/para-leer" replace />} />
          <Route path="/aprendizaje/para-leer" element={<ReadingsPage />} />
          <Route path="/aprendizaje/notas" element={<NotesPage />} />
          <Route path="/aprendizaje/recursos" element={<ResourcesPage />} />
          <Route path="/aprendizaje/recursos/:id" element={<ResourceDetailPage />} />
          <Route path="/revision" element={<WeeklyReviewPage />} />
          <Route path="/configuracion" element={<SettingsPage />} />
          <Route path="/guia" element={<GuidePage />} />
        </Route>
      </Route>
    </Route>
    <Route
      path="*"
      element={
        <PublicLayout>
          <NotFoundPage />
        </PublicLayout>
      }
    />
  </Route>,
);
