import { createRoutesFromElements, Outlet, Route } from "react-router";
import { LoginPage } from "../features/auth/LoginPage";
import { InboxPage } from "../features/inbox/InboxPage";
import { KanbanPage } from "../features/kanban/KanbanPage";
import { AreasPage } from "../features/planning/AreasPage";
import { AnnualVisionPage } from "../features/planning/AnnualVisionPage";
import { GoalsPage } from "../features/planning/GoalsPage";
import { PlanningPage } from "../features/planning/PlanningPage";
import { ProjectDetailPage } from "../features/projects/ProjectDetailPage";
import { ProjectsPage } from "../features/projects/ProjectsPage";
import { RemindersPage } from "../features/reminders/RemindersPage";
import { MonthlyReviewPage } from "../features/review/MonthlyReviewPage";
import { ReviewDrafts, WeeklyReviewPage } from "../features/review/WeeklyReviewPage";
import { SettingsPage } from "../features/settings/SettingsPage";
import { HabitsPage } from "../features/habits/HabitsPage";
import { TodayPage } from "../features/today/TodayPage";
import { ErrorDialogProvider } from "../shared/ui/ErrorDialog";
import { AppShell } from "./AppShell";
import { ErrorView } from "./ErrorView";
import { PublicLayout } from "./PublicLayout";
import { NotFoundPage } from "./NotFoundPage";
import { PublicOnly, RequireAuth } from "./guards";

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
      <Route
        element={
          <ReviewDrafts>
            <AppShell />
          </ReviewDrafts>
        }
      >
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
          <Route path="/revision" element={<WeeklyReviewPage />} />
          <Route path="/configuracion" element={<SettingsPage />} />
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
