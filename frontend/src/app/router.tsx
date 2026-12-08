import { Route, Routes } from "react-router";
import { LoginPage } from "../features/auth/LoginPage";
import { HomePage } from "./HomePage";
import { NotFoundPage } from "./NotFoundPage";
import { PublicOnly, RequireAuth } from "./guards";

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<PublicOnly />}>
        <Route path="/login" element={<LoginPage />} />
      </Route>
      <Route element={<RequireAuth />}>
        <Route path="/" element={<HomePage />} />
      </Route>
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  );
}
