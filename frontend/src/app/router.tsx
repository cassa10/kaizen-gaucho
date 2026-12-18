import { Route, Routes } from "react-router";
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
import { ReviewDrafts, WeeklyReviewPage } from "../features/review/WeeklyReviewPage";
import { SettingsPage } from "../features/settings/SettingsPage";
import { TodayPage } from "../features/today/TodayPage";
import { AppShell } from "./AppShell";
import { PublicLayout } from "./PublicLayout";
import { NotFoundPage } from "./NotFoundPage";
import { PublicOnly, RequireAuth } from "./guards";

export function AppRoutes() {
  return (
    <Routes>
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
          <Route path="/" element={<InboxPage />} />
          <Route path="/hoy" element={<TodayPage />} />
          <Route path="/kanban" element={<KanbanPage />} />
          <Route path="/proyectos" element={<ProjectsPage />} />
          <Route path="/proyectos/:id" element={<ProjectDetailPage />} />
          <Route path="/planificacion" element={<PlanningPage />} />
          <Route path="/planificacion/areas" element={<AreasPage />} />
          <Route path="/planificacion/objetivos" element={<GoalsPage />} />
          <Route path="/planificacion/vision-anual" element={<AnnualVisionPage />} />
          <Route path="/recordatorios" element={<RemindersPage />} />
          <Route path="/revision" element={<WeeklyReviewPage />} />
          <Route path="/configuracion" element={<SettingsPage />} />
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
    </Routes>
  );
}
